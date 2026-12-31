package main

import "math"

// The Gigantamax Eevee (Z, see EeveeGmaxCfg): the main button is the Gigantamax Hug (a wave ride like Ram's with no flames; what it runs into is drawn into the fur of its
// chest, and a wall does not stop it), J the Swift Stars (stars called down from the sky on the nearest foe, at 45 degrees from Eevee's side of it), K is still Ram.

// maxStarCasts bounds the Swift Stars running at once.
const maxStarCasts = 4

// starCast is a Swift Stars that is still calling its stars.
type starCast struct {
	Owner int
	T     float64 // seconds since it began
	N     int     // stars called so far
	Fixed bool    // they all fall on the spot chosen by hand
	Chase bool    // that spot is only where the first star falls (禁用自動攻擊): the rest hunt the foe
	X, Y  float64
}

// stepEeveeGmax runs the Gigantamax Eevee's skills; it says whether Eevee is rooted (calling up or riding the hug, or Ram).
func (g *Game) stepEeveeGmax(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	gm := g.cfg.Eevee.Gigantamax
	em := gm.Embrace
	if p.EvEmb && !p.surfing() && !g.carrying(i) { // the hug is over and what it carried has been let go
		p.EvEmb = false
	}
	if in.Skill && !p.surfing() && !p.EvEmb && p.WaveCD == 0 && p.Z == 0 && !p.EvRide && p.EvFinLeft == 0 && p.StarT == 0 {
		p.WaveCD, p.SurfT, p.SurfLeft, p.EvEmb = em.Cooldown, em.SummonDuration, em.Distance, true
		p.SurfX, p.SurfY = g.surfDir(i, in)
		events = append(events, Event{T: "evhug", S: i, X: p.X, Y: p.Y, R: em.Width, DX: p.SurfX, DY: p.SurfY})
	}
	rooted := p.surfing()
	if p.SurfT > 0 {
		if p.SurfT -= dt; p.SurfT < 1e-9 {
			p.SurfT = 0
		}
	} else if p.SurfLeft > 0 {
		events = append(events, g.surf(i, math.Min(em.Speed*dt, p.SurfLeft))...)
	}
	if sd := gm.Sand; in.Ram && p.SandCD == 0 && p.SandT == 0 && p.StarT == 0 && !p.surfing() && !p.EvEmb && p.Z == 0 {
		p.SandCD, p.SandT = sd.Cooldown, sd.ChannelingDuration
		if p.SandT == 0 {
			p.SandT = float64(sd.Count) * sd.Interval
		}
		ux, uy := g.castDir(i, Input{}) // the foe, and the sand goes that way: behind Eevee, which has turned its back on it
		for n := 0; n < sd.Count; n++ {
			g.Sands = append(g.Sands, sandWave{Owner: i, X: p.X, Y: p.Y, DX: ux, DY: uy, Wait: float64(n) * sd.Interval})
		}
	}
	if p.SandT > 0 {
		rooted = true
		if p.SandT -= dt; p.SandT < 1e-9 {
			p.SandT = 0
		}
	}

	if st := gm.Stars; in.Pounce && p.StarCD == 0 && len(g.Stars) < maxStarCasts && g.spotCast(i, in, st.AimRange) {
		p.StarCD, p.StarT = st.Cooldown, st.ChannelingDuration
		if p.StarT == 0 {
			p.StarT = float64(st.Count) * st.Interval
		}
		g.Stars = append(g.Stars, starCast{Owner: i, Fixed: p.UltSpotted, Chase: p.UltChase, X: p.UltSpotX, Y: p.UltSpotY})
	}
	if p.StarT > 0 { // calling the stars down: it cannot move
		rooted = true
		if p.StarT -= dt; p.StarT < 1e-9 {
			p.StarT = 0
		}
	}
	return events, rooted
}

// sandWave is one fan of Sand-Attack: Wait seconds until it leaves, then R is how far its front has run.
type sandWave struct {
	Owner  int
	X, Y   float64
	DX, DY float64
	Wait   float64
	R      float64
	Gone   bool // it has left (the event was sent)
	Hit    [maxSlots]bool
}

// stepSands lets the fans leave and runs them out, hurting and knocking back each foe the front passes, once per fan.
func (g *Game) stepSands(dt float64) []Event {
	var events []Event
	sd := g.cfg.Eevee.Gigantamax.Sand
	half := math.Cos(sd.Angle / 2 * math.Pi / 180)
	kept := g.Sands[:0]
	for _, w := range g.Sands {
		if !w.Gone {
			if w.Wait -= dt; w.Wait > 1e-9 {
				kept = append(kept, w)
				continue
			}
			w.Gone = true
			events = append(events, Event{T: "evsand", S: w.Owner, X: w.X, Y: w.Y, DX: w.DX, DY: w.DY, R: sd.Length})
		}
		prev := w.R
		w.R += sd.Speed * dt
		func() {
			defer g.ultimateDamage()()
			for _, j := range g.foes(w.Owner) {
				f := &g.P[j]
				dx, dy := f.X-w.X, f.Y-w.Y
				d := math.Hypot(dx, dy)
				if w.Hit[j] || !sd.Reach.hits(f) || d-g.radius(j) > w.R || d+g.radius(j) < w.R-sd.Width || (d > 1e-9 && (dx*w.DX+dy*w.DY)/d < half) {
					continue
				}
				w.Hit[j] = true
				g.hit(f, sd.Damage)
				g.knockBack(w.X, w.Y, f, sd.Knockback, w.DX, w.DY)
			}
			g.hurtClones(w.Owner, sd.Reach, sd.Damage, func(x, y, r float64) bool { // a clone is hit as the front crosses it
				dx, dy := x-w.X, y-w.Y
				d := math.Hypot(dx, dy)
				return d > prev && d <= w.R && (d < 1e-9 || (dx*w.DX+dy*w.DY)/d >= half)
			})
		}()
		if w.R < sd.Length+sd.Width {
			kept = append(kept, w)
		}
	}
	g.Sands = kept
	return events
}

// carrying reports whether a wave of slot i still carries a body.
func (g *Game) carrying(i int) bool {
	for v := range g.P {
		if g.P[v].SurfBy == i+1 {
			return true
		}
	}
	return false
}

// stepStars calls the stars of every Swift Stars that is running: one every `interval` seconds, each on the nearest foe as it is then, coming down from Eevee's side of it.
func (g *Game) stepStars(dt float64) []Event {
	st := g.cfg.Eevee.Gigantamax.Stars
	kept := g.Stars[:0]
	for _, c := range g.Stars {
		c.T += dt
		for c.N < st.Count && float64(c.N)*st.Interval <= c.T+1e-9 {
			c.N++
			if len(g.foes(c.Owner)) == 0 || len(g.Icicles) >= maxIcicles {
				continue
			}
			o := &g.P[c.Owner]
			x, y := c.X, c.Y
			if !c.Fixed || (c.Chase && c.N > 1) { // under 禁用自動攻擊 only the first star falls on the spot dragged out
				x, y, _ = g.homeOn(c.Owner, o.X, o.Y)
			}
			dx, dy := 1.0, 0.0
			if d := math.Hypot(o.X-x, o.Y-y); d > 1e-6 {
				dx, dy = (o.X-x)/d, (o.Y-y)/d // it comes in from Eevee's side
			}
			g.Icicles = append(g.Icicles, icicle{Owner: c.Owner, X: x, Y: y, T: st.FallDuration, St: true, DX: dx, DY: dy})
		}
		if c.N < st.Count {
			kept = append(kept, c)
		}
	}
	g.Stars = kept
	return nil
}

// landStar is a star coming down: the foes within its radius take the damage.
func (g *Game) landStar(ic icicle) []Event {
	defer g.ultimateDamage()()
	st := g.cfg.Eevee.Gigantamax.Stars
	for _, j := range g.foes(ic.Owner) {
		if f := &g.P[j]; st.Reach.hits(f) && math.Hypot(f.X-ic.X, f.Y-ic.Y) <= st.Radius+g.radius(j) {
			g.hit(f, st.Damage)
			g.knockBack(ic.X, ic.Y, f, st.Knockback, -ic.DX, -ic.DY)
		}
	}
	g.hurtClones(ic.Owner, st.Reach, st.Damage, circle(ic.X, ic.Y, st.Radius))
	return []Event{{T: "evstar", X: ic.X, Y: ic.Y, R: st.Radius, S: ic.Owner, DX: ic.DX, DY: ic.DY}}
}
