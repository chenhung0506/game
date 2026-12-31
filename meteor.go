package main

import (
	"fmt"
	"math"
)

// MeteorShowerCfg is the Gigantamax Charizard's Meteor Shower, in place of its Seismic Toss. Charizard stands
// charge_duration seconds while the lane is shown, then fire meteors fall one after another along a lane `distance`
// long and `width` wide from where it stood: count of them, the first at its feet and the last at the far end, over
// `duration` seconds, each falling for fall_duration. A foe in a meteor's blast (radius) is hurt and swept along: it
// stays with the front of the shower, hit by every meteor after, until the far end of the lane.
type MeteorShowerCfg struct {
	Reach
	ChargeDuration float64 `json:"charge_duration"`
	Distance       float64 `json:"distance"`
	Width          float64 `json:"width"`
	Duration       float64 `json:"duration"`
	FallDuration   float64 `json:"fall_duration"`
	Count          int     `json:"count"`
	Radius         float64 `json:"radius"`
	Damage         int     `json:"damage"`
	Cooldown       float64 `json:"cooldown"`
	Scale          float64 `json:"scale"` // size of the falling rock and its burst of fire (drawing only)
}

const maxMeteors = 100

func (c MeteorShowerCfg) validate() error {
	if !(c.Distance > 0) || !(c.Width > 0) || !(c.Duration > 0) || !(c.Radius > 0) || !(c.Scale > 0) || c.Count < 2 || c.Count > maxMeteors {
		return fmt.Errorf("charizard.gigantamax.meteor_shower: distance, width, duration, radius and scale must be above 0 and count 2..%d", maxMeteors)
	}
	if c.ChargeDuration < 0 || c.FallDuration < 0 || c.Damage < 0 || c.Cooldown < 0 || c.MinHeight < 0 || c.MaxHeight < c.MinHeight {
		return fmt.Errorf("charizard.gigantamax.meteor_shower: times, damage, cooldown and heights must not be negative, and max_height not below min_height")
	}
	return nil
}

// shower is a Meteor Shower going on: it carries on by itself once Charizard has called it.
type shower struct {
	Owner        int
	X, Y, DX, DY float64 // where the lane starts and the unit way it runs
	T            float64 // seconds since the first meteor was called
	Called, Fell int     // meteors announced, and landed
	// each announced meteor's place in the lane: along it and across it
	Along, Across []float64
}

// startShower begins the wind-up of slot i's Meteor Shower along (dx, dy): the way aimed by hand, else at the foe in sight
// (seenAim). The stick is ignored.
func (g *Game) startShower(i int, dx, dy float64) {
	p := &g.P[i]
	ms := g.cfg.Charizard.Gigantamax.MeteorShower
	p.MetX, p.MetY = dx, dy
	p.MetT, p.TossCD = ms.ChargeDuration, ms.Cooldown // TossCD: it is on the toss's button
	if p.MetT == 0 {
		g.callShower(i)
	}
}

func (g *Game) callShower(i int) {
	p := &g.P[i]
	g.Showers = append(g.Showers, &shower{Owner: i, X: p.X, Y: p.Y, DX: p.MetX, DY: p.MetY})
}

// stepWindup counts down the wind-up; a stun, a freeze or a catch during it loses the shower.
func (g *Game) stepShowerWindup(i int, dt float64) {
	p := &g.P[i]
	if p.MetT <= 0 {
		return
	}
	if p.FrozenT > 0 || p.StunT > 0 || p.Held {
		p.MetT = 0
		return
	}
	if p.MetT -= dt; p.MetT < 1e-9 {
		p.MetT = 0
		g.callShower(i)
	}
}

// stepShowers drops the meteors of every shower and carries the foes they have caught along the lane.
func (g *Game) stepShowers(dt float64) []Event {
	ms := g.cfg.Charizard.Gigantamax.MeteorShower
	var events []Event
	defer g.ultimateDamage()() // the Gigantamax Charizard's: all of it is its ultimate's
	kept := g.Showers[:0]
	for _, s := range g.Showers {
		s.T += dt
		at := func(along, across float64) (float64, float64) {
			return math.Min(math.Max(s.X+s.DX*along-s.DY*across, 0), g.court.Length), math.Min(math.Max(s.Y+s.DY*along+s.DX*across, 0), g.court.Width)
		}
		gap := ms.Duration / float64(ms.Count-1)
		// call the next meteors: onto a foe the shower already carries, else anywhere across the lane
		for s.Called < ms.Count && s.T >= float64(s.Called)*gap {
			along := ms.Distance * float64(s.Called) / float64(ms.Count-1)
			across := (g.rng.Float64() - 0.5) * math.Max(0, ms.Width-ms.Radius)
			for j := range g.P {
				if f := &g.P[j]; f.MetBy == s.Owner+1 {
					across = f.MetOff
					break
				}
			}
			s.Along, s.Across = append(s.Along, along), append(s.Across, across)
			x, y := at(along, across)
			events = append(events, Event{T: "metfall", X: x, Y: y, R: ms.Radius, L: ms.FallDuration, S: s.Owner})
			s.Called++
		}
		// the front of the shower: where the meteor landing now is
		front := ms.Distance * math.Min(math.Max((s.T-ms.FallDuration)/ms.Duration, 0), 1)
		for j := range g.P {
			if f := &g.P[j]; f.MetBy == s.Owner+1 {
				f.MetAlong = math.Max(f.MetAlong, front)
				f.X, f.Y = at(f.MetAlong, f.MetOff)
			}
		}
		for ; s.Fell < s.Called && s.T >= float64(s.Fell)*gap+ms.FallDuration; s.Fell++ {
			x, y := at(s.Along[s.Fell], s.Across[s.Fell])
			events = append(events, Event{T: "meteor", X: x, Y: y, R: ms.Radius, S: s.Owner})
			for _, j := range g.foes(s.Owner) {
				f := &g.P[j]
				carried := f.MetBy == s.Owner+1
				if !carried && (f.Held || f.Twirl != twirlNone || f.airborne() || !ms.Reach.hits(f)) {
					continue
				}
				dx, dy := f.X-s.X, f.Y-s.Y
				along, across := dx*s.DX+dy*s.DY, dy*s.DX-dx*s.DY
				r := g.radius(j)
				if !carried && (along < -r || along > ms.Distance+r || math.Abs(across) > ms.Width/2+r || math.Hypot(f.X-x, f.Y-y) > ms.Radius+r) {
					continue
				}
				if !carried {
					f.Held, f.VZ, f.Z = true, 0, 0
					f.MetBy, f.MetOff = s.Owner+1, math.Min(math.Max(across, -ms.Width/2), ms.Width/2)
					f.MetAlong = math.Min(math.Max(along, 0), ms.Distance)
				}
				g.hit(f, ms.Damage)
			}
			g.hurtClones(s.Owner, ms.Reach, ms.Damage, func(cx, cy, cr float64) bool { return math.Hypot(cx-x, cy-y) <= ms.Radius+cr })
		}
		if s.Fell < ms.Count {
			kept = append(kept, s)
			continue
		}
		for j := range g.P { // the far end: let go
			if f := &g.P[j]; f.MetBy == s.Owner+1 {
				f.MetBy, f.MetOff, f.MetAlong, f.Held = 0, 0, 0, false
			}
		}
	}
	g.Showers = kept
	return events
}
