package main

import (
	"fmt"
	"math"
)

// golemCfg is Config.Golem: a rock that rolls.
//
// Roll (Skill): it curls into a ball and rolls along the stick's direction, faster and faster (`start_speed` to `end_speed` over `duration`
// seconds). The stick turns it by at most `turn_rate` radians a second; it is rooted otherwise. A foe its body runs into (at the heights of
// min_height..max_height) takes `damage` and is pushed `knockback` along the roll, once for each roll. A wall bounces it.
// Rock Slide (J, aimed like the Shadow Ball): a boulder is lobbed `speed` x `duration` out at most, flies `duration` seconds in an arc `height`
// high and where it comes down hurts what is within `slam_radius` of it for `damage`, once, and sends `shard_count` shards out that do not come
// back (`shard_spread_speed` fast, `shard_spread_distance` far, `shard_radius` wide, `shard_damage` between them for a foe, once). `ball_scale`
// only makes the drawn boulder bigger.
// Rock Tomb (K): a jump of `height` over `duration` seconds, steered in the air; the landing raises `count` stones in a ring `ring_radius` out.
type golemCfg struct {
	MaxHP     int     `json:"-"`          // derived: top-level `hp` × `hp_percent`
	HPPercent float64 `json:"hp_percent"` // this character's full HP as a fraction of the top-level `hp`
	WalkSpeed float64 `json:"walk_speed"`
	Radius    float64 `json:"radius"`
	Roll      struct {
		Reach
		StartSpeed float64 `json:"start_speed"`
		EndSpeed   float64 `json:"end_speed"`
		Duration   float64 `json:"duration"`
		TurnRate   float64 `json:"turn_rate"` // radians a second the roll can turn towards the stick
		Knockback  float64 `json:"knockback"`
		Damage     int     `json:"damage"`
		Cooldown   float64 `json:"cooldown"` // counted from the press
	} `json:"roll"`
	RockSlide struct {
		Reach
		BallScale           float64 `json:"ball_scale"`
		Damage              int     `json:"damage"`
		Height              float64 `json:"height"`
		Duration            float64 `json:"duration"`
		Cooldown            float64 `json:"cooldown"`
		SlamRadius          float64 `json:"slam_radius"`
		Speed               float64 `json:"speed"`
		ShardSpreadSpeed    float64 `json:"shard_spread_speed"`
		ShardRadius         float64 `json:"shard_radius"`
		ShardSpreadDistance float64 `json:"shard_spread_distance"`
		ShardCount          int     `json:"shard_count"`
		ShardDamage         int     `json:"shard_damage"`
	} `json:"rock_slide"`
	RockTomb RockTombCfg `json:"rock_tomb"`
}

// RockTombCfg is the Golem's Rock Tomb (K): it jumps `height` up for `duration` seconds, steered in the air at `air_speed_first_half`
// then `air_speed_second_half`, and the landing raises `count` stones in a ring `ring_radius` from where it lands
// (those that would be outside the court are left out). A stone is a solid disc of `stone_radius` for the
// opponent (not for the Golem) at heights inside min_height..max_height, has `stone_hp`, and is worn down like a
// projectile; it crumbles after `stone_duration` seconds.
type RockTombCfg struct {
	Reach
	Enabled            bool    `json:"enabled"` // false: nobody uses it (a person has no key for it)
	RingRadius         float64 `json:"ring_radius"`
	Height             float64 `json:"height"`
	Duration           float64 `json:"duration"`
	Cooldown           float64 `json:"cooldown"` // counted from the take-off
	AirSpeedFirstHalf  float64 `json:"air_speed_first_half"`
	AirSpeedSecondHalf float64 `json:"air_speed_second_half"`
	Count              int     `json:"count"`
	StoneRadius        float64 `json:"stone_radius"`
	StoneHP            int     `json:"stone_hp"`
	StoneDuration      float64 `json:"stone_duration"`
}

// defaultGolem fills in the Golem's numbers (the Rock Slide and the Rock Tomb are what the Night Shade and Ash's Rock Tomb were).
func (c *Config) defaultGolem() {
	gl := &c.Golem
	gl.MaxHP, gl.WalkSpeed, gl.Radius = 400, 120, 27
	r := &gl.Roll
	r.Reach = Reach{MinHeight: 0, MaxHeight: groundZ}
	r.StartSpeed, r.EndSpeed, r.Duration, r.TurnRate, r.Knockback, r.Damage, r.Cooldown = 250, 900, 2.5, 3, 250, 15, 8
	rs := &gl.RockSlide
	rs.Reach = Reach{MinHeight: 0, MaxHeight: 60}
	rs.BallScale, rs.Damage, rs.Height, rs.Duration, rs.Cooldown, rs.SlamRadius, rs.Speed = 1, 25, 150, 0.9, 6, 110, 500
	rs.ShardSpreadSpeed, rs.ShardRadius, rs.ShardSpreadDistance, rs.ShardCount, rs.ShardDamage = 260, 20, 220, 10, 5
	rt := &gl.RockTomb
	rt.Enabled = true
	rt.Reach = Reach{MinHeight: 0, MaxHeight: 60}
	rt.RingRadius, rt.Height, rt.Duration, rt.Cooldown = 500, 80, 0.8, 12
	rt.AirSpeedFirstHalf, rt.AirSpeedSecondHalf = 150, 100
	rt.Count, rt.StoneRadius, rt.StoneHP, rt.StoneDuration = 24, 60, 100, 8
}

const maxRockShards = 400 // bounds the shards on the court, whatever the config says

func (c Config) validateGolem() error {
	gl := c.Golem
	r, rs, rt := gl.Roll, gl.RockSlide, gl.RockTomb
	if !(r.StartSpeed > 0 && r.EndSpeed > 0 && r.Duration > 0 && r.TurnRate >= 0 && r.Knockback >= 0 && r.Damage >= 0 && r.Cooldown >= 0 && r.MinHeight <= r.MaxHeight) {
		return fmt.Errorf("golem.roll: start_speed, end_speed and duration above 0, turn_rate, knockback, damage and cooldown not negative, min_height not above max_height")
	}
	if !(rs.Duration > 0 && rs.Speed > 0 && rs.SlamRadius > 0 && rs.BallScale >= 0 && rs.Damage >= 0 && rs.Height >= 0 && rs.Cooldown >= 0 && rs.MinHeight <= rs.MaxHeight) {
		return fmt.Errorf("golem.rock_slide: duration, speed and slam_radius above 0, ball_scale, damage, height and cooldown not negative, min_height not above max_height")
	}
	if !(rs.ShardCount >= 0 && rs.ShardCount <= 100 && rs.ShardSpreadSpeed >= 0 && rs.ShardRadius >= 0 && rs.ShardSpreadDistance >= 0 && rs.ShardDamage >= 0) {
		return fmt.Errorf("golem.rock_slide: shard_count 0..100, the other shard numbers not negative")
	}
	if !(rt.Duration > 0 && rt.Count >= 0 && rt.Count <= 100 && rt.RingRadius >= 0 && rt.Height >= 0 && rt.Cooldown >= 0 && rt.AirSpeedFirstHalf >= 0 && rt.AirSpeedSecondHalf >= 0 &&
		rt.StoneRadius > 0 && rt.StoneHP >= 1 && rt.StoneDuration > 0 && rt.MinHeight <= rt.MaxHeight) {
		return fmt.Errorf("golem.rock_tomb: duration, stone_radius and stone_duration above 0, count 0..100, stone_hp at least 1, the other numbers not negative, min_height not above max_height")
	}
	return nil
}

// rockShard is one shard a Rock Slide boulder sends out where it lands: it flies out and is gone, and has no HP. All the shards of
// one boulder share Hurt, so however many of them touch a foe it is hurt once.
type rockShard struct {
	Owner int             `json:"o"`
	X     float64         `json:"x"`
	Y     float64         `json:"y"`
	DX    float64         `json:"-"`
	DY    float64         `json:"-"`
	Dist  float64         `json:"-"` // how far it has flown out
	Max   float64         `json:"-"` // how far out it goes
	Speed float64         `json:"-"`
	R     float64         `json:"-"`
	Dmg   int             `json:"-"`
	Reach Reach           `json:"-"`
	Hurt  *[maxSlots]bool `json:"-"` // which foes a shard of its boulder has hurt already: each is hurt once
}

// rockBall is a Rock Slide boulder in the air.
type rockBall struct {
	Owner int     `json:"o"`
	X     float64 `json:"x"` // where it is on the ground, below itself
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	TX    float64 `json:"tx"` // where it will land
	TY    float64 `json:"ty"`
	T     float64 `json:"t"` // seconds it has flown
	X0    float64 `json:"-"`
	Y0    float64 `json:"-"`
}

// golemAirSpeed is how fast the Golem is steered in the Rock Tomb jump: the first speed until the middle, the second after.
func (g *Game) golemAirSpeed(i int) float64 {
	rt := g.cfg.Golem.RockTomb
	if rt.Duration-g.P[i].RockT < rt.Duration/2 {
		return rt.AirSpeedFirstHalf
	}
	return rt.AirSpeedSecondHalf
}

// dropGolem ends whatever the Golem was doing (it was frozen, stunned or caught): the roll stops and a jump is cut short.
func (g *Game) dropGolem(i int) {
	p := &g.P[i]
	if p.RockT > 0 && !p.Held {
		p.Z = 0
	}
	p.GolRollT, p.RockT = 0, 0
}

// rollSpeed is how fast the roll goes `elapsed` seconds in: it rises evenly from start_speed to end_speed.
func (g *Game) rollSpeed(elapsed float64) float64 {
	r := g.cfg.Golem.Roll
	return r.StartSpeed + (r.EndSpeed-r.StartSpeed)*math.Min(math.Max(elapsed/r.Duration, 0), 1)
}

// stepGolem runs the Golem's three skills and says whether it is rooted this tick (the roll moves it itself; the Rock Tomb jump is steered like a walk).
func (g *Game) stepGolem(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p, other := &g.P[i], &g.P[g.nearestFoe(i)] // other: the foe it aims at
	gc := g.cfg.Golem
	rl, rs, rt := gc.Roll, gc.RockSlide, gc.RockTomb
	for _, cd := range []*float64{&p.GolRollCD, &p.SlideCD, &p.RockCD} {
		if *cd > 0 {
			if *cd -= dt; *cd < 1e-9 {
				*cd = 0
			}
		}
	}
	idle := p.GolRollT == 0 && p.RockT == 0 && p.Z == 0

	// ---- Roll: a ball that speeds up, steered by the stick ----
	if in.Skill && idle && p.GolRollCD == 0 {
		dx, dy := float64(in.DX), float64(in.DY)
		if dx == 0 && dy == 0 {
			dx, dy = float64(p.FX), float64(p.FY)
		}
		if p.GolRollX, p.GolRollY = unit(dx, dy); p.GolRollX == 0 && p.GolRollY == 0 {
			p.GolRollX = 1
		}
		p.GolRollT, p.GolRollCD, p.GolRollHit = rl.Duration, rl.Cooldown, 0
		idle = false
	}
	rolling := p.GolRollT > 0
	if rolling {
		step := math.Min(dt, p.GolRollT)
		if in.DX != 0 || in.DY != 0 { // turn towards the stick, no faster than turn_rate
			diff := math.Remainder(math.Atan2(float64(in.DY), float64(in.DX))-math.Atan2(p.GolRollY, p.GolRollX), 2*math.Pi)
			lim := rl.TurnRate * step
			a := math.Atan2(p.GolRollY, p.GolRollX) + math.Max(-lim, math.Min(lim, diff))
			p.GolRollX, p.GolRollY = math.Cos(a), math.Sin(a)
		}
		v := g.rollSpeed(rl.Duration - p.GolRollT + step/2) // the speed in the middle of the step
		x0, y0 := p.X, p.Y
		ux, uy := p.GolRollX, p.GolRollY
		p.X, p.Y = p.X+ux*v*step, p.Y+uy*v*step
		if p.X < 0 { // a wall bounces it: the way it was going across the wall flips
			p.X, p.GolRollX = 0, math.Abs(p.GolRollX)
		} else if p.X > g.court.Length {
			p.X, p.GolRollX = g.court.Length, -math.Abs(p.GolRollX)
		}
		if p.Y < 0 {
			p.Y, p.GolRollY = 0, math.Abs(p.GolRollY)
		} else if p.Y > g.court.Width {
			p.Y, p.GolRollY = g.court.Width, -math.Abs(p.GolRollY)
		}
		for _, j := range g.foes(i) {
			foe := &g.P[j]
			if p.GolRollHit&(1<<j) == 0 && rl.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, p.X, p.Y) <= g.radius(i)+g.radius(j) {
				p.GolRollHit |= 1 << j
				g.hit(foe, rl.Damage)
				if !foe.Held { // pushed along the roll, but not out of what else has hold of it
					foe.X = math.Min(math.Max(foe.X+ux*rl.Knockback, 0), g.court.Length)
					foe.Y = math.Min(math.Max(foe.Y+uy*rl.Knockback, 0), g.court.Width)
				}
				events = append(events, Event{T: "rollhit", X: foe.X, Y: foe.Y, DX: ux, DY: uy, S: i})
			}
		}
		g.hurtClones(i, rl.Reach, rl.Damage, func(x, y, r float64) bool { return segDist(x, y, x0, y0, p.X, p.Y) <= g.radius(i)+r })
		if p.GolRollT -= step; p.GolRollT < 1e-9 {
			p.GolRollT = 0
		}
		return events, true // rooted through the tick it ends, free from the next
	}

	// ---- Rock Tomb: a jump (steered like a walk), and the landing raises a ring of stones ----
	if in.Rock && rt.Enabled && idle && p.RockCD == 0 {
		p.RockT, p.RockCD = rt.Duration, rt.Cooldown
	}
	if p.RockT > 0 {
		if p.RockT -= dt; p.RockT < 1e-9 {
			p.RockT, p.Z = 0, 0
			events = append(events, Event{T: "slam", X: p.X, Y: p.Y, R: rt.RingRadius})
			for n := 0; n < rt.Count; n++ {
				a := 2 * math.Pi * float64(n) / float64(rt.Count)
				x, y := p.X+math.Cos(a)*rt.RingRadius, p.Y+math.Sin(a)*rt.RingRadius
				if x < 0 || x > g.court.Length || y < 0 || y > g.court.Width {
					continue // out of the court
				}
				g.Balls = append(g.Balls, Ball{K: ballStone, Owner: i, Side: i + 1, X: x, Y: y, HP: rt.StoneHP, Life: rt.StoneDuration})
			}
		} else {
			u := 1 - p.RockT/rt.Duration
			p.Z = 4 * rt.Height * u * (1 - u)
		}
		return events, false
	}
	if p.Z != 0 {
		return events, false // lifted by something else
	}

	// ---- Rock Slide ----
	if in.Slide && p.SlideCD == 0 {
		p.SlideCD = rs.Cooldown
		reach := rs.Speed * rs.Duration
		var tx, ty float64
		if n := math.Hypot(in.CastX, in.CastY); n > 1e-9 && !math.IsInf(n, 0) { // an aim was chosen: it lands that far out along it
			d := reach * math.Min(n, 1) // its length is how far, as a share of the range: a pull of half lands halfway
			tx, ty = p.X+in.CastX/n*d, p.Y+in.CastY/n*d
		} else { // a tap: on the foe, or as near as it can get
			ux, uy := g.castDir(i, in)
			d := math.Min(math.Hypot(other.X-p.X, other.Y-p.Y), reach)
			tx, ty = p.X+ux*d, p.Y+uy*d
		}
		tx, ty = math.Min(math.Max(tx, 0), g.court.Length), math.Min(math.Max(ty, 0), g.court.Width)
		g.Rocks = append(g.Rocks, rockBall{Owner: i, X: p.X, Y: p.Y, X0: p.X, Y0: p.Y, TX: tx, TY: ty})
	}
	return events, false
}

// rockSlideBlast is what a lobbed boulder does where it comes down: the blast hurts, then the shards fly out of it.
func (g *Game) rockSlideBlast(owner int, x, y float64) []Event {
	rs := g.cfg.Golem.RockSlide
	events := []Event{{T: "rslam", X: x, Y: y, R: rs.SlamRadius}}
	for _, j := range g.foes(owner) {
		if foe := &g.P[j]; rs.Reach.hits(foe) && math.Hypot(foe.X-x, foe.Y-y) <= rs.SlamRadius+g.radius(j) {
			g.hit(foe, rs.Damage)
		}
	}
	g.hurtClones(owner, rs.Reach, rs.Damage, circle(x, y, rs.SlamRadius))
	hurt := new([maxSlots]bool)
	for n := 0; n < rs.ShardCount; n++ {
		a := 2 * math.Pi * float64(n) / float64(rs.ShardCount)
		ux, uy := math.Cos(a), math.Sin(a)
		g.addShard(rockShard{Owner: owner, X: x, Y: y, DX: ux, DY: uy, Max: rs.ShardSpreadDistance, Speed: rs.ShardSpreadSpeed,
			R: rs.ShardRadius, Dmg: rs.ShardDamage, Reach: rs.Reach, Hurt: hurt})
	}
	return events
}

func (g *Game) addShard(f rockShard) {
	g.Shards = append(g.Shards, f)
	if over := len(g.Shards) - maxRockShards; over > 0 {
		g.Shards = g.Shards[over:]
	}
}

// stepShards flies the shards a boulder sent out; the burst hurts a foe once if any of them touches it.
func (g *Game) stepShards(dt float64) {
	kept := g.Shards[:0]
	for _, f := range g.Shards {
		x0, y0 := f.X, f.Y
		step := math.Min(f.Speed*dt, f.Max-f.Dist)
		f.X, f.Y, f.Dist = f.X+f.DX*step, f.Y+f.DY*step, f.Dist+step
		for _, j := range g.foes(f.Owner) { // each foe is hurt once by a burst's shards
			if foe := &g.P[j]; !f.Hurt[j] && f.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, f.X, f.Y) <= f.R+g.radius(j) {
				f.Hurt[j] = true
				g.hit(foe, f.Dmg)
			}
		}
		g.hurtClones(f.Owner, f.Reach, f.Dmg, func(x, y, r float64) bool { return segDist(x, y, x0, y0, f.X, f.Y) <= f.R+r })
		if f.Dist < f.Max-1e-9 { // the last step still gets to hit
			kept = append(kept, f)
		}
	}
	g.Shards = kept
}

// stepRockBalls flies the lobbed boulders and settles them where they land.
func (g *Game) stepRockBalls(dt float64) []Event {
	var events []Event
	rs := g.cfg.Golem.RockSlide
	kept := g.Rocks[:0]
	for _, b := range g.Rocks {
		if b.T += dt; b.T < rs.Duration-1e-9 {
			u := b.T / rs.Duration
			b.X, b.Y = b.X0+(b.TX-b.X0)*u, b.Y0+(b.TY-b.Y0)*u
			b.Z = 4 * rs.Height * u * (1 - u)
			kept = append(kept, b)
			continue
		}
		events = append(events, g.rockSlideBlast(b.Owner, b.TX, b.TY)...)
	}
	g.Rocks = kept
	return events
}
