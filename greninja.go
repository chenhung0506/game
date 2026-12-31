package main

import (
	"fmt"
	"math"
)

// greninjaCfg is Config.Greninja: a ninja that fights with clones.
//
// X Slash (Skill): it leaves a clone where it stood and slashes forward `distance` at `speed`. It passes through the foes on the way: each is cut once by an X (`damage`),
// and each cut leaves another clone where it happened, and so does the end of the run; a slash that touches nobody leaves only the clone at its start.
// Substitute (J): `count` clones appear at random spots within `radius` of it, and it jumps to a random spot within `radius` too.
// Water Shuriken (K): it and every clone of it on the field throw `count` water shurikens, `angle` degrees apart, at the nearest foe.
// Giant Water Shuriken (L, the ultimate): it and every clone throw one giant spinning shuriken; one that is stopped bursts like an
// Electro Ball and throws the foes in the blast up into the air.
// A clone stands still and does nothing: it has `clone.hp`, lasts `clone.duration` seconds, and is hurt by every skill that hurts
// a projectile. A body keeps at most `clone.max` clones; a new one past that takes the oldest one's place.
type greninjaCfg struct {
	MaxHP      int      `json:"-"`           // derived: top-level `hp` × `hp_percent`
	HPPercent  float64  `json:"hp_percent"`  // this character's full HP as a fraction of the top-level `hp`
	SelectSlot int      `json:"select_slot"` // where this character sits on the character-choice screen: 1 = first (left to right, top to bottom); the 14 characters must use 1..14 once each
	WalkSpeed  float64  `json:"walk_speed"`
	Radius     float64  `json:"radius"`
	Ultimate   Ultimate `json:"ultimate"`
	Clone      struct {
		HP       int     `json:"hp"`
		Duration float64 `json:"duration"` // seconds a clone stays
		Max      int     `json:"max"`      // clones one body may have at a time
	} `json:"clone"`
	XSlash struct {
		Reach
		Cooldown    float64 `json:"cooldown"`
		Distance    float64 `json:"distance"`
		Speed       float64 `json:"speed"`
		Radius      float64 `json:"radius"` // how close to a foe's body the slash must pass to cut it (plus the body)
		Damage      int     `json:"damage"`
		CloneDamage int     `json:"clone_damage"`  // what the slash of a clone does (the body's is `damage`)
		Bind        float64 `json:"bind_duration"` // seconds a foe it cuts is held in place by water: cannot walk or use a movement skill (0 = not)
		Scale       float64 `json:"scale"`         // only the size of the X on the page
	} `json:"x_slash"`
	Split struct {
		Cooldown float64 `json:"cooldown"`
		Count    int     `json:"count"`  // clones that appear
		Radius   float64 `json:"radius"` // how far from where it stood they appear, and how far the body may jump
	} `json:"split"`
	Shuriken struct {
		Reach
		Cooldown    float64 `json:"cooldown"`
		Count       int     `json:"count"` // thrown by each of the body and the clones
		Angle       float64 `json:"angle"` // degrees between neighbours in the fan
		Speed       float64 `json:"speed"`
		Radius      float64 `json:"radius"`
		HP          int     `json:"hp"`
		Damage      int     `json:"damage"`
		CloneDamage int     `json:"clone_damage"` // what a shuriken a clone threw does (the body's is `damage`)
		Mass        float64 `json:"mass"`
		Scale       float64 `json:"scale"` // only the size on the page
	} `json:"shuriken"`
	GiantShuriken struct {
		Reach
		RingDuration         float64 `json:"ring_duration"`   // seconds it stands with a hand raised, gathering (rooted); a stun, a freeze or a catch breaks it and the charge goes (see ring_interrupt_loss)
		ChargeDuration       float64 `json:"charge_duration"` // then seconds more with the shuriken spinning faster and faster; nothing breaks this part. The shurikens are thrown when it ends
		AimRange             float64 `json:"aim_range"`       // how far from the body the spot dragged out by hand can be
		Speed                float64 `json:"speed"`
		Radius               float64 `json:"radius"`
		HP                   int     `json:"hp"`
		Mass                 float64 `json:"mass"`
		CloneContactDamage   int     `json:"clone_contact_damage"` // the same for a giant shuriken a clone threw
		ContactDamage        int     `json:"contact_damage"`       // what it takes off a projectile it runs into
		ExplosionRadius      float64 `json:"explosion_radius"`
		CloneExplosionDamage int     `json:"clone_explosion_damage"` // the same for a giant shuriken a clone threw
		ExplosionDamage      int     `json:"explosion_damage"`       // what each giant shuriken the body threw does to every foe in its blast: the body's and each clone's all hurt, so they add up
		LaunchHeight         float64 `json:"launch_height"`          // how high a foe it blasts is thrown (a foe already in the air from it is only put back to this height)
		LaunchDuration       float64 `json:"launch_duration"`        // seconds it hangs helpless up there
		Bind                 float64 `json:"bind_duration"`          // seconds a foe it blasts is held in water: cannot walk or use a movement skill (0 = not)
		Scale                float64 `json:"scale"`                  // only the size on the page
	} `json:"giant_shuriken"`
}

const maxGreninjaThrowers = 40 // a body and its clones the page can be asked to draw

func (c Config) validateGreninja() error {
	gr := c.Greninja
	cl, xs, sp, sh, gs := gr.Clone, gr.XSlash, gr.Split, gr.Shuriken, gr.GiantShuriken
	if !(cl.HP >= 1 && cl.Duration > 0 && cl.Max >= 1 && cl.Max <= maxGreninjaThrowers) {
		return fmt.Errorf("greninja.clone: hp at least 1, duration above 0, max 1..%d", maxGreninjaThrowers)
	}
	if !(xs.Distance > 0 && xs.Speed > 0 && xs.Radius > 0 && xs.Damage >= 0 && xs.CloneDamage >= 0 && xs.Bind >= 0 && xs.Cooldown >= 0 && xs.Scale >= 0 && xs.MinHeight <= xs.MaxHeight) {
		return fmt.Errorf("greninja.x_slash: distance, speed and radius above 0, damage and cooldown not negative, min_height not above max_height")
	}
	if !(sp.Count >= 0 && sp.Count <= maxGreninjaThrowers && sp.Radius > 0 && sp.Cooldown >= 0) {
		return fmt.Errorf("greninja.split: count 0..%d, radius above 0, cooldown not negative", maxGreninjaThrowers)
	}
	if !(sh.Count >= 1 && sh.Count <= 20 && sh.Angle >= 0 && sh.Angle <= 90 && sh.Speed > 0 && sh.Radius > 0 && sh.HP >= 1 && sh.Damage >= 0 && sh.CloneDamage >= 0 && sh.Mass >= 0 && sh.Cooldown >= 0 && sh.Scale >= 0 && sh.MinHeight <= sh.MaxHeight) {
		return fmt.Errorf("greninja.shuriken: count 1..20, angle 0..90, speed, radius and hp above 0, damage, mass and cooldown not negative, min_height not above max_height")
	}
	if !(gs.RingDuration >= 0 && gs.ChargeDuration >= 0 && gs.Speed > 0 && gs.Radius > 0 && gs.HP >= 1 && gs.Mass >= 0 && gs.ContactDamage >= 0 && gs.CloneContactDamage >= 0 && gs.ExplosionRadius > 0 && gs.ExplosionDamage >= 0 && gs.Bind >= 0 && gs.CloneExplosionDamage >= 0 && gs.LaunchHeight >= 0 && gs.LaunchDuration >= 0 && gs.Scale >= 0 && gs.MinHeight <= gs.MaxHeight) {
		return fmt.Errorf("greninja.giant_shuriken: speed, radius, explosion_radius and hp above 0, ring_duration and charge_duration not negative, damages, mass, launch_height and launch_duration not negative, min_height not above max_height")
	}
	return nil
}

func (g *Game) clonesOf(i int) int {
	n := 0
	for _, b := range g.Balls {
		if b.K == ballClone && b.Owner == i && b.HP > 0 {
			n++
		}
	}
	return n
}

// addClone leaves a clone of slot i at (x, y), facing the way i does. A body past its limit loses its oldest clone.
func (g *Game) addClone(i int, x, y float64) {
	p, cl := &g.P[i], g.cfg.Greninja.Clone
	for n := g.clonesOf(i); n >= cl.Max; n-- {
		for k, b := range g.Balls {
			if b.K == ballClone && b.Owner == i && b.HP > 0 {
				g.Balls = append(g.Balls[:k], g.Balls[k+1:]...)
				break
			}
		}
	}
	ux, uy := unit(float64(p.FX), float64(p.FY))
	g.Balls = append(g.Balls, Ball{K: ballClone, Owner: i, Side: i + 1, X: x, Y: y, DX: ux, DY: uy, HP: cl.HP, Life: cl.Duration})
}

// thrower is a place slot i throws from: its body, or one of its clones.
type thrower struct {
	X, Y  float64
	Clone bool
}

// throwers are the places slot i throws from: its body and each of its clones.
func (g *Game) throwers(i int) []thrower {
	p := &g.P[i]
	out := []thrower{{p.X, p.Y, false}}
	for _, b := range g.Balls {
		if b.K == ballClone && b.Owner == i && b.HP > 0 {
			out = append(out, thrower{b.X, b.Y, true})
		}
	}
	return out
}

func (g *Game) clampX(x float64) float64 { return math.Min(math.Max(x, 0), g.court.Length) }
func (g *Game) clampY(y float64) float64 { return math.Min(math.Max(y, 0), g.court.Width) }

// stepGreninja runs Greninja's skills. It says whether it is rooted (the X Slash moves it itself).
func (g *Game) stepGreninja(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p, cfg := &g.P[i], g.cfg.Greninja
	xs, sp, sh := cfg.XSlash, cfg.Split, cfg.Shuriken
	for _, cd := range []*float64{&p.GrXCD, &p.GrSplitCD, &p.GrStarCD} {
		if *cd > 0 {
			if *cd -= dt; *cd < 1e-9 {
				*cd = 0
			}
		}
	}
	if p.UltT > 0 { // gathering the giant shuriken: no other skill
		p.GrDash = 0
		return events, true
	}
	// ---- X Slash ----
	if in.Skill && p.GrDash == 0 && p.GrXCD == 0 {
		dx, dy := float64(in.DX), float64(in.DY)
		if dx == 0 && dy == 0 {
			dx, dy = float64(p.FX), float64(p.FY)
		}
		p.GrDX, p.GrDY = unit(dx, dy)
		p.GrDash, p.GrHits, p.GrXCD = xs.Distance, 0, xs.Cooldown
		ex, ey := g.clampX(p.X+p.GrDX*xs.Distance), g.clampY(p.Y+p.GrDY*xs.Distance) // where the body's slash is headed
		for k := range g.Balls {                                                     // every clone already out slashes at the nearest foe in sight, and with nobody in sight at where the body is headed, as if the foe stood there
			if b := &g.Balls[k]; b.K == ballClone && b.Owner == i && b.HP > 0 {
				b.DX, b.DY = p.GrDX, p.GrDY
				if x, y := unit(ex-b.X, ey-b.Y); x != 0 || y != 0 {
					b.DX, b.DY = x, y
				}
				if foe := g.seenFoeNearTo(i, b.X, b.Y); foe != nil && !g.manualAim(i) { // under 禁用自動攻擊 a clone slashes at where the body's slash ends, as it does with the foe hidden in grass
					if x, y := unit(foe.X-b.X, foe.Y-b.Y); x != 0 || y != 0 {
						b.DX, b.DY = x, y
					}
				}
				b.Left, b.Hits = xs.Distance, 0
			}
		}
		g.addClone(i, p.X, p.Y) // the first clone stays where the slash began
		events = append(events, Event{T: "xstart", X: p.X, Y: p.Y, DX: p.GrDX, DY: p.GrDY})
	}
	if p.GrDash > 0 {
		step := math.Min(xs.Speed*dt, p.GrDash)
		x0, y0 := p.X, p.Y
		p.X, p.Y = g.clampX(p.X+p.GrDX*step), g.clampY(p.Y+p.GrDY*step)
		p.GrDash -= step
		for _, j := range g.foes(i) { // it passes through: each foe on the way is cut once, and the run goes on
			if foe := &g.P[j]; p.GrHits&(1<<j) == 0 && xs.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, p.X, p.Y) <= xs.Radius+g.radius(j) {
				p.GrHits |= 1 << j
				g.hit(foe, xs.Damage)
				if xs.Bind > 0 { // held in place by water, not stunned: its other skills still work
					foe.BoundT, foe.BoundWater = math.Max(foe.BoundT, xs.Bind), true
				}
				g.addClone(i, p.X, p.Y) // a slash that cut someone leaves a clone where it cut
				events = append(events, Event{T: "xslash", X: foe.X, Y: foe.Y, DX: p.GrDX, DY: p.GrDY, R: xs.Scale})
			}
		}
		if p.GrDash < 1e-9 || (p.X == x0 && p.Y == y0) { // arrived, or against a wall
			p.GrDash = 0
			if p.GrHits != 0 {
				g.addClone(i, p.X, p.Y) // a slash that cut someone leaves one at its end too: the start, each cut and the end
			}
		}
	}
	if p.GrDash > 0 {
		return events, true
	}
	// ---- Substitute ----
	if in.Clone && p.GrSplitCD == 0 && sp.Count > 0 {
		p.GrSplitCD = sp.Cooldown
		for n := 0; n < sp.Count; n++ {
			a, d := g.rng.Float64()*2*math.Pi, math.Sqrt(g.rng.Float64())*sp.Radius
			g.addClone(i, g.clampX(p.X+math.Cos(a)*d), g.clampY(p.Y+math.Sin(a)*d))
		}
		a, d := g.rng.Float64()*2*math.Pi, math.Sqrt(g.rng.Float64())*sp.Radius
		events = append(events, Event{T: "gsplit", X: p.X, Y: p.Y, R: sp.Radius})
		if !p.Held {
			p.X, p.Y = g.clampX(p.X+math.Cos(a)*d), g.clampY(p.Y+math.Sin(a)*d)
		}
	}
	// ---- Water Shuriken ----
	if ax, ay, aimed := g.handAim(i, in); in.Star && aimed && p.GrStarCD == 0 {
		p.GrStarCD = sh.Cooldown
		for _, at := range g.throwers(i) {
			ux, uy := ax, ay
			if foe := g.seenFoeNearTo(i, at.X, at.Y); !dragged(in) && foe != nil {
				if x, y := unit(foe.X-at.X, foe.Y-at.Y); x != 0 || y != 0 {
					ux, uy = x, y
				}
			}
			for k := 0; k < sh.Count; k++ {
				a := (float64(k) - float64(sh.Count-1)/2) * sh.Angle * math.Pi / 180
				vx, vy := rotate(ux, uy, a)
				off := sh.Radius + 1
				g.Balls = append(g.Balls, Ball{K: ballWater, Owner: i, HP: sh.HP, DX: vx, DY: vy, X: g.clampX(at.X + vx*off), Y: g.clampY(at.Y + vy*off), Clone: at.Clone})
			}
		}
		events = append(events, Event{T: "gthrow", X: p.X, Y: p.Y})
	}
	return events, false
}

// stepGreninjaUltimate runs the giant shuriken: with a full charge the press empties it and starts the gathering (`ring_duration`, then
// `charge_duration`, rooted, Player.UltT); when that is over the body and every clone throw one. It says whether Greninja is rooted.
func (g *Game) stepGreninjaUltimate(i int, in Input, u Ultimate, dt float64) ([]Event, bool) {
	p, gs := &g.P[i], g.cfg.Greninja.GiantShuriken
	// With a spot dragged out every shuriken goes there and bursts there; without one a foe has to be in sight.
	if p.UltT == 0 && in.Ult && p.Charge >= u.Max && p.GrDash == 0 && (dragged(in) || (!g.manualAim(i) && g.nearestSeenFoe(i) != nil)) {
		p.GrSpotted, p.GrSpotX, p.GrSpotY = dragged(in), 0, 0
		if p.GrSpotted {
			p.GrSpotX, p.GrSpotY = g.draggedSpot(i, in, gs.AimRange)
		}
		p.Charge, p.UltT = 0, gs.RingDuration+gs.ChargeDuration
		if p.UltT == 0 {
			return g.throwGiants(i), false
		}
	}
	if p.UltT <= 0 {
		return nil, false
	}
	if p.UltT -= dt; p.UltT < 1e-9 {
		p.UltT = 0
		return g.throwGiants(i), true // rooted through the tick it goes off, free from the next
	}
	return nil, true
}

func (g *Game) throwGiants(i int) []Event {
	p, gs := &g.P[i], g.cfg.Greninja.GiantShuriken
	for _, at := range g.throwers(i) {
		b := Ball{K: ballGiantStar, Owner: i, HP: gs.HP, X: at.X, Y: at.Y, Clone: at.Clone}
		if p.GrSpotted {
			b.DX, b.DY = unit(p.GrSpotX-at.X, p.GrSpotY-at.Y)
			b.Aimed, b.Left = true, math.Hypot(p.GrSpotX-at.X, p.GrSpotY-at.Y)
		} else if foe := g.seenFoeNearTo(i, at.X, at.Y); foe != nil {
			b.DX, b.DY = unit(foe.X-at.X, foe.Y-at.Y)
		} else { // it hid while this was gathering: at where it was last seen
			fx, fy := seenSpot(g.foeNearTo(i, at.X, at.Y))
			b.DX, b.DY = unit(fx-at.X, fy-at.Y)
		}
		if b.DX == 0 && b.DY == 0 {
			b.DX, b.DY = unit(float64(p.FX), float64(p.FY))
		}
		g.Balls = append(g.Balls, b)
	}
	return []Event{{T: "gult", X: p.X, Y: p.Y}}
}

// giantBlast is where a giant shuriken bursts: every foe in the blast takes its damage (each shuriken of the cast hurts on its own) and is thrown up into the air.
func (g *Game) giantBlast(b *Ball) []Event {
	gs := g.cfg.Greninja.GiantShuriken
	defer g.ultimateDamage()()
	events := []Event{{T: "gstarboom", X: b.X, Y: b.Y, R: gs.ExplosionRadius}}
	boom := gs.ExplosionDamage
	if b.Clone {
		boom = gs.CloneExplosionDamage
	}
	g.hurtSolids(b.Owner, gs.Reach, boom, circle(b.X, b.Y, gs.ExplosionRadius))
	for _, j := range g.foes(b.Owner) {
		foe := &g.P[j]
		if !gs.Reach.hits(foe) || math.Hypot(foe.X-b.X, foe.Y-b.Y) > gs.ExplosionRadius+g.radius(j) {
			continue
		}
		if b.Clone {
			g.hit(foe, gs.CloneExplosionDamage)
		} else {
			g.hit(foe, gs.ExplosionDamage)
		}
		if gs.Bind > 0 {
			foe.BoundT, foe.BoundWater = math.Max(foe.BoundT, gs.Bind), true
		}
		g.relaunch(foe, gs.LaunchHeight, gs.LaunchDuration) // up it goes; a second blast only starts the hang over, the height does not add up
	}
	return events
}
