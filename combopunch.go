package main

import "math"

// Ash's chain of punches (see ComboPunchCfg): one blow a press, on the ground, the right fist for blows 1 and 3 and the left for 2 and 4. It works like Jigglypuff's ground chain: a press
// starts a swing (rooted) that lands at its end; a press made during a swing is kept and starts the next the moment it lands; the chain has `use_window` seconds from its first press and
// the cooldown starts when it is done, runs out, or is cut short.
const cpunchRecTime = 0.2 // how long the fist stays out after a blow, for the page

// endCombo stops the chain and starts its cooldown.
func (p *Player) endCombo(cooldown float64) {
	p.CbChain, p.CbN, p.CbT, p.CbQ, p.CbWin = false, 0, 0, false, 0
	p.CbCD = cooldown
}

// stepComboPunch runs the chain for Ash. `free` says nothing else of his is going on, which a new chain needs; it reports whether he is rooted this tick.
func (g *Game) stepComboPunch(i int, in Input, dt float64, free bool) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	cp := g.cfg.Ash.ComboPunch
	if p.CbHitT > 0 {
		if p.CbHitT -= dt; p.CbHitT < 1e-9 {
			p.CbHitT, p.CbHits = 0, 0
		}
	}
	for _, t := range []*float64{&p.CbCD, &p.CbRecT} {
		if *t > 0 {
			if *t -= dt; *t < 1e-9 {
				*t = 0
			}
		}
	}
	if press := in.CPunch && !p.CbHeld; press {
		p.CbQ = true
	}
	p.CbHeld = in.CPunch
	if p.CbChain && p.CbT == 0 && !free { // another skill of his took over between two blows: the chain is over
		p.endCombo(cp.Cooldown)
	}
	if p.CbT > 0 {
		if p.CbT -= dt; p.CbT < 1e-9 {
			p.CbT = 0
			events = append(events, g.comboPunchStrike(i)...)
		}
	}
	if p.CbQ && p.CbT == 0 && !p.Held && p.Z == 0 && (p.CbChain || (free && p.CbCD == 0)) {
		if !p.CbChain {
			p.CbChain, p.CbN, p.CbWin = true, 0, cp.UseWindow
		}
		p.CbQ = false
		p.CbX, p.CbY = g.castDir(i, in)
		p.CbT = cp.Duration[p.CbN]
		if p.CbN == 0 && cp.LungeDistance > 0 { // the first blow closes in while the fist comes
			p.StepLeft, p.StepDX, p.StepDY = cp.LungeDistance, p.CbX, p.CbY
			p.StepV = p.StepLeft / math.Max(p.CbT, slapStepTime)
		}
		if p.CbT == 0 {
			events = append(events, g.comboPunchStrike(i)...)
		}
	}
	if p.CbT == 0 && !(p.CbChain && p.CbQ) {
		p.CbQ = false // a press that could not start anything is not kept
	}
	if p.CbChain && p.CbT == 0 {
		if p.CbWin -= dt; p.CbWin < 1e-9 {
			p.endCombo(cp.Cooldown)
		}
	}
	g.stepForward(i, dt)
	return events, p.CbT > 0
}

// comboPunchStrike is a blow landing: the foes in the fan are hurt, knocked back and stunned.
func (g *Game) comboPunchStrike(i int) []Event {
	p := &g.P[i]
	cp := g.cfg.Ash.ComboPunch
	n := p.CbN
	p.CbRecT = cpunchRecTime
	ux, uy := p.CbX, p.CbY
	var events []Event
	for _, j := range g.foes(i) {
		other := &g.P[j]
		dx, dy := other.X-p.X, other.Y-p.Y
		d := math.Hypot(dx, dy)
		if cp.Reach.hits(other) && d <= cp.Length+g.radius(j) && (d < 1e-9 || (dx*ux+dy*uy)/d >= math.Cos(cp.Angle/2*math.Pi/180)) {
			g.hit(other, cp.Damage[n])
			events = append(events, Event{T: "cphit", X: other.X, Y: other.Y, Z: other.Z, DX: ux, DY: uy, K: n})
			g.knockBack(p.X, p.Y, other, cp.Knockback[n], ux, uy)
			if cp.StunDuration[n] > 0 {
				g.stun(other, cp.StunDuration[n])
			}
		}
	}
	if hit := len(events) > 0; hit && cp.BurstResetTime > 0 { // a blow that hit stacks up the next Burst Punch, and the time to hit again starts over
		p.CbHits++
		p.CbHitT = cp.BurstResetTime
	}
	if d := cp.StepDistance[n]; d > 0 {
		p.StepLeft, p.StepV, p.StepDX, p.StepDY = d, d/slapStepTime, ux, uy
	}
	if n++; n >= comboPunchBlows {
		p.endCombo(cp.Cooldown)
	} else {
		p.CbN = n
	}
	return events
}
