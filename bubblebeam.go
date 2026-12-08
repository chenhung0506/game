package main

import "math"

// Magikarp's Bubble Beam (the small button, Input.Fire): it is Charizard's Fire Breath with bubbles. For `duration` seconds
// Magikarp blows `quantity` bubbles at the foe (see stepBubbleBeam), each flying `fly_length`, then slowing to a stop over
// `slow_duration` seconds while it drifts up `rise_height`, then popping and knocking back everyone within `explosion_radius`.
// A bubble that touches the foe hurts it and pops on the spot. One that is shot down (HP gone) vanishes without popping.
// It can be blown while walking, and not while the jump is on (the jump is its way out of reach, not a way to shoot).

// bubble phases (Ball.Phase)
const (
	bubbleFly  = 0
	bubbleSlow = 1
)

// stepBubbleBeam starts the beam on the press and blows the bubbles that are due.
func (g *Game) stepBubbleBeam(i int, in Input, dt float64) []Event {
	p := &g.P[i]
	bb := g.cfg.Magikarp.BubbleBeam
	if p.BubbleCD > 0 {
		if p.BubbleCD -= dt; p.BubbleCD < 1e-9 {
			p.BubbleCD = 0
		}
	}
	if in.Fire && p.BubbleT == 0 && p.BubbleCD == 0 && p.HopLeft == 0 && !p.Held {
		p.BubbleT, p.BubbleLeft, p.BubbleN, p.BubbleCD = bb.Duration, bb.Duration, 0, bb.Cooldown
	}
	if p.BubbleT == 0 {
		return nil
	}
	if p.BubbleT -= dt; p.BubbleT < 1e-9 {
		p.BubbleT = 0
	}
	due := bb.Quantity // all of them once the time is up
	if p.BubbleT > 0 {
		due = int(float64(bb.Quantity)*(1-p.BubbleT/p.BubbleLeft) + 1e-9)
	}
	other := &g.P[g.nearestFoe(i)]
	for ; p.BubbleN < due; p.BubbleN++ {
		dx, dy := other.X-p.X, other.Y-p.Y
		n := math.Hypot(dx, dy)
		if n < 1e-9 { // standing on the foe: no direction, so use the facing
			dx, dy = float64(p.FX), float64(p.FY)
			n = math.Hypot(dx, dy)
		}
		a := (g.rng.Float64()*2 - 1) * bb.RandomOffsetAngle * math.Pi / 180
		ux, uy := dx/n, dy/n
		ux, uy = ux*math.Cos(a)-uy*math.Sin(a), ux*math.Sin(a)+uy*math.Cos(a)
		off := g.radius(i) + bb.Radius + 1 // starts just clear of the body
		g.Balls = append(g.Balls, Ball{K: ballBubble, Owner: i, Left: bb.FlyLength, X: p.X + ux*off, Y: p.Y + uy*off, DX: ux, DY: uy, HP: bb.HP})
	}
	return nil
}

// stepBubble moves one bubble and reports whether it is still there.
func (g *Game) stepBubble(b *Ball, dt float64) ([]Event, bool) {
	if b.HP <= 0 {
		return nil, false // shot down: gone without a pop
	}
	bb := g.cfg.Magikarp.BubbleBeam
	x0, y0 := b.X, b.Y
	v := bb.Speed
	if b.Phase == bubbleSlow {
		v = bb.Speed * math.Max(0, b.Life/bb.SlowDuration) // slows to a stop as its time runs out
	}
	step := v * dt
	if b.Phase == bubbleFly {
		step = math.Min(step, b.Left)
		b.Left -= step
	}
	b.X += b.DX * step
	b.Y += b.DY * step
	// Along the whole step, so a fast bubble cannot jump over the foe.
	if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
		return bb.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= bb.Radius+rad
	}); ok {
		g.hit(foe, bb.Damage)
		return g.popBubble(b), false
	}
	if b.X <= 0 || b.X >= g.court.Length || b.Y <= 0 || b.Y >= g.court.Width {
		return g.popBubble(b), false // it bursts on the wall
	}
	switch b.Phase {
	case bubbleFly:
		if b.Left <= 1e-9 {
			b.Phase, b.Life = bubbleSlow, bb.SlowDuration
		}
	case bubbleSlow:
		if b.Life -= dt; b.Life <= 1e-9 {
			return g.popBubble(b), false
		}
		b.Z = bb.RiseHeight * (1 - b.Life/bb.SlowDuration)
	}
	return nil, true
}

// popBubble bursts a bubble: everyone within explosion_radius (plus the body) is pushed away from it.
func (g *Game) popBubble(b *Ball) []Event {
	bb := g.cfg.Magikarp.BubbleBeam
	for _, j := range g.foes(b.Owner) {
		foe := &g.P[j]
		if foe.Held || math.Hypot(foe.X-b.X, foe.Y-b.Y) > bb.ExplosionRadius+g.radius(j) { // a body held by something else stays where it is held
			continue
		}
		g.knockBack(b.X, b.Y, foe, bb.Knockback, b.DX, b.DY)
	}
	return []Event{{T: "bubblepop", X: b.X, Y: b.Y, R: bb.ExplosionRadius}}
}
