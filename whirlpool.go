package main

import "math"

// Gyarados's ultimate, the Rain Whirlpool (Z; see WhirlpoolCfg): the press empties the charge, the sky darkens and the rain begins, Gyarados gathers rooted for
// `ring_duration`, and a whirlpool opens in front of it. It drags the foes in it toward its middle and hurts them every `interval` seconds, and `duration`
// seconds after it opened a column of water bursts from the middle and throws them up; they take damage for the blow and for the fall. The whirlpool is the
// ground's, not Gyarados's: it goes on whatever becomes of Gyarados, and is cleared with the round.

// maxWhirls is the most whirlpools open at once, whatever the config says.
const maxWhirls = 4

// whirlpool is one that is open: where, how long it has been open, and the seconds to its next bite.
type whirlpool struct {
	Owner int
	X, Y  float64
	T     float64 // seconds it has been open
	Next  float64 // seconds to the next damage
}

// stepWhirlCast runs Z for Gyarados. It says whether Gyarados is rooted by the gathering.
func (g *Game) stepWhirlCast(i int, in Input, u Ultimate, dt float64) ([]Event, bool) {
	p, wp := &g.P[i], g.cfg.Gyarados.Whirlpool
	if p.UltT == 0 {
		if !in.Ult || p.Charge < u.Max || p.Held || p.FrozenT > 0 || p.StunT > 0 || p.surfing() || p.TailT > 0 || p.BeamT > 0 || p.SweepT > 0 || p.RechargeT > 0 {
			return nil, false
		}
		if !dragged(in) && (g.manualAim(i) || g.nearestSeenFoe(i) == nil) { // 禁用自動攻擊: a tap casts nothing // nothing to open it on: keep the charge
			return nil, false
		}
		if p.WhirlSpotted = dragged(in); p.WhirlSpotted {
			p.WhirlSpotX, p.WhirlSpotY = g.draggedSpot(i, in, wp.Distance)
		}
		p.Charge = 0
		// the rain begins now and lasts through the gathering, the whirlpool and the geyser, and `rain_linger` after it
		rain := Event{T: "whirlrain", X: p.X, Y: p.Y, S: i, L: wp.RingDuration + wp.Duration + wp.RainLinger}
		if p.UltT = wp.RingDuration; p.UltT == 0 {
			return append([]Event{rain}, g.openWhirl(i)...), false
		}
		return []Event{rain}, true
	}
	if p.UltT -= dt; p.UltT < 1e-9 {
		p.UltT = 0
		return g.openWhirl(i), true // rooted through the tick it opens, free from the next
	}
	return nil, true
}

// openWhirl opens the whirlpool on the nearest foe as it stands now, like Glaciate's circle: right on it if it is within `distance` of Gyarados, else `distance` from Gyarados
// toward it. With no foe to aim at it opens `distance` in front (the way Gyarados faces). It is kept inside the court.
func (g *Game) openWhirl(i int) []Event {
	p, wp := &g.P[i], g.cfg.Gyarados.Whirlpool
	ux, uy := unit(float64(p.FX), float64(p.FY))
	d := wp.Distance
	if foes := g.foes(i); len(foes) > 0 {
		foe := g.nearestSeenFoe(i)
		if foe == nil { // it hid while this was gathering: where it was last seen
			foe = &g.P[g.nearestFoe(i)]
		}
		fx, fy := seenSpot(foe)
		if dx, dy := fx-p.X, fy-p.Y; math.Hypot(dx, dy) > 1e-6 {
			ux, uy = dx/math.Hypot(dx, dy), dy/math.Hypot(dx, dy)
			d = math.Min(math.Hypot(dx, dy), wp.Distance)
		}
	}
	x := math.Min(math.Max(p.X+ux*d, 0), g.court.Length)
	y := math.Min(math.Max(p.Y+uy*d, 0), g.court.Width)
	if p.WhirlSpotted { // the spot dragged out by hand
		x, y = p.WhirlSpotX, p.WhirlSpotY
	}
	if len(g.Whirls) >= maxWhirls {
		g.Whirls = g.Whirls[1:]
	}
	g.Whirls = append(g.Whirls, whirlpool{Owner: i, X: x, Y: y, Next: wp.Interval})
	return []Event{{T: "whirl", X: x, Y: y, S: i, R: wp.Radius, L: wp.Duration, K: p.Kind}}
}

// tickWhirls runs the open whirlpools: the foes in one are dragged to its middle and bitten every `interval` seconds, and when its time is up the geyser bursts.
func (g *Game) tickWhirls(dt float64) []Event {
	if len(g.Whirls) == 0 {
		return nil
	}
	defer g.ultimateDamage()()
	wp := g.cfg.Gyarados.Whirlpool
	var events []Event
	kept := g.Whirls[:0]
	for _, w := range g.Whirls {
		bite := false
		if w.Next -= dt; w.Next <= 1e-9 {
			bite, w.Next = true, w.Next+wp.Interval
		}
		for _, j := range g.foes(w.Owner) {
			foe := &g.P[j]
			d := math.Hypot(w.X-foe.X, w.Y-foe.Y)
			if !wp.Reach.hits(foe) || d > wp.Radius+g.radius(j) {
				continue
			}
			if !foe.Held && d > 1e-9 { // a body something else holds stays where it is (the practice dummy is dragged too, like the Devour's)
				step := math.Min(wp.Gravity*dt, d)
				foe.X, foe.Y = foe.X+(w.X-foe.X)/d*step, foe.Y+(w.Y-foe.Y)/d*step
			}
			if bite {
				g.hit(foe, wp.Damage)
			}
		}
		if bite {
			g.hurtClones(w.Owner, wp.Reach, wp.Damage, circle(w.X, w.Y, wp.Radius))
		}
		if w.T += dt; w.T+1e-9 >= wp.Duration {
			events = append(events, g.geyser(w)...)
			continue
		}
		kept = append(kept, w)
	}
	g.Whirls = kept
	return events
}

// geyser is the column of water that bursts from the middle of a whirlpool whose time is up.
func (g *Game) geyser(w whirlpool) []Event {
	wp := g.cfg.Gyarados.Whirlpool
	for _, j := range g.foes(w.Owner) {
		foe := &g.P[j]
		if !wp.Reach.hits(foe) || math.Hypot(foe.X-w.X, foe.Y-w.Y) > wp.GeyserRadius+g.radius(j) {
			continue
		}
		g.hit(foe, wp.GeyserDamage)
		if !foe.Held { // a body something else holds is hurt but not thrown
			g.launch(foe, wp.LaunchHeight, wp.LaunchDuration)
			if foe.Juggle {
				foe.JuggleFall = wp.FallDamage
			}
		}
	}
	g.hurtClones(w.Owner, wp.Reach, wp.GeyserDamage, circle(w.X, w.Y, wp.GeyserRadius))
	return []Event{{T: "geyser", X: w.X, Y: w.Y, R: wp.GeyserRadius, Z: wp.LaunchHeight, S: w.Owner}}
}
