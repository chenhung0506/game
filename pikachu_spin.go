package main

import "math"

// Pikachu's second small skill, Spin (see Config.Pikachu.Spin). Cast on the ground it spins like a top with its tail going round it: it can be
// steered while it spins, and what the tail reaches (a foe, or anything of a foe's skill that has HP) is hurt and knocked away. Cast in the air it
// hops higher still, then front-rolls as it falls (and can be steered), then slams its tail into the ground, stunning the foes round the spot.

type pikaSpinGroundCfg struct {
	Reach
	Cooldown      float64 `json:"cooldown"` // counted from the cast; the two forms share one timer, set to the one that was used
	Duration      float64 `json:"duration"`
	Radius        float64 `json:"radius"`    // how far round it the tail reaches (plus the body it hits)
	Speed         float64 `json:"speed"`     // how fast it is steered as the spin starts
	EndSpeed      float64 `json:"end_speed"` // and at its end: it gets there evenly over the spin
	Damage        int     `json:"damage"`    // to a foe, and to the HP of a skill
	Knockback     float64 `json:"knockback"`
	RehitInterval float64 `json:"rehit_interval"` // the same target can be struck again after this long
}

type pikaSpinCfg struct {
	Ground pikaSpinGroundCfg `json:"ground"`
	Air    struct {
		Reach                // heights of the slam, measured from the ground
		Cooldown     float64 `json:"cooldown"`      // as on the ground, for a spin cast in the air
		HopHeight    float64 `json:"hop_height"`    // it first jumps this much higher than where it was
		HopDuration  float64 `json:"hop_duration"`  // taking this long (0 with no hop)
		RollDuration float64 `json:"roll_duration"` // then the five front rolls, which carry it from the top of the hop down to the ground
		Speed        float64 `json:"speed"`         // how fast it is steered on the way down
		Radius       float64 `json:"radius"`
		Damage       int     `json:"damage"`
		StunDuration float64 `json:"stun_duration"`
	} `json:"air"`
}

// spinning is whether either form of the skill is on.
func (p *Player) spinning() bool { return p.SpinT > 0 }

// startSpin casts it: the form depends on whether Pikachu is off the ground.
func (g *Game) startSpin(i int) []Event {
	p := &g.P[i]
	sp := g.cfg.Pikachu.Spin
	air := p.Z > 0
	ground := g.pikaSpinGround(p)
	if air && p.BoundT > 0 { // the fall is a movement
		return nil
	}
	if p.TcChain { // spinning out of a chain ends it (the held foes drop into the slam)
		p.endTail(g.cfg.Pikachu.Combo.Cooldown)
	}
	p.TcQ, p.StepLeft, p.SpinHit = false, 0, [maxSlots]float64{}
	p.SpinCD = ground.Cooldown
	if air {
		p.SpinCD = sp.Air.Cooldown
	}
	p.SpinCDMax = p.SpinCD // the button's ring runs over whichever it was
	if air {
		p.SpinAir, p.SpinT, p.SpinZ0, p.PkAir, p.VZ = true, sp.Air.HopDuration+sp.Air.RollDuration, p.Z, true, 0
	} else {
		p.SpinAir, p.SpinT = false, ground.Duration
	}
	return []Event{{T: "pspin", X: p.X, Y: p.Y, Z: p.Z, S: i}}
}

// stepSpinFall is the air form: it hops up, slowing as it rises, then rolls down from the top, faster and faster, and slams where it lands.
func (g *Game) stepSpinFall(i int, dt float64) []Event {
	p := &g.P[i]
	air := g.cfg.Pikachu.Spin.Air
	if p.SpinT -= dt; p.SpinT > 1e-9 {
		top := p.SpinZ0 + air.HopHeight
		if rising := p.SpinT - air.RollDuration; rising > 0 { // still on the hop
			u := rising / air.HopDuration // 1 at the start of the hop, 0 at its top
			p.Z = top - air.HopHeight*u*u
		} else {
			u := 1 - p.SpinT/air.RollDuration
			p.Z = top * (1 - u*u)
		}
		return nil
	}
	p.SpinT, p.Z, p.VZ, p.PkAir, p.SpinAir = 0, 0, 0, false, false
	var events []Event
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if !air.Reach.hits(f) || math.Hypot(f.X-p.X, f.Y-p.Y) > air.Radius+g.radius(j) || (f.Held && !f.Juggle && !f.ArcOn) {
			continue
		}
		g.hit(f, air.Damage)
		g.stun(f, air.StunDuration)
		events = append(events, Event{T: "ptailhit", X: f.X, Y: f.Y, Z: f.Z, K: cutSlam})
	}
	g.hurtClones(i, air.Reach, air.Damage, circle(p.X, p.Y, air.Radius))
	return append(events, Event{T: "pslam", X: p.X, Y: p.Y, R: air.Radius, S: i})
}

// stepSpinGround strikes what the spinning tail reaches: foes, and the things of their skills that have HP.
func (g *Game) stepSpinGround(i int, dt float64) []Event {
	p := &g.P[i]
	sg := g.pikaSpinGround(p)
	if p.SpinT -= dt; p.SpinT < 1e-9 {
		p.SpinT = 0
	}
	var events []Event
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if p.SpinHit[j] > 0 {
			p.SpinHit[j] -= dt
			continue
		}
		if !sg.Reach.hits(f) || math.Hypot(f.X-p.X, f.Y-p.Y) > sg.Radius+g.radius(j) || (f.Held && !f.Juggle && !f.ArcOn) {
			continue
		}
		p.SpinHit[j] = sg.RehitInterval
		g.hit(f, sg.Damage)
		events = append(events, Event{T: "ptailhit", X: f.X, Y: f.Y, Z: f.Z, K: cutDownLeft})
		g.knockBack(p.X, p.Y, f, sg.Knockback, float64(p.FX), float64(p.FY))
	}
	reached := func(x, y, r float64) bool { return math.Hypot(x-p.X, y-p.Y) <= sg.Radius+r }
	for k := range g.Balls {
		b := &g.Balls[k]
		if b.SpinCD > 0 {
			b.SpinCD -= dt
			continue
		}
		// everything a foe's skill has out that can be damaged; not the rocks of the court, nor a tornado that has hold of someone
		if b.HP <= 0 || b.K == ballRock || b.Caught || g.side(b.Owner) == g.side(i) || !reached(b.X, b.Y, g.ballRadius(b)) {
			continue
		}
		b.SpinCD = sg.RehitInterval
		b.HP -= sg.Damage
		dx, dy := b.X-p.X, b.Y-p.Y
		if n := math.Hypot(dx, dy); n > 1e-9 {
			b.X, b.Y = g.pushedAway(b.X, b.Y, p.X, p.Y, sg.Knockback, dx, dy)
			if b.DX != 0 || b.DY != 0 { // a thing in flight is sent off the way it was struck, or it would fly straight back in
				b.DX, b.DY = dx/n, dy/n
			}
		}
		events = append(events, Event{T: "ptailhit", X: b.X, Y: b.Y, K: cutDownRight})
	}
	for k := range g.Shards { // shards are only shot down
		if f := &g.Shards[k]; f.SpinCD > 0 {
			f.SpinCD -= dt
		} else if f.HP > 0 && g.side(f.Owner) != g.side(i) && reached(f.X, f.Y, f.R) {
			f.HP, f.SpinCD = f.HP-sg.Damage, sg.RehitInterval
		}
	}
	return events
}
