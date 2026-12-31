package main

import "math"

// What a tornado is doing to a player (Player.Twirl).
const (
	twirlNone = iota
	twirlSpin // carried up and spun inside the tornado
	twirlFall // let go: coming down
)

// twirlFallTime is the seconds a body let go by a tornado takes to come down from the full lift height.
const twirlFallTime = 0.4

// rotate turns the vector (x, y) by a radians.
func rotate(x, y, a float64) (float64, float64) {
	return x*math.Cos(a) - y*math.Sin(a), x*math.Sin(a) + y*math.Cos(a)
}

// stepRowlet runs Rowlet's three skills and reports whether it is rooted this tick (the drift moves it itself, so
// the walking code stays out of its way). Rowlet is always in the air: it sits at fly_high, so only the skills
// whose min_height..max_height take in that height can hurt it; if a tornado or a toss brings it down it climbs
// back at the pace Charizard takes off.
//
// Tailwind: it runs `speed` for `duration` seconds along a circle of `radius`, starting along the direction
// held (else the way it faces) and curving to the side the opponent is on, a half-moon that ends in a skid. How
// much of the circle it covers is speed x duration / radius.
//
// Arrows: after `charge_duration` of aiming (it can walk and drift meanwhile) `count` arrows fan out, `angle`
// degrees apart and centred on where the opponent stands then. An arrow that touches the opponent hurts and slows it.
//
// Tornado: it charges, rooted; the tornado appears in front of it, then it recovers, rooted. The tornado is a
// projectile that chases the opponent (see stepBalls) and carries it up (see stepTwirl).
func (g *Game) stepRowlet(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p, other := &g.P[i], &g.P[g.nearestFoe(i)] // other: the foe it aims at and curves towards
	rw := g.cfg.Rowlet
	dr, ar, tn := rw.Tailwind, rw.Arrows, rw.Tornado
	for _, cd := range []*float64{&p.DriftCD, &p.ArrowCD, &p.TwistCD} {
		if *cd > 0 {
			if *cd -= dt; *cd < 1e-9 {
				*cd = 0
			}
		}
	}
	if !p.Held && !p.airborne() && p.UltT == 0 && !p.BirdDive { // a tornado or a toss has it while Held; Brave Bird sets its height itself
		p.Z = math.Min(p.Z+rw.FlyHigh/flyRiseTime*dt, rw.FlyHigh)
	}
	twisting := p.TwistT > 0 || p.TwistRecT > 0
	release := func() { // the tornado appears in front of Rowlet, along its aim: the dragged one, else the stick's
		off := g.radius(i) + tn.Radius
		ux, uy, hx, hy := p.AimX, p.AimY, p.TwistDX, p.TwistDY
		if p.TwistFixed {
			ux, uy = hx, hy
		}
		g.Balls = append(g.Balls, Ball{
			K: ballTornado, Owner: i, HP: tn.HP, Left: tn.Distance, Life: tn.Duration, DX: hx, DY: hy,
			X: math.Min(math.Max(p.X+ux*off, 0), g.court.Length),
			Y: math.Min(math.Max(p.Y+uy*off, 0), g.court.Width),
		})
		p.TwistRecT = tn.RechargeDuration
	}

	// ---- Tailwind ----
	if in.Skill && p.DriftT == 0 && p.DriftCD == 0 && !twisting {
		dx, dy := float64(in.DX), float64(in.DY)
		if dx == 0 && dy == 0 {
			dx, dy = float64(p.FX), float64(p.FY)
		}
		n := math.Hypot(dx, dy)
		p.DriftX, p.DriftY, p.DriftS = dx/n, dy/n, 1
		if p.DriftX*(other.Y-p.Y)-p.DriftY*(other.X-p.X) < 0 {
			p.DriftS = -1 // the opponent is on the other side: curve that way
		}
		p.DriftT, p.DriftCD, p.SlashN = dr.Duration, dr.Cooldown, 0
	}

	// ---- Tornado: charge, then let it go ----
	ax, ay, aimed := g.seenAim(i, in)
	if in.Twister && aimed && !twisting && p.DriftT == 0 && p.TwistCD == 0 {
		p.TwistDX, p.TwistDY, p.TwistFixed = ax, ay, dragged(in)
		p.TwistT, p.TwistCD = tn.ChargeDuration, tn.Cooldown
		if p.TwistT == 0 {
			release()
		}
	}

	// ---- Arrows: aim for charge_duration (free to walk and drift), then the volley leaves ----
	fire := func() { // the way aimed by hand, else at the nearest foe in sight now (hidden meanwhile: the way it was)
		ux0, uy0 := p.ArrowDX, p.ArrowDY
		if !p.ArrowFixed {
			if x, y, ok := g.seenAim(i, Input{}); ok {
				ux0, uy0 = x, y
			}
		}
		off := g.radius(i) + ar.Radius + 1 // each starts just clear of the body
		for k := 0; k < ar.Count; k++ {
			a := (float64(k) - float64(ar.Count-1)/2) * ar.Angle * math.Pi / 180
			ux, uy := rotate(ux0, uy0, a)
			g.Balls = append(g.Balls, Ball{
				K: ballArrow, Owner: i, HP: ar.HP, DX: ux, DY: uy,
				X: math.Min(math.Max(p.X+ux*off, 0), g.court.Length),
				Y: math.Min(math.Max(p.Y+uy*off, 0), g.court.Width),
			})
		}
	}
	if in.Arrow && aimed && p.ArrowCD == 0 && p.ArrowT == 0 && !twisting {
		p.ArrowDX, p.ArrowDY, p.ArrowFixed = ax, ay, dragged(in)
		p.ArrowCD, p.ArrowT = ar.Cooldown, ar.ChargeDuration
		if p.ArrowT == 0 {
			fire()
		}
	}

	rooted := p.DriftT > 0 || p.TwistT > 0 || p.TwistRecT > 0 // through the tick a skill ends in, free from the next

	if p.DriftT > 0 {
		step := math.Min(dt, p.DriftT) // the last step is clipped so the arc is exact
		turn := dr.Speed / dr.Radius * step * p.DriftS
		mx, my := rotate(p.DriftX, p.DriftY, turn/2) // the chord of an arc runs along the heading halfway through it
		chord := 2 * dr.Radius * math.Sin(math.Abs(turn)/2)
		p.X = math.Min(math.Max(p.X+mx*chord, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+my*chord, 0), g.court.Width)
		p.DriftX, p.DriftY = rotate(p.DriftX, p.DriftY, turn)
		if p.DriftT -= step; p.DriftT < 1e-9 {
			p.DriftT = 0
		}
		if sl := dr.Slash; sl.Count > 0 { // the air slashes leave evenly along the run, the last as it ends
			due := sl.Count
			if p.DriftT > 0 {
				due = int(float64(sl.Count)*(dr.Duration-p.DriftT)/dr.Duration + 1e-9)
			}
			for ; p.SlashN < due; p.SlashN++ {
				g.throwSlash(i)
			}
		}
	}
	if p.ArrowT > 0 {
		if p.ArrowT -= dt; p.ArrowT < 1e-9 {
			p.ArrowT = 0
			fire()
		}
	}
	if p.TwistT > 0 {
		if p.TwistT -= dt; p.TwistT < 1e-9 {
			p.TwistT = 0
			release()
		}
	} else if p.TwistRecT > 0 {
		if p.TwistRecT -= dt; p.TwistRecT < 1e-9 {
			p.TwistRecT = 0
		}
	}
	return events, rooted
}

// throwSlash sends one air slash from where Rowlet is, straight at the nearest foe as it stands now (along the way it faces when they
// are on the same spot).
func (g *Game) throwSlash(i int) {
	p, foe, sl := &g.P[i], &g.P[g.nearestFoe(i)], g.cfg.Rowlet.Tailwind.Slash
	ux, uy := unit(foe.X-p.X, foe.Y-p.Y)
	if ux == 0 && uy == 0 {
		ux, uy = unit(float64(p.FX), float64(p.FY))
	}
	off := g.radius(i) + sl.Radius + 1 // starts just clear of the body
	g.Balls = append(g.Balls, Ball{
		K: ballSlash, Owner: i, HP: sl.HP, DX: ux, DY: uy,
		X: math.Min(math.Max(p.X+ux*off, 0), g.court.Length),
		Y: math.Min(math.Max(p.Y+uy*off, 0), g.court.Width),
	})
}

// holding is the tornado that holds slot v, if any: one that caught it, or one that is recorded as holding nobody in
// particular and belongs to the other side.
func (g *Game) holding(v int) *Ball {
	for j := range g.Balls {
		if b := &g.Balls[j]; b.K == ballTornado && b.Caught && b.HP > 0 && (b.Prey == v+1 || (b.Prey == 0 && g.side(b.Owner) != g.side(v))) {
			return b
		}
	}
	return nil
}

// stepTwirl moves the players a tornado holds. While the tornado stands, the body is pinned in it, climbs to
// lift_height by the middle of the spin and takes spin_damage every spin_interval. When the tornado is gone (the
// spin is over, or it was broken) the body comes down in twirlFallTime, and on landing takes landing_damage and
// shakes the ground like Snorlax's landing. It runs after the projectiles, so the heights it sets are the last word.
func (g *Game) stepTwirl(dt float64) []Event {
	var events []Event
	tn := g.cfg.Rowlet.Tornado
	for v := range g.P {
		p := &g.P[v]
		sp := p.Tw // the numbers of the tornado that caught it
		if sp.SpinDuration == 0 {
			sp = g.spinOf(nil)
		}
		if p.Twirl == twirlSpin {
			if b := g.holding(v); b != nil {
				p.X, p.Y = b.X, b.Y
				p.Z = p.TwZ0 + (math.Max(sp.LiftHeight, p.TwZ0)-p.TwZ0)*math.Min(1, (sp.SpinDuration-b.Life)/(sp.SpinDuration/2))
				for p.TwirlIn -= dt; p.TwirlIn < 1e-9; p.TwirlIn += sp.SpinInterval { // a loop so a tiny interval cannot lose ticks
					g.ultNow = p.TwUlt
					g.hit(p, sp.SpinDamage)
					g.ultNow = false
				}
				continue
			}
			p.Twirl = twirlFall
		}
		if p.Twirl == twirlFall {
			if p.Z -= math.Max(sp.LiftHeight, p.TwZ0) / g.cfg.fallTime() * dt; p.Z <= 1e-9 {
				p.Z, p.Twirl, p.Held, p.Tw, p.TwZ0 = 0, twirlNone, false, spinParams{}, 0
				g.ultNow = p.TwUlt
				g.hit(p, sp.LandingDamage)
				g.ultNow, p.TwUlt = false, false
				events = append(events, Event{T: "slam", X: p.X, Y: p.Y, R: tn.Radius})
			}
		}
	}
	return events
}

// grindPillars is what a tornado does to the other player's ice pillars. One it touches is carried: it rises to
// lift_height (as fast as a body falls), moves with the tornado and blocks nothing while it is up, and takes
// spin_damage when first touched and again every spin_interval for as long as the tornado holds it. A pillar the
// tornado no longer touches (it was broken, or it ran out) is let go and comes back down. The tornado itself is
// not hurt by a pillar.
func (g *Game) grindPillars(dt float64) {
	tn := g.cfg.Rowlet.Tornado
	for j := range g.Balls {
		p := &g.Balls[j]
		if !solid(p.K) || p.HP <= 0 {
			continue
		}
		var held *Ball
		for i := range g.Balls {
			t := &g.Balls[i]
			if t.K != ballTornado || t.HP <= 0 || g.side(t.Owner) == g.side(p.Owner) {
				continue
			}
			tx, ty := t.X, t.Y
			if p.Carried {
				tx, ty = t.X0, t.Y0 // it moves with the tornado, so it is judged against where the tornado was
			}
			if math.Hypot(p.X-tx, p.Y-ty) <= g.tornadoRadius(t)+g.ballRadius(p) {
				held = t
				break
			}
		}
		if held == nil {
			p.Carried = false
			continue
		}
		if p.K != ballPillar { // a stone or a rock of the court is worn down where it stands, not lifted
			if p.GrindCD == 0 {
				p.HP -= tn.SpinDamage
				p.GrindCD = tn.SpinInterval
			}
			continue
		}
		p.Carried = true
		p.X = math.Min(math.Max(p.X+held.X-held.X0, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+held.Y-held.Y0, 0), g.court.Width)
		p.Z = math.Min(p.Z+tn.LiftHeight/twirlFallTime*dt, tn.LiftHeight)
		if p.GrindCD == 0 {
			p.HP -= tn.SpinDamage
			p.GrindCD = tn.SpinInterval
		}
	}
}

// spinOf is what the tornado b does to whoever it holds (nil: rowlet.tornado's numbers).
func (g *Game) spinOf(b *Ball) spinParams {
	if b != nil && b.Spin != nil {
		return *b.Spin
	}
	tn := g.cfg.Rowlet.Tornado
	return spinParams{tn.Reach, tn.LiftHeight, tn.SpinDuration, tn.SpinInterval, tn.SpinDamage, tn.LandingDamage}
}

// tornadoRadius is how far a tornado reaches: rowlet.tornado.radius, or its own where Brave Bird made it.
func (g *Game) tornadoRadius(b *Ball) float64 {
	if b.Rad > 0 {
		return b.Rad
	}
	return g.cfg.Rowlet.Tornado.Radius
}
