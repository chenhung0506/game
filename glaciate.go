package main

import "math"

// Glaciate (Z, Vulpix): after a short gathering (ring_duration, rooted) Vulpix calls icicles down, count of them spread evenly over duration
// seconds, at random places in a circle of `radius` whose middle is on the nearest foe, as it was when the gathering ended, or, if that is
// further than `distance` from Vulpix, `distance` from Vulpix toward it. An icicle shows where it will land for fall_duration seconds; then foes within damage_radius take damage and are slowed, and it stays
// standing as a pillar (a ballPillar with its own radius, hp and scale) that the other player cannot walk through, until it is broken or melts.

// maxIcicles bounds the icicles of one cast, whatever the config says.
const maxIcicles = 100

// icicle is one on its way down; the page draws it falling over its place on the ground.
type icicle struct {
	Owner int     `json:"o"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	T     float64 `json:"t"` // seconds before it lands
	// the meteor is an icicle that is a huge ball of ice: M marks it, and DX/DY is the way (on the ground) back toward where it came from
	M  bool    `json:"m,omitempty"`
	St bool    `json:"st,omitempty"` // a Gigantamax Eevee's star (eevee_gmax.go): it comes down the way the meteor does, DX/DY pointing back toward Eevee
	DX float64 `json:"dx,omitempty"`
	DY float64 `json:"dy,omitempty"`
}

// glaciateCast is a Glaciate that is still calling its icicles.
type glaciateCast struct {
	Owner int
	X, Y  float64 // the middle of the circle they fall in
	T     float64 // seconds since it began
	N     int     // icicles called so far
	Done  bool    // the meteor has been sent
}

// stepGlaciateCast runs Z for Vulpix: with a full charge the press empties the charge and starts the gathering, and when that is over the
// icicles begin to come. It says whether Vulpix is rooted by the gathering.
func (g *Game) stepGlaciateCast(i int, in Input, u Ultimate, dt float64) ([]Event, bool) {
	p, gl := &g.P[i], g.cfg.Vulpix.Glaciate
	if p.UltT == 0 && p.GlaRootT > 0 { // the gathering is over but Vulpix is still held for channeling_duration
		if p.GlaRootT -= dt; p.GlaRootT < 1e-9 {
			p.GlaRootT = 0
		}
		return nil, true
	}
	if p.UltT == 0 {
		if !in.Ult || p.Charge < u.Max || p.Held || p.FrozenT > 0 || p.StunT > 0 || p.FrostT > 0 || p.FBeamT > 0 { // not while sliding or casting the beam
			return nil, false
		}
		if !dragged(in) && (g.manualAim(i) || g.nearestSeenFoe(i) == nil) { // 禁用自動攻擊: a tap casts nothing // a foe hidden in grass has to be aimed at by hand
			return nil, false
		}
		if p.GlaSpotted = dragged(in); p.GlaSpotted {
			p.GlaSpotX, p.GlaSpotY = g.draggedSpot(i, in, gl.Distance)
		}
		p.Charge = 0
		if p.UltT = gl.RingDuration; p.UltT == 0 {
			p.GlaRootT = gl.ChannelingDuration
			return g.startGlaciate(i), p.GlaRootT > 0
		}
	}
	if p.UltT -= dt; p.UltT < 1e-9 {
		p.UltT = 0
		p.GlaRootT = math.Max(0, gl.ChannelingDuration-gl.RingDuration)
		return g.startGlaciate(i), true // rooted through the tick it begins, free from the next
	}
	return nil, true
}

// startGlaciate fixes the circle on the nearest foe as it is now (no further than `distance` from Vulpix) and begins calling icicles into it.
func (g *Game) startGlaciate(i int) []Event {
	p, gl := &g.P[i], g.cfg.Vulpix.Glaciate
	ux, uy, d := p.AimX, p.AimY, gl.Distance
	if foes := g.foes(i); len(foes) > 0 {
		foe := g.nearestSeenFoe(i)
		if foe == nil { // it hid while this was gathering: where it was last seen
			foe = &g.P[g.nearestFoe(i)]
		}
		fx, fy := seenSpot(foe)
		if dx, dy := fx-p.X, fy-p.Y; math.Hypot(dx, dy) > 1e-6 {
			ux, uy = dx/math.Hypot(dx, dy), dy/math.Hypot(dx, dy)
			d = math.Min(math.Hypot(dx, dy), gl.Distance) // on the foe if it is near enough, else as far toward it as `distance` allows
		}
	}
	x := math.Min(math.Max(p.X+ux*d, 0), g.court.Length)
	y := math.Min(math.Max(p.Y+uy*d, 0), g.court.Width)
	if p.GlaSpotted { // the spot dragged out by hand
		x, y = p.GlaSpotX, p.GlaSpotY
	}
	g.Casts = append(g.Casts, glaciateCast{Owner: i, X: x, Y: y})
	return []Event{{T: "glacast", X: x, Y: y, R: gl.Radius, S: i}}
}

// stepGlaciates calls the icicles of every cast that is running, and lands the ones that have fallen.
func (g *Game) stepGlaciates(dt float64) []Event {
	gl := g.cfg.Vulpix.Glaciate
	kept := g.Casts[:0]
	for _, c := range g.Casts {
		c.T += dt
		gap := gl.Duration / float64(gl.Count)
		for c.N < gl.Count && float64(c.N)*gap <= c.T+1e-9 {
			a, r := 2*math.Pi*g.rng.Float64(), gl.Radius*math.Sqrt(g.rng.Float64())
			x := math.Min(math.Max(c.X+math.Cos(a)*r, 0), g.court.Length)
			y := math.Min(math.Max(c.Y+math.Sin(a)*r, 0), g.court.Width)
			g.Icicles = append(g.Icicles, icicle{Owner: c.Owner, X: x, Y: y, T: gl.Icicle.FallDuration})
			c.N++
		}
		if m := gl.Meteor; m.Radius > 0 && !c.Done && c.N >= gl.Count && c.T+1e-9 >= gl.Duration { // the whole call is over: the meteor comes
			c.Done = true
			dx, dy := 1.0, 0.0
			if o := &g.P[c.Owner]; math.Hypot(o.X-c.X, o.Y-c.Y) > 1e-6 {
				d := math.Hypot(o.X-c.X, o.Y-c.Y)
				dx, dy = (o.X-c.X)/d, (o.Y-c.Y)/d // it comes in from Vulpix's side
			}
			g.Icicles = append(g.Icicles, icicle{Owner: c.Owner, X: c.X, Y: c.Y, T: m.FallDuration, M: true, DX: dx, DY: dy})
		}
		if c.N < gl.Count || (gl.Meteor.Radius > 0 && !c.Done) {
			kept = append(kept, c)
		}
	}
	g.Casts = kept

	var events []Event
	left := g.Icicles[:0]
	for _, ic := range g.Icicles {
		if ic.T -= dt; ic.T > 1e-9 {
			left = append(left, ic)
			continue
		}
		if ic.M {
			events = append(events, g.landMeteor(ic)...)
			continue
		}
		if ic.St {
			events = append(events, g.landStar(ic)...)
			continue
		}
		events = append(events, g.landIcicle(ic)...)
	}
	g.Icicles = left
	return events
}

// landIcicle is an icicle coming down: the foes within damage_radius take the damage and are slowed, and it stays where it fell.
func (g *Game) landIcicle(ic icicle) []Event {
	defer g.ultimateDamage()()
	gl := g.cfg.Vulpix.Glaciate
	it := gl.Icicle
	for _, j := range g.foes(ic.Owner) {
		if f := &g.P[j]; gl.Reach.hits(f) && math.Hypot(f.X-ic.X, f.Y-ic.Y) <= it.DamageRadius+g.radius(j) {
			g.hit(f, it.Damage)
			g.slow(f, it.SlowDuration, it.Slow)
		}
	}
	g.hurtClones(ic.Owner, gl.Reach, it.Damage, circle(ic.X, ic.Y, it.DamageRadius))
	pillars := 0
	for _, b := range g.Balls {
		if b.K == ballPillar {
			pillars++
		}
	}
	if pillars < maxPillars {
		g.Balls = append(g.Balls, Ball{K: ballPillar, Owner: ic.Owner, X: ic.X, Y: ic.Y, HP: it.HP, Life: it.Duration, Rad: it.Radius, Scale: it.Scale})
	}
	return []Event{{T: "glaslam", X: ic.X, Y: ic.Y, R: it.DamageRadius, S: ic.Owner}}
}

// landMeteor is the big ball of ice coming down: the foes within its radius take the damage and are frozen. It leaves nothing standing.
func (g *Game) landMeteor(ic icicle) []Event {
	defer g.ultimateDamage()()
	gl := g.cfg.Vulpix.Glaciate
	m := gl.Meteor
	for _, j := range g.foes(ic.Owner) {
		if f := &g.P[j]; gl.Reach.hits(f) && math.Hypot(f.X-ic.X, f.Y-ic.Y) <= m.Radius+g.radius(j) {
			g.hit(f, m.Damage)
			if m.FreezeDuration > 0 {
				g.freeze(f, m.FreezeDuration)
			}
		}
	}
	g.hurtClones(ic.Owner, gl.Reach, m.Damage, circle(ic.X, ic.Y, m.Radius))
	return []Event{{T: "glameteor", X: ic.X, Y: ic.Y, R: m.Radius, S: ic.Owner}}
}
