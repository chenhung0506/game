package main

import "math"

// burstCast is one Burst Punch that has come out: where its fist is, the seconds since, how many of its explosions have gone off, and how many times each foe has been caught by them
// (the more it was, the higher the next one throws it).
type burstCast struct {
	Owner int
	Count int  // how many explosions it lets off
	Fin   bool // the finale has gone off
	Ult   bool // thrown by the Gigantamax Machamp, so what it does is its ultimate's (Ash's is not)
	X, Y  float64
	T     float64
	N     int
	Hits  [maxSlots]int
}

// burstCfg is the Burst Punch a body of this kind throws: Ash's own, or the Gigantamax Machamp's.
func (g *Game) burstCfg(kind int) BurstPunchCfg {
	if kind == ash {
		return g.cfg.Ash.BurstPunch
	}
	return g.cfg.Machamp.Gigantamax.BurstPunch
}

// burstReach is how far ahead of player i the Burst Punch's fist comes out: on the nearest foe, so the cylinder has it in the middle, but never further than `distance`.
func (g *Game) burstReach(i int) float64 {
	return math.Min(g.burstCfg(g.P[i].Kind).Distance, dist(&g.P[i], &g.P[g.nearestFoe(i)]))
}

// burstPunch brings the fist out along the direction it was aimed (at the nearest foe), as far as that foe stands but no further than `distance`: the explosions go off round that point
// from now on (stepBursts).
func (g *Game) burstPunch(i int) []Event {
	p, bp := &g.P[i], g.burstCfg(g.P[i].Kind)
	reach := g.burstReach(i)
	x := math.Min(math.Max(p.X+p.BpX*reach, 0), g.court.Length)
	y := math.Min(math.Max(p.Y+p.BpY*reach, 0), g.court.Width)
	g.Bursts = append(g.Bursts, burstCast{Owner: i, Ult: p.gigantamax(), Count: cmp(p.BpCount, bp.Count), X: x, Y: y})
	return []Event{{T: "bpunch", S: i, X: x, Y: y, R: bp.Radius, DX: p.BpX, DY: p.BpY, L: bp.Duration}}
}

// stepBursts lets off the explosions that are due: `count` of them spread evenly over `duration` seconds (the first the moment the fist comes out), each at a random place in the
// cylinder round the fist. A cast goes on to its end whatever becomes of whoever threw it.
func (g *Game) stepBursts(dt float64) []Event {
	if len(g.Bursts) == 0 {
		return nil
	}
	var events []Event
	kept := g.Bursts[:0]
	for _, c := range g.Bursts {
		bp := g.burstCfg(g.P[c.Owner].Kind)
		due := c.Count
		if bp.Duration > 0 {
			due = min(c.Count, int(c.T/bp.Duration*float64(c.Count))+1)
		}
		for ; c.N < due; c.N++ {
			if c.Ult { // the Gigantamax Machamp's explosions are its ultimate's damage, Ash's are not
				events = append(events, g.explodeUlt(&c)...)
			} else {
				events = append(events, g.explode(&c)...)
			}
		}
		if c.N >= c.Count && !c.Fin && bp.FinaleRadius > 0 { // the last, highest explosion has gone off: the big one at the top
			c.Fin = true
			if c.Ult {
				events = append(events, g.finaleUlt(&c)...)
			} else {
				events = append(events, g.finale(&c)...)
			}
		}
		if c.T += dt; c.N < c.Count {
			kept = append(kept, c)
		}
	}
	g.Bursts = kept
	return events
}

// explode lets off one of a cast's explosions at a random point of its cylinder: every foe it touches (the sphere of `explosion_radius`; a body under the ground is out of reach)
// takes the damage and is thrown up, higher for each time it has been caught in this cast. (c.N is the number of this one.)
func (g *Game) explodeUlt(c *burstCast) []Event {
	defer g.ultimateDamage()()
	return g.explode(c)
}

func (g *Game) explode(c *burstCast) []Event {
	bp := g.burstCfg(g.P[c.Owner].Kind)
	a, r := g.rng.Float64()*2*math.Pi, bp.Radius*math.Sqrt(g.rng.Float64())
	// the cylinder is filled from the ground up: the n-th of `count` explosions is at a random height of the n-th slice of it
	x, y, z := c.X+math.Cos(a)*r, c.Y+math.Sin(a)*r, (float64(c.N)+g.rng.Float64())/float64(c.Count)*bp.Height
	for _, j := range g.foes(c.Owner) {
		foe := &g.P[j]
		if foe.Z < 0 || math.Hypot(foe.X-x, foe.Y-y) > bp.ExplosionRadius+g.radius(j) || math.Abs(foe.Z-z) > bp.ExplosionRadius {
			continue
		}
		g.hit(foe, bp.ExplosionDamage)
		c.Hits[j]++
		g.relaunch(foe, math.Min(bp.ExplosionHeight+float64(c.Hits[j]-1)*bp.HeightGain, bp.LaunchCap), bp.LaunchDuration)
	}
	if z <= bp.ExplosionRadius { // a clone is on the ground: only the low explosions of the column reach it
		g.hurtClones(c.Owner, anyReach, bp.ExplosionDamage, circle(x, y, bp.ExplosionRadius))
	}
	return []Event{{T: "bpboom", S: c.Owner, X: x, Y: y, Z: z, R: bp.ExplosionRadius}}
}

// relaunch throws f up to `height` and holds it there `duration` seconds: one that is up already (or coming down) is thrown on from where it is, higher if this is higher, and its
// time in the air starts again. A body something else holds (a tornado) is left to it.
func (g *Game) relaunch(f *Player, height, duration float64) {
	if !f.Juggle {
		g.launch(f, height, duration)
		return
	}
	f.JuggleH, f.JuggleT = math.Max(f.JuggleH, height), duration
}

// cmp is a if it is set, else b.
func cmp(a, b int) int {
	if a > 0 {
		return a
	}
	return b
}

// takeBurstBonus fixes the gathering time and the number of explosions of the Burst Punch p is starting.
func (g *Game) takeBurstBonus(p *Player) {
	bp := g.burstCfg(p.Kind)
	p.BpCharge, p.BpCount = bp.ChargeDuration, min(maxBursts, bp.Count)
}

func (g *Game) finaleUlt(c *burstCast) []Event {
	defer g.ultimateDamage()()
	return g.finale(c)
}

// finale is the big explosion at the top of a cast's cylinder, on its axis: every foe in reach takes its damage once.
func (g *Game) finale(c *burstCast) []Event {
	bp := g.burstCfg(g.P[c.Owner].Kind)
	z := bp.Height
	for _, j := range g.foes(c.Owner) {
		foe := &g.P[j]
		if foe.Z < 0 || math.Hypot(foe.X-c.X, foe.Y-c.Y) > bp.FinaleRadius+g.radius(j) || math.Abs(foe.Z-z) > bp.FinaleRadius {
			continue
		}
		g.hit(foe, bp.FinaleDamage)
	}
	if z <= bp.FinaleRadius {
		g.hurtClones(c.Owner, anyReach, bp.FinaleDamage, circle(c.X, c.Y, bp.FinaleRadius))
	}
	return []Event{{T: "bpfinale", S: c.Owner, X: c.X, Y: c.Y, Z: z, R: bp.FinaleRadius}}
}
