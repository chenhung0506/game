package main

import "math"

// The Golem bot plays a combo. The Rock Tomb first: it spins and walks the ring over the foe, lets go, and lands on it, which throws the
// foe up and shuts it in a ring of stones. The Rock Slide next (the boulder comes down on the foe, which cannot walk off: the stones are in
// its way), and then the Roll: it rolls at the foe inside the ring, steering at it, and the stones and walls throw it back again and again.
// Each skill is also used alone when the others are cooling down, and the Roll is its way out of what it cannot walk away from.

// steerTomb is the stick of a Golem aiming the Rock Tomb ring: it walks the ring to the foe (judging the foe's speed over the last few ticks)
// and lets go as soon as the ring covers it, on every tick, not every botEvery.
func (b *Bot) steerTomb(g *Game, me int) Input {
	p, rt := &g.P[me], g.cfg.Golem.RockTomb
	seen, _ := g.viewFor(g.side(me))
	f := seen[g.nearestFoe(me)]
	var vx, vy float64
	if n := len(b.hist); n >= 4 {
		old := b.hist[n-4].foe
		vx, vy = (f.X-old.X)/(3*dtBot), (f.Y-old.Y)/(3*dtBot)
	}
	// the ring comes down after the jump: aim a little ahead of the foe
	jump := math.Hypot(p.RockZX-p.X, p.RockZY-p.Y) / rt.JumpSpeed
	tx, ty := math.Min(math.Max(f.X+vx*jump, 0), g.court.Length), math.Min(math.Max(f.Y+vy*jump, 0), g.court.Width)
	dx, dy := tx-p.RockZX, ty-p.RockZY
	d := math.Hypot(dx, dy)
	covered := math.Hypot(f.X-p.RockZX, f.Y-p.RockZY) <= rt.RingRadius*0.5
	atEdge := math.Hypot(p.RockZX-p.X, p.RockZY-p.Y) >= rt.AimRange-1 && d > rt.RingRadius*0.5
	if !p.RockMoved && d > 1e-9 { // it must push the stick once, or the Golem would wait for the whole of aim_duration
		in := Input{AimX: dx / d, AimY: dy / d}
		in.DX, in.DY = dir8(dx, dy)
		return in
	}
	if covered || atEdge || d < 1e-9 {
		return Input{} // let go: off it jumps
	}
	in := Input{AimX: dx / d, AimY: dy / d}
	in.DX, in.DY = dir8(dx, dy)
	return in
}

func (b *Bot) golem(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	gl := g.cfg.Golem
	if p.FrozenT > 0 || p.StunT > 0 || p.Held {
		return c.stay()
	}
	if p.RockPh == 2 || p.UltT > 0 {
		return c.stay() // in the air, a ball on its way, or gathering Rockfall
	}
	if p.FallN > 0 {
		return c.move(c.ux, c.uy) // Rockfall: the bounces are steered at the foe
	}
	if p.GolRollT > 0 { // rolling: the stick turns it at the foe (no faster than turn_rate)
		return c.move(c.ux, c.uy)
	}
	danger := f.Kind == rowlet && f.ArrowT > 0
	if u := gl.Ultimate; p.Charge >= u.Max && p.Z == 0 && !danger && c.dist <= gl.RockFall.Radius[rockFallBounces-1]+gl.RockFall.Speed[0]*gl.RockFall.Duration[0]*3 {
		in := c.stay()
		in.Ult = true // Rockfall
		return in
	}
	if th := c.th; th.kind != thNone && th.eta <= botHorizon {
		in := c.move(th.ax, th.ay)
		if th.eta <= 0.4 && p.GolRollCD == 0 && p.Z == 0 { // too close to walk clear: roll out of it
			in.AimX, in.AimY = th.ax, th.ay
			in.Skill = true
		}
		return in
	}
	// is the foe shut in by this Golem's stones?
	caged := 0
	for _, bl := range g.Balls {
		if bl.K == ballStone && bl.Owner == c.me && bl.HP > 0 && math.Hypot(bl.X-f.X, bl.Y-f.Y) <= gl.RockTomb.RingRadius+gl.RockTomb.StoneRadius+c.fr {
			caged++
		}
	}
	rt, rs, rl := gl.RockTomb, gl.RockSlide, gl.Roll
	slideReach := rs.Speed * rs.Duration
	if caged >= 3 {
		if p.SlideCD == 0 && p.SlideChargeT == 0 && c.dist <= slideReach && !danger {
			in := c.stay()
			in.Slide = true
			return in
		}
		if p.GolRollCD == 0 && p.SlideChargeT == 0 && c.dist <= rt.RingRadius*1.6+300 && c.dist >= 60 {
			in := c.move(c.ux, c.uy)
			in.Skill = true // roll at it: the stones throw it back at the foe again and again
			return in
		}
	}
	// no cage: shut the foe in with the Rock Tomb when it is within the ring's reach
	if p.RockCD == 0 && rt.Enabled && c.dist <= rt.AimRange+rt.RingRadius*0.5 && c.dist >= 120 && !danger && p.Z == 0 && b.rng.Float64() < 0.7 {
		in := c.stay()
		in.Rock = true
		return in
	}
	if p.SlideCD == 0 && p.SlideChargeT == 0 && c.dist <= slideReach && !danger && b.rng.Float64() < 0.5 {
		in := c.stay()
		in.Slide = true
		return in
	}
	if p.GolRollCD == 0 && p.RockCD > 0 && c.dist <= rl.StartSpeed*rl.Duration+400 && c.dist >= 150 && b.rng.Float64() < 0.4 && !danger {
		in := c.move(c.ux, c.uy)
		in.Skill = true
		return in
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case c.dist > slideReach*0.8:
		return c.move(c.ux+tx*0.2, c.uy+ty*0.2)
	case c.dist < 200:
		return c.move(-c.ux+tx*0.6, -c.uy+ty*0.6)
	}
	return c.move(tx, ty)
}
