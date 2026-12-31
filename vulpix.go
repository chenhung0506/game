package main

import "math"

const (
	// pillarMass keeps a pillar where it is when a beam or a punch pushes it by "its mass minus the ball's".
	pillarMass = 1e9
	// pillarBlock is what a pillar takes off a projectile that runs into it: more than any projectile has, so it is spent.
	pillarBlock = 1 << 20
	// maxPillars bounds the pillars alive at once, whatever the config says.
	maxPillars = 200
)

// stepVulpix runs Vulpix's three skills. They do not lock each other: the frost can be laid while a storm runs or
// the beam is held; only the beam roots it.
//
// Frost Field: Vulpix rides an iceberg for spray_duration seconds, sliding fast and leaving a trail of frost; the iceberg
// bursts when it touches the opponent or when the ride is over.
//
// Ice Storm: the storm starts on Vulpix and chases the opponent, striking every `interval` seconds like Thunder. Each
// strike also takes `damage` off every projectile of the other player inside its area.
//
// Freeze Beam: the end of the beam starts `start_distance` from the body along the aim; the stick then moves it over the ground at `speed`, at most `length` from the body; the
// beam hurts nobody, and an ice pillar rises wherever its end passes (not on top of another of Vulpix's).
func (g *Game) stepVulpix(i int, in Input, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	fs, is, fb := g.cfg.Vulpix.FrostField, g.cfg.Vulpix.IceStorm, g.cfg.Vulpix.FreezeBeam
	for _, cd := range []*float64{&p.FrostCD, &p.StormCD, &p.FBeamCD, &p.FBeamIn} {
		if *cd > 0 {
			if *cd -= dt; *cd < 1e-9 {
				*cd = 0
			}
		}
	}

	// ---- Frost Field: ride the iceberg ----
	p.Rode = false
	if in.Skill && p.FrostT == 0 && p.FrostCD == 0 && p.FBeamT == 0 {
		p.FrostT, p.FrostCD = fs.SprayDuration, fs.Cooldown
		p.FrostX, p.FrostY = p.X, p.Y
		g.layFrost(i, p.X, p.Y)
	}
	if p.FrostT > 0 {
		if p.BoundT > 0 { // no movement skill while bound: the iceberg is gone, without a burst
			p.FrostT = 0
		} else {
			dx, dy := float64(in.DX), float64(in.DY)
			if dx == 0 && dy == 0 {
				dx, dy = float64(p.FX), float64(p.FY) // it cannot stop: with no stick it keeps the way it faces
			}
			ux, uy := unit(dx, dy)
			p.Rode = true
			step := math.Min(dt, p.FrostT) // the last step is clipped so the ride covers exactly speed x duration
			x0, y0 := p.X, p.Y
			p.X = math.Min(math.Max(x0+ux*fs.SlideSpeed*step, 0), g.court.Length)
			p.Y = math.Min(math.Max(y0+uy*fs.SlideSpeed*step, 0), g.court.Width)
			for d := math.Hypot(p.X-p.FrostX, p.Y-p.FrostY); d >= fs.Radius; d = math.Hypot(p.X-p.FrostX, p.Y-p.FrostY) {
				p.FrostX += (p.X - p.FrostX) / d * fs.Radius // a bit of frost every `radius` along the way, so the trail has no gap
				p.FrostY += (p.Y - p.FrostY) / d * fs.Radius
				g.layFrost(i, p.FrostX, p.FrostY)
			}
			foe, touched := g.touchedFoe(i, func(f *Player, rad float64) bool {
				return fs.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, p.X, p.Y) <= fs.Radius+rad
			})
			if touched {
				g.hit(foe, fs.ContactDamage)
			}
			if g.hurtSolids(i, fs.Reach, fs.ContactDamage, func(x, y, r float64) bool { return segDist(x, y, x0, y0, p.X, p.Y) <= fs.Radius+r }) {
				touched = true // an iceberg that runs into a pillar, stone or rock bursts on it as on a body
			}
			if p.FrostT -= step; touched || p.FrostT < 1e-9 {
				p.FrostT = 0
				events = append(events, Event{T: "iceburst", X: p.X, Y: p.Y, R: fs.ExplosionRadius})
				if fs.ExplosionRadius > 0 { // the blast leaves a patch of frost as wide as itself
					g.layFrostOf(i, p.X, p.Y, fs.ExplosionRadius)
				}
				for _, j := range g.foes(i) {
					if f := &g.P[j]; fs.Reach.hits(f) && math.Hypot(f.X-p.X, f.Y-p.Y) <= fs.ExplosionRadius+g.radius(j) {
						g.hit(f, fs.ExplosionDamage)
					}
				}
				g.hurtClones(i, fs.Reach, fs.ExplosionDamage, circle(p.X, p.Y, fs.ExplosionRadius))
			}
		}
	}

	// ---- Ice Storm ----
	if ax, ay, aimed := g.handAim(i, in); in.Storm && aimed && p.StormLeft == 0 && p.StormCD == 0 {
		p.StormDX, p.StormDY = ax, ay
		p.StormLeft, p.StormIn, p.StormHits, p.StormCD = is.Strikes, is.Interval, 0, is.Cooldown
		p.StormX, p.StormY = p.X, p.Y
	}
	if p.StormLeft > 0 {
		if foe := g.nearestSeenFoe(i); foe != nil { // chase, without overshooting
			if d := math.Hypot(foe.X-p.StormX, foe.Y-p.StormY); d > 0 {
				p.StormDX, p.StormDY = (foe.X-p.StormX)/d, (foe.Y-p.StormY)/d
				step := math.Min(d, is.FollowSpeed*dt)
				p.StormX += p.StormDX * step
				p.StormY += p.StormDY * step
			}
		} else { // nobody in sight: on the way it was sent (or last went)
			p.StormX = g.clampX(p.StormX + p.StormDX*is.FollowSpeed*dt)
			p.StormY = g.clampY(p.StormY + p.StormDY*is.FollowSpeed*dt)
		}
		p.StormIn -= dt
		for p.StormLeft > 0 && p.StormIn < 1e-9 { // a loop so a tiny interval cannot lose strikes
			events = append(events, Event{T: "storm", X: p.StormX, Y: p.StormY, R: is.Radius})
			for j := range g.Balls { // the storm wears down the other player's projectiles (and pillars) caught in it, whether or not it hits a body
				if b := &g.Balls[j]; g.side(b.Owner) != g.side(i) && math.Hypot(b.X-p.StormX, b.Y-p.StormY) <= is.Radius+g.ballRadius(b) {
					b.HP -= is.Damage
				}
			}
			for _, j := range g.foes(i) {
				if foe := &g.P[j]; is.Reach.hits(foe) && math.Hypot(foe.X-p.StormX, foe.Y-p.StormY) <= is.Radius+g.radius(j) {
					g.hit(foe, is.Damage)
					if p.StormHits++; p.StormHits%is.FreezeHits == 0 {
						if g.freeze(foe, is.FreezeDuration) {
							events = append(events, Event{T: "freeze", X: foe.X, Y: foe.Y})
						}
					}
				}
			}
			p.StormLeft--
			p.StormIn += is.Interval
		}
	}

	// ---- Freeze Beam ----
	if in.Freeze && p.FBeamT == 0 && p.FBeamCD == 0 && p.FrostT == 0 { // not while riding: the beam roots it
		p.FBeamT, p.FBeamCD, p.FBeamIn, p.FBeamHits = fb.ControlDuration, fb.Cooldown, 0, 0
		p.FBeamX, p.FBeamY = g.clampBeamEnd(p, p.X+p.AimX*fb.StartDistance, p.Y+p.AimY*fb.StartDistance)
		g.raisePillars(i, p.FBeamX, p.FBeamY, p.FBeamX, p.FBeamY)
	} else if p.FBeamT > 0 {
		x0, y0 := p.FBeamX, p.FBeamY
		if ux, uy, ok := steerDir(p, in); ok { // the skill's own button dragged, else the walk keys (8-way) or the stick's exact direction
			p.FBeamX, p.FBeamY = g.clampBeamEnd(p, x0+ux*fb.Speed*dt, y0+uy*fb.Speed*dt)
		}
		g.raisePillars(i, x0, y0, p.FBeamX, p.FBeamY)
	}
	if p.FBeamT > 0 {
		events = append(events, g.beamHits(i)...)
		if p.FBeamT -= dt; p.FBeamT < 1e-9 {
			p.FBeamT = 0
		}
	}
	return events
}

// beamHits cuts slot i's beam short at the first opponent in its way and hurts that opponent once per `interval`. The beam is a
// band `width` wide from the body to the stick's spot; an opponent inside the height band stops it where it first touches it,
// which is the surface of the body nearest Vulpix, not its centre.
func (g *Game) beamHits(i int) []Event {
	p, fb := &g.P[i], g.cfg.Vulpix.FreezeBeam
	p.FBeamEX, p.FBeamEY = p.FBeamX, p.FBeamY
	l := math.Hypot(p.FBeamX-p.X, p.FBeamY-p.Y)
	if l == 0 {
		return nil
	}
	ux, uy := (p.FBeamX-p.X)/l, (p.FBeamY-p.Y)/l
	var events []Event
	first, at := -1, l
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if f.HP <= 0 || !fb.Reach.hits(f) {
			continue
		}
		r := fb.Width/2 + g.radius(j)
		d := segDist(f.X, f.Y, p.X, p.Y, p.FBeamX, p.FBeamY)
		if d > r {
			continue
		}
		t := math.Max(0, (f.X-p.X)*ux+(f.Y-p.Y)*uy) - math.Sqrt(math.Max(0, r*r-d*d))
		if t = math.Min(math.Max(t, 0), l); t <= at { // a foe just past the end of the beam is touched by its rounded tip: the beam stays as it is
			first, at = j, t
		}
	}
	end := at
	if first < 0 {
		end = l
	}
	g.hurtSolidsEvery(i, fb.Reach, fb.Damage, fb.Interval, func(x, y, r float64) bool { // the beam wears down what stands in its band, as far as it reaches
		return segDist(x, y, p.X, p.Y, p.X+ux*end, p.Y+uy*end) <= fb.Width/2+r
	})
	if first < 0 {
		return nil
	}
	p.FBeamEX, p.FBeamEY = p.X+ux*at, p.Y+uy*at
	if p.FBeamIn > 0 {
		return nil
	}
	foe := &g.P[first]
	g.hit(foe, fb.Damage)
	p.FBeamIn = fb.Interval
	if p.FBeamHits++; fb.FreezeHits > 0 && p.FBeamHits%fb.FreezeHits == 0 {
		if g.freeze(foe, fb.FreezeDuration) {
			events = append(events, Event{T: "freeze", X: foe.X, Y: foe.Y})
		}
	}
	return events
}

// clampBeamEnd keeps the end of p's beam inside the court and within the beam's length of the body.
func (g *Game) clampBeamEnd(p *Player, x, y float64) (float64, float64) {
	x, y = math.Min(math.Max(x, 0), g.court.Length), math.Min(math.Max(y, 0), g.court.Width)
	if d, l := math.Hypot(x-p.X, y-p.Y), g.cfg.Vulpix.FreezeBeam.Length; d > l {
		x, y = p.X+(x-p.X)/d*l, p.Y+(y-p.Y)/d*l
	}
	return x, y
}

// raisePillars raises player i's pillars along the way the beam's end went from (x0, y0) to (x1, y1) in one step.
// The way is sampled finer than a pillar is wide, so a fast end leaves no gap (neighbours end up 1.5 to 1.9 radii apart, less than a diameter); a spot within 1.5 radii of one of
// i's living pillars gets none, so sweeping back and forth does not pile them up.
func (g *Game) raisePillars(i int, x0, y0, x1, y1 float64) {
	fb := g.cfg.Vulpix.FreezeBeam
	gap := fb.PillarRadius * 1.5
	n := int(math.Ceil(math.Hypot(x1-x0, y1-y0) / (gap / 4)))
	for k := 0; k <= n; k++ {
		x, y := x1, y1
		if n > 0 {
			x, y = x0+(x1-x0)*float64(k)/float64(n), y0+(y1-y0)*float64(k)/float64(n)
		}
		free, total := true, 0
		for j := range g.Balls {
			if b := &g.Balls[j]; b.K == ballPillar {
				total++
				free = free && !(b.Owner == i && b.HP > 0 && math.Hypot(b.X-x, b.Y-y) < gap)
			}
		}
		if free && total < maxPillars {
			g.Balls = append(g.Balls, Ball{K: ballPillar, Owner: i, X: x, Y: y, HP: fb.PillarHP, Life: fb.PillarDuration})
		}
	}
}

// frostFactor is how much faster or slower than usual slot i walks where it stands: on its own frost by `boost`,
// on the other's by `slow`, on both (patches overlap) both at once. It only counts at the heights of the frost
// field's band.
func (g *Game) frostFactor(i int) float64 {
	fs := g.cfg.Vulpix.FrostField
	p := &g.P[i]
	if len(g.Frost) == 0 || !fs.Reach.hits(p) {
		return 1
	}
	own, foe := false, false
	for _, f := range g.Frost {
		w := fs.Radius
		if f.R > 0 {
			w = f.R
		}
		if math.Hypot(p.X-f.X, p.Y-f.Y) <= w {
			own, foe = own || g.side(f.Owner) == g.side(i), foe || g.side(f.Owner) != g.side(i)
		}
	}
	v := 1.0
	if own {
		v *= 1 + fs.Boost
	}
	if foe {
		v *= 1 - fs.Slow
	}
	return v
}

// maxFrost bounds the bits of frost on the court, whatever the config says (the oldest are dropped first).
const maxFrost = 1500

// layFrost leaves a bit of slot i's trail at (x, y).
func (g *Game) layFrost(i int, x, y float64) { g.layFrostOf(i, x, y, 0) }

// layFrostOf leaves slot i's frost, r wide (0 = as wide as the trail), at (x, y).
func (g *Game) layFrostOf(i int, x, y, r float64) {
	g.Frost = append(g.Frost, Frost{Owner: i, X: x, Y: y, R: r, Left: g.cfg.Vulpix.FrostField.Duration})
	if over := len(g.Frost) - maxFrost; over > 0 {
		g.Frost = g.Frost[over:]
	}
}

// tickFrost melts the frost.
func (g *Game) tickFrost(dt float64) {
	kept := g.Frost[:0]
	for _, f := range g.Frost {
		if f.Left -= dt; f.Left > 1e-9 {
			kept = append(kept, f)
		}
	}
	g.Frost = kept
}

// blockByPillars pushes slot i out of the other player's pillars and stones it overlaps: each is a solid disc for anyone
// but its owner, at the heights of its own skill's band. Two passes, so being pushed out of one into the next is
// settled; a body walled in by a ring of them is simply held until one melts or breaks.
func (g *Game) blockByPillars(i int) {
	p := &g.P[i]
	for pass := 0; pass < 2; pass++ {
		for j := range g.Balls {
			b := &g.Balls[j]
			if !solid(b.K) || g.side(b.Owner) == g.side(i) || b.HP <= 0 || b.Z > 0 { // one in the air (a tornado has it) blocks nothing
				continue
			}
			reach, r := g.solidBody(b)
			if !reach.hits(p) {
				continue
			}
			if gap := g.radius(i) + r; math.Hypot(p.X-b.X, p.Y-b.Y) < gap {
				p.X, p.Y = g.pushedAway(p.X, p.Y, b.X, b.Y, gap-math.Hypot(p.X-b.X, p.Y-b.Y), 1, 0)
			}
		}
	}
}

// solidBody is the heights a pillar, an icicle or a stone blocks at, and its radius.
func (g *Game) solidBody(b *Ball) (Reach, float64) {
	fb := g.cfg.Vulpix.FreezeBeam
	switch {
	case b.K == ballRock:
		if b.Rad > 0 {
			return rockReach, b.Rad
		}
		return rockReach, g.cfg.Terrain.Rock.Radius
	case b.K == ballStone:
		rt := g.cfg.Golem.RockTomb
		return rt.Reach, rt.StoneRadius
	case b.Rad > 0: // one of Glaciate's icicles
		return g.cfg.Vulpix.Glaciate.Reach, b.Rad
	}
	return fb.Reach, fb.PillarRadius
}
