package main

import "math"

const volleyRecTime = 0.2 // how long a fist stays out after a punch, for the page

// Ash's volley of punches (see CometPunchV2Cfg): a press throws a run of fists, one after the other, each sliding him along the stick while it comes and landing at its end. A volley that hit
// someone counts towards the next one's length; the last length in the list is followed by the Burst Punch.

// stepVolley runs the volley for Ash. `free` says nothing else of his is going on, which a new volley needs; it reports whether he is rooted this tick.
func (g *Game) stepVolley(i int, in Input, dt float64, free bool) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	v := g.cfg.Ash.CometPunchV2
	for _, t := range []*float64{&p.CvCD, &p.CvRecT} {
		if *t > 0 {
			if *t -= dt; *t < 1e-9 {
				*t = 0
			}
		}
	}
	press := in.Volley && !p.CvHeld
	p.CvHeld = in.Volley
	if press && p.CvT == 0 && p.CvLeft == 0 && free && p.CvCD == 0 && !p.Held && p.Z == 0 {
		last := len(v.Punches) - 1
		p.CvFinal, p.CvHit = p.CvLevel >= last, false
		p.CvLeft, p.CvN = v.Punches[min(p.CvLevel, last)], 0
		events = append(events, g.volleyPunch(i, in)...)
	}
	if p.CvT > 0 {
		if p.CvT -= dt; p.CvT < 1e-9 {
			p.CvT = 0
			events = append(events, g.volleyStrike(i)...)
			if p.CvLeft > 0 { // the next fist leaves at once
				p.CvN++
				events = append(events, g.volleyPunch(i, in)...)
			} else {
				g.endVolley(i)
			}
		}
	}
	g.stepForward(i, dt)
	return events, p.CvT > 0
}

// volleyPunch starts the next punch of the volley: along the stick (towards the nearest foe with none), sliding Ash while it comes.
func (g *Game) volleyPunch(i int, in Input) []Event {
	p := &g.P[i]
	v := g.cfg.Ash.CometPunchV2
	ux, uy := unit(float64(in.DX), float64(in.DY))
	if ux == 0 && uy == 0 {
		o := &g.P[g.nearestFoe(i)]
		ux, uy = unit(o.X-p.X, o.Y-p.Y)
	}
	if ux == 0 && uy == 0 {
		ux, uy = unit(float64(p.FX), float64(p.FY))
	}
	p.CvX, p.CvY, p.CvLeft = ux, uy, p.CvLeft-1
	p.CvT = v.Duration
	if v.StepDistance > 0 {
		p.StepLeft, p.StepDX, p.StepDY = v.StepDistance, ux, uy
		p.StepV = v.StepDistance / v.Duration
	}
	return nil
}

// volleyStrike is a punch landing: the foes in the fan are hurt, knocked back and stunned.
func (g *Game) volleyStrike(i int) []Event {
	p := &g.P[i]
	v := g.cfg.Ash.CometPunchV2
	p.CvRecT = volleyRecTime
	ux, uy := p.CvX, p.CvY
	events := []Event{{T: "cvpunch", S: i, X: p.X, Y: p.Y, DX: ux, DY: uy, R: v.Length, K: p.CvN}}
	for _, j := range g.foes(i) {
		other := &g.P[j]
		dx, dy := other.X-p.X, other.Y-p.Y
		d := math.Hypot(dx, dy)
		if v.Reach.hits(other) && d <= v.Length+g.radius(j) && (d < 1e-9 || (dx*ux+dy*uy)/d >= math.Cos(v.Angle/2*math.Pi/180)) {
			g.hit(other, v.Damage)
			p.CvHit = true
			events = append(events, Event{T: "cvhit", X: other.X, Y: other.Y, Z: other.Z, DX: ux, DY: uy, K: p.CvN})
			g.knockBack(p.X, p.Y, other, v.Knockback, ux, uy)
			if v.StunDuration > 0 {
				g.stun(other, v.StunDuration)
			}
		}
	}
	g.hurtClones(i, v.Reach, v.Damage, fan(p.X, p.Y, ux, uy, v.Length, v.Angle))
	return events
}

// endVolley closes a volley whose last punch has landed: one that hit counts towards the next, and the last length is followed by the Burst Punch.
func (g *Game) endVolley(i int) {
	p := &g.P[i]
	p.CvCD = g.cfg.Ash.CometPunchV2.Cooldown
	if p.CvFinal {
		p.BurstQ = true
	} else if p.CvHit {
		p.CvLevel++
	}
}

// volleyPoint is a point towards Ash's next volley level for a Tree Slam or High Jump Kick that has landed (a volley that hit gives one too, endVolley); it stops at the level
// whose volley is followed by the Burst Punch.
func (g *Game) volleyPoint(p *Player) {
	if p.Kind == ash && p.CvLevel < len(g.cfg.Ash.CometPunchV2.Punches)-1 {
		p.CvLevel++
	}
}
