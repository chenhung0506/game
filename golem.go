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
// back (`shard_spread_speed` fast, `shard_spread_distance` far, `shard_radius` wide, `shard_damage` between them for a foe, once). A foe the
// boulder itself hits is stunned `stun_duration` seconds (0: no stun); the shards never stun. `ball_scale`
// only makes the drawn boulder bigger.
// Rock Tomb (K): a jump of `height` over `duration` seconds, steered in the air; the landing raises `count` stones in a ring `ring_radius` out.
type golemCfg struct {
	MaxHP      int     `json:"-"`           // derived: top-level `hp` × `hp_percent`
	HPPercent  float64 `json:"hp_percent"`  // this character's full HP as a fraction of the top-level `hp`
	SelectSlot int     `json:"select_slot"` // where this character sits on the character-choice screen: 1 = first (left to right, top to bottom); the 14 characters must use 1..14 once each
	WalkSpeed  float64 `json:"walk_speed"`
	Radius     float64 `json:"radius"`
	Roll       struct {
		Reach
		StartSpeed float64 `json:"start_speed"`
		EndSpeed   float64 `json:"end_speed"`
		Duration   float64 `json:"duration"`
		TurnRate   float64 `json:"turn_rate"` // radians a second the roll can turn towards the stick
		Knockback  float64 `json:"knockback"`
		Damage     int     `json:"damage"`
		Cooldown   float64 `json:"cooldown"`       // counted from the press
		Rehit      float64 `json:"rehit_interval"` // seconds before the same foe can be hit again in one roll (0: once a roll)
	} `json:"roll"`
	RockSlide struct {
		Reach
		BallScale           float64 `json:"ball_scale"`
		Damage              int     `json:"damage"`
		StunDuration        float64 `json:"stun_duration"` // seconds a foe the boulder itself hits is stunned (the shards never stun; 0: no stun)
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
		ShardHP             int     `json:"shard_hp"`             // a shard has this much HP and is shot down by the area, line and body skills of the foe (at least 1)
		ChargeTime          float64 `json:"charge_time"`          // seconds the boulder spins over its head before it is thrown (0: thrown at once)
		ShardArmDelay       float64 `json:"shard_arm_delay"`      // seconds after landing during which the shards hurt nobody
		ShardRehit          float64 `json:"shard_rehit_interval"` // seconds before one shard can hurt the same foe again (0: once a shard)
	} `json:"rock_slide"`
	RockTomb RockTombCfg `json:"rock_tomb"`
	Ultimate Ultimate    `json:"ultimate"` // the charge Rockfall (Z) needs
	RockFall RockFallCfg `json:"rock_fall"`
}

// rockFallBounces is how many times the Golem bounces in Rockfall: every list of RockFallCfg has this many entries.
const rockFallBounces = 5

// rockFallGravity is the gravity a foe thrown by a bounce flies under: with a 45 degree launch it goes `launch_distance` far and a quarter of that high.
const rockFallGravity = 1500.0

// RockFallCfg is the Golem's ultimate, Rockfall (岩崩, Z; it needs `golem.ultimate` full and empties it). It gathers for `ring_duration` seconds
// (rooted, three rings close in on it; a stun, a freeze or a catch breaks it and gives most of the charge back, see ring_interrupt_loss), then bounces
// like a ball five times. The n-th bounce rises `height[n]` over `duration[n]` seconds, and the stick moves the Golem at `speed[n]` in the air, so it
// picks where it comes down (a circle of `radius[n]` on the ground, for both players to see, shows the blast to come). Where it lands, the foes within
// `radius[n]` (at the heights of min_height..max_height) take `damage[n]` and are thrown away from the landing along a 45 degree arc that carries them
// `launch_distance[n]` far. From the ring on, nothing stuns or freezes the Golem.
type RockFallCfg struct {
	Reach
	FreeInAir      bool      `json:"free_in_air"` // the foes a landing throws up are not helpless in the air: they go on with what they are doing and can act, from the air
	RingDuration   float64   `json:"ring_duration"`
	Height         []float64 `json:"height"`
	Speed          []float64 `json:"speed"`
	Duration       []float64 `json:"duration"`
	Damage         []int     `json:"damage"`
	LaunchDistance []float64 `json:"launch_distance"`
	Radius         []float64 `json:"radius"`
	// Each landing also sends shards out, like the Rock Slide's: the n-th landing sends shard_count[n] of them, all with the numbers below (the
	// same for every landing). A shard hurts a foe within its reach (min_height..max_height) for shard_damage.
	ShardCount          []int   `json:"shard_count"`
	ShardSpreadSpeed    float64 `json:"shard_spread_speed"`
	ShardRadius         float64 `json:"shard_radius"`
	ShardSpreadDistance float64 `json:"shard_spread_distance"`
	ShardDamage         int     `json:"shard_damage"`
	ShardHP             int     `json:"shard_hp"`             // a shard has this much HP and is shot down by the area, line and body skills of the foe (at least 1)
	ShardArmDelay       float64 `json:"shard_arm_delay"`      // seconds after landing during which the shards hurt nobody
	ShardRehit          float64 `json:"shard_rehit_interval"` // seconds before one shard can hurt the same foe again (0: once a shard)
	// Only the picture: black bolts from the sky onto the Golem from the moment it begins to gather, as Thousand Volt's (seconds since then to the
	// first, how many, between two, and each one's sideways start in pixels, the n-th using the n-th, round again if short).
	BoltStart    float64   `json:"bolt_start"`
	BoltCount    int       `json:"bolt_count"`
	BoltInterval float64   `json:"bolt_interval"`
	BoltOffsets  []float64 `json:"bolt_offsets"`
}

// RockTombCfg is the Golem's Rock Tomb (K): pressing it makes the Golem spin on the spot (for at most `aim_duration` seconds) and the
// stick moves a brown ring of `ring_radius` (the foe sees it too) at `aim_speed`, never more than `aim_range` from the Golem; letting go
// of the stick (after having pushed it) sends the Golem, a spinning ball, jumping to the ring: at `jump_speed` along an arc `jump_height`
// high. Where it lands everything within `ring_radius` takes `damage` and is thrown up `launch_height` for `launch_duration` seconds
// (at the heights of min_height..max_height), and `count` stones rise in a ring `ring_radius` out (those that would be outside the court
// are left out). A stone is a solid disc of `stone_radius` for the opponent (not for the Golem) at heights inside min_height..max_height,
// has `stone_hp`, and is worn down like a projectile; it crumbles after `stone_duration` seconds.
type RockTombCfg struct {
	Reach
	FreeInAir      bool    `json:"free_in_air"` // the foes the landing throws up are not helpless in the air: they go on with what they are doing and can act, from the air
	Enabled        bool    `json:"enabled"`     // false: nobody uses it (a person has no key for it)
	RingRadius     float64 `json:"ring_radius"`
	Cooldown       float64 `json:"cooldown"` // counted from the press
	AimSpeed       float64 `json:"aim_speed"`
	AimRange       float64 `json:"aim_range"`
	AimDuration    float64 `json:"aim_duration"` // the longest it aims for
	JumpDelay      float64 `json:"jump_delay"`   // seconds between letting go of the stick (or running out of aim_duration) and the jump: the ring stays where it is and the ball spins on the spot
	JumpSpeed      float64 `json:"jump_speed"`
	JumpHeight     float64 `json:"jump_height"`
	Damage         int     `json:"damage"`
	LaunchHeight   float64 `json:"launch_height"`
	LaunchDuration float64 `json:"launch_duration"`
	Count          int     `json:"count"`
	StoneRadius    float64 `json:"stone_radius"`
	StoneHP        int     `json:"stone_hp"`
	StoneDuration  float64 `json:"stone_duration"`
}

// defaultGolem fills in the Golem's numbers (the Rock Slide and the Rock Tomb are what the Night Shade and Ash's Rock Tomb were).
func (c *Config) defaultGolem() {
	gl := &c.Golem
	gl.MaxHP, gl.WalkSpeed, gl.Radius = 400, 120, 27
	r := &gl.Roll
	r.Reach = Reach{MinHeight: 0, MaxHeight: groundZ}
	r.StartSpeed, r.EndSpeed, r.Duration, r.TurnRate, r.Knockback, r.Damage, r.Cooldown, r.Rehit = 250, 900, 2.5, 3, 250, 15, 8, 0.5
	rs := &gl.RockSlide
	rs.Reach = Reach{MinHeight: 0, MaxHeight: 60}
	rs.BallScale, rs.Damage, rs.StunDuration, rs.Height, rs.Duration, rs.Cooldown, rs.SlamRadius, rs.Speed = 1, 25, 1, 150, 0.9, 6, 110, 500
	rs.ShardSpreadSpeed, rs.ShardRadius, rs.ShardSpreadDistance, rs.ShardCount, rs.ShardDamage = 260, 20, 220, 10, 5
	rs.ShardArmDelay, rs.ShardRehit, rs.ChargeTime, rs.ShardHP = 0, 0, 0, 1
	rt := &gl.RockTomb
	rt.Enabled = true
	rt.Reach = Reach{MinHeight: 0, MaxHeight: 60}
	rt.RingRadius, rt.Cooldown = 300, 12
	rt.AimSpeed, rt.AimRange, rt.AimDuration, rt.JumpSpeed, rt.JumpHeight = 400, 600, 4, 900, 200
	rt.Damage, rt.LaunchHeight, rt.LaunchDuration = 30, 150, 1.5
	rt.Count, rt.StoneRadius, rt.StoneHP, rt.StoneDuration = 24, 60, 100, 8
	gl.Ultimate = Ultimate{Max: 100, GainTaken: 1, GainDealt: 1, GainUltDealt: 1, GainPerSecond: 1}
	rf := &gl.RockFall
	rf.Reach = Reach{MinHeight: 0, MaxHeight: 120}
	rf.RingDuration = 1
	rf.Height = []float64{120, 150, 180, 220, 300}
	rf.Speed = []float64{250, 250, 250, 250, 250}
	rf.Duration = []float64{0.7, 0.7, 0.8, 0.9, 1.1}
	rf.Damage = []int{10, 12, 15, 20, 35}
	rf.LaunchDistance = []float64{150, 200, 250, 300, 500}
	rf.Radius = []float64{100, 120, 140, 170, 230}
	rf.ShardCount = []int{0, 0, 0, 0, 0}
	rf.ShardSpreadSpeed, rf.ShardRadius, rf.ShardSpreadDistance, rf.ShardDamage, rf.ShardHP = 260, 20, 220, 1, 1
	rf.BoltStart, rf.BoltCount, rf.BoltInterval, rf.BoltOffsets = 0.6, 0, 0.2, []float64{0}
}

const maxRockShards = 400 // bounds the shards on the court, whatever the config says

func (c Config) validateGolem() error {
	gl := c.Golem
	r, rs, rt := gl.Roll, gl.RockSlide, gl.RockTomb
	if !(r.StartSpeed > 0 && r.EndSpeed > 0 && r.Duration > 0 && r.TurnRate >= 0 && r.Knockback >= 0 && r.Damage >= 0 && r.Cooldown >= 0 && r.Rehit >= 0 && r.MinHeight <= r.MaxHeight) {
		return fmt.Errorf("golem.roll: start_speed, end_speed and duration above 0, turn_rate, knockback, damage, cooldown and rehit_interval not negative, min_height not above max_height")
	}
	if !(rs.Duration > 0 && rs.Speed > 0 && rs.SlamRadius > 0 && rs.BallScale >= 0 && rs.Damage >= 0 && rs.StunDuration >= 0 && rs.Height >= 0 && rs.Cooldown >= 0 && rs.MinHeight <= rs.MaxHeight) {
		return fmt.Errorf("golem.rock_slide: duration, speed and slam_radius above 0, ball_scale, damage, stun_duration, height and cooldown not negative, min_height not above max_height")
	}
	if !(rs.ShardCount >= 0 && rs.ShardCount <= 100 && rs.ShardSpreadSpeed >= 0 && rs.ShardRadius >= 0 && rs.ShardSpreadDistance >= 0 && rs.ShardDamage >= 0 && rs.ShardArmDelay >= 0 && rs.ShardRehit >= 0 && rs.ChargeTime >= 0 && rs.ShardHP >= 1) {
		return fmt.Errorf("golem.rock_slide: shard_count 0..100, the other shard numbers not negative, shard_hp at least 1")
	}
	if !(rt.AimSpeed >= 0 && rt.AimRange >= 0 && rt.AimDuration > 0 && rt.JumpSpeed > 0 && rt.JumpDelay >= 0 && rt.JumpHeight >= 0 && rt.Damage >= 0 && rt.LaunchHeight >= 0 && rt.LaunchDuration >= 0 &&
		rt.Count >= 0 && rt.Count <= 100 && rt.RingRadius >= 0 && rt.Cooldown >= 0 && rt.StoneRadius > 0 && rt.StoneHP >= 1 && rt.StoneDuration > 0 && rt.MinHeight <= rt.MaxHeight) {
		return fmt.Errorf("golem.rock_tomb: aim_duration, jump_speed, stone_radius and stone_duration above 0, count 0..100, stone_hp at least 1, jump_delay and the other numbers not negative, min_height not above max_height")
	}
	rf := gl.RockFall
	n := rockFallBounces
	if !(len(rf.Height) == n && len(rf.Speed) == n && len(rf.Duration) == n && len(rf.Damage) == n && len(rf.LaunchDistance) == n && len(rf.Radius) == n && len(rf.ShardCount) == n) {
		return fmt.Errorf("golem.rock_fall: height, speed, duration, damage, launch_distance, radius and shard_count each need exactly %d entries", n)
	}
	if !(rf.RingDuration >= 0 && rf.MinHeight <= rf.MaxHeight && rf.BoltStart >= 0 && rf.BoltCount >= 0 && rf.BoltCount <= 20 && rf.BoltInterval >= 0 && rf.ShardSpreadSpeed >= 0 && rf.ShardRadius >= 0 && rf.ShardSpreadDistance >= 0 && rf.ShardDamage >= 0 && rf.ShardArmDelay >= 0 && rf.ShardRehit >= 0 && rf.ShardHP >= 1) {
		return fmt.Errorf("golem.rock_fall: ring_duration, bolt_start and bolt_interval not negative, bolt_count 0..20, shard_hp at least 1, min_height not above max_height")
	}
	for k := 0; k < n; k++ {
		if !(rf.Height[k] >= 0 && rf.Speed[k] >= 0 && rf.Duration[k] > 0 && rf.Damage[k] >= 0 && rf.LaunchDistance[k] >= 0 && rf.Radius[k] > 0 && rf.ShardCount[k] >= 0 && rf.ShardCount[k] <= 100) {
			return fmt.Errorf("golem.rock_fall: bounce %d needs duration and radius above 0, shard_count 0..100 and height, speed, damage and launch_distance not negative", k+1)
		}
	}
	return nil
}

// rockShard is one shard a Rock Slide boulder sends out where it lands: it flies out and is gone, and has no HP. Each shard hurts a foe once (Hurt is its own),
// so several shards of one boulder can all hit the same foe.
type rockShard struct {
	SpinCD float64           `json:"-"` // until Pikachu's spin may strike it again
	Owner  int               `json:"o"`
	X      float64           `json:"x"`
	Y      float64           `json:"y"`
	DX     float64           `json:"-"`
	DY     float64           `json:"-"`
	Dist   float64           `json:"-"` // how far it has flown out
	Max    float64           `json:"-"` // how far out it goes
	Speed  float64           `json:"-"`
	R      float64           `json:"r"` // for the page: how big to draw it
	HP     int               `json:"-"` // shot down when it is 0 or less
	Ult    bool              `json:"-"` // Rockfall's: its damage is an ultimate's
	Dmg    int               `json:"-"`
	Reach  Reach             `json:"-"`
	Hurt   [maxSlots]float64 `json:"-"` // seconds until this shard may hurt each foe again (+Inf: never again)
	Age    float64           `json:"-"` // seconds since it landed
	Arm    float64           `json:"-"` // it hurts nobody before this age
	Rehit  float64           `json:"-"` // 0: it hurts a foe once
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

// dropGolem ends whatever the Golem was doing (it was frozen, stunned or caught): the roll stops and a jump is cut short.
func (g *Game) dropGolem(i int) {
	p := &g.P[i]
	if (p.RockPh > 0 || p.FallN > 0) && !p.Held {
		p.Z = 0
	}
	p.GolRollT, p.RockT, p.RockPh, p.RockWait, p.SlideChargeT, p.FallN, p.FallT = 0, 0, 0, 0, 0, 0, 0
}

// bounceOffSolids bounces a rolling Golem off every pillar, icicle and stone it overlaps (its own stones too, so a ring of them is a cage
// while it rolls): it is put back outside and, if it was going into it, its direction is mirrored about the contact.
func (g *Game) bounceOffSolids(i int) {
	p := &g.P[i]
	for j := range g.Balls {
		b := &g.Balls[j]
		if !solid(b.K) || b.HP <= 0 || b.Z > 0 {
			continue
		}
		reach, r := g.solidBody(b)
		d := math.Hypot(p.X-b.X, p.Y-b.Y)
		if gap := g.radius(i) + r; reach.hits(p) && d < gap {
			nx, ny := 1.0, 0.0
			if d > 1e-9 {
				nx, ny = (p.X-b.X)/d, (p.Y-b.Y)/d
			}
			p.X, p.Y = b.X+nx*gap, b.Y+ny*gap
			if dot := p.GolRollX*nx + p.GolRollY*ny; dot < 0 {
				p.GolRollX, p.GolRollY = p.GolRollX-2*dot*nx, p.GolRollY-2*dot*ny
			}
		}
	}
	p.X, p.Y = math.Min(math.Max(p.X, 0), g.court.Length), math.Min(math.Max(p.Y, 0), g.court.Width)
}

// rollSpeed is how fast the roll goes `elapsed` seconds in: it rises evenly from start_speed to end_speed.
func (g *Game) rollSpeed(elapsed float64) float64 {
	r := g.cfg.Golem.Roll
	return r.StartSpeed + (r.EndSpeed-r.StartSpeed)*math.Min(math.Max(elapsed/r.Duration, 0), 1)
}

// rollStep moves a rolling ball (the Golem's Roll, Gigantamax Pikachu's Dash) by one step at speed v along GolRollX/Y: walls and solids mirror it,
// and what it runs into is hurt and pushed along.
func (g *Game) rollStep(i int, step, v float64, reach Reach, damage int, knockback, rehit, dt float64) []Event {
	p := &g.P[i]
	var events []Event
	pinned := p.pinned()
	if pinned { // bound by a vine or the water, or paralyzed: the ball is held on the spot until that is over; its time still runs
		v = 0
	}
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
	if !pinned {
		g.bounceOffSolids(i)
	}
	for j := range p.GolRollHit {
		if p.GolRollHit[j] > 0 {
			p.GolRollHit[j] -= dt
		}
	}
	for _, j := range g.foes(i) {
		foe := &g.P[j]
		if p.GolRollHit[j] <= 0 && reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, p.X, p.Y) <= g.radius(i)+g.radius(j) {
			p.GolRollHit[j] = rehit
			if rehit == 0 {
				p.GolRollHit[j] = math.Inf(1) // once a roll
			}
			g.hit(foe, damage)
			if !foe.Held { // pushed along the roll, but not out of what else has hold of it
				foe.X, foe.Y = g.bounceIn(foe.X+ux*knockback, foe.Y+uy*knockback)
			}
			events = append(events, Event{T: "rollhit", X: foe.X, Y: foe.Y, DX: ux, DY: uy, S: i})
		}
	}
	g.hurtClones(i, reach, damage, func(x, y, r float64) bool { return segDist(x, y, x0, y0, p.X, p.Y) <= g.radius(i)+r })
	return events
}

// stepGolem runs the Golem's three skills and says whether it is rooted this tick (the roll moves it itself; the Rock Tomb jump is steered like a walk).
func (g *Game) stepGolem(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	gc := g.cfg.Golem
	rl, rs, rt := gc.Roll, gc.RockSlide, gc.RockTomb
	for _, cd := range []*float64{&p.GolRollCD, &p.SlideCD, &p.RockCD} {
		if *cd > 0 {
			if *cd -= dt; *cd < 1e-9 {
				*cd = 0
			}
		}
	}
	if p.SlideChargeT > 0 { // the boulder is spinning over its head; the Golem is otherwise free
		if p.SlideChargeT -= dt; p.SlideChargeT < 1e-9 {
			p.SlideChargeT = 0
			g.throwRock(i)
		}
	}
	idle := p.GolRollT == 0 && p.RockPh == 0 && p.Z == 0 && p.FallN == 0

	// ---- Roll: a ball that speeds up, steered by the stick ----
	if in.Skill && idle && p.GolRollCD == 0 {
		dx, dy := float64(in.DX), float64(in.DY)
		if dx == 0 && dy == 0 {
			dx, dy = float64(p.FX), float64(p.FY)
		}
		if p.GolRollX, p.GolRollY = unit(dx, dy); p.GolRollX == 0 && p.GolRollY == 0 {
			p.GolRollX = 1
		}
		p.GolRollT, p.GolRollCD, p.GolRollHit = rl.Duration, rl.Cooldown, [maxSlots]float64{}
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
		events = append(events, g.rollStep(i, step, v, rl.Reach, rl.Damage, rl.Knockback, rl.Rehit, dt)...)
		if p.GolRollT -= step; p.GolRollT < 1e-9 {
			p.GolRollT = 0
		}
		return events, true // rooted through the tick it ends, free from the next
	}

	// ---- Rock Tomb: spin on the spot while the stick moves the ring, then jump to it as a ball; the landing hurts, throws up and raises stones ----
	if in.Rock && rt.Enabled && idle && p.RockCD == 0 {
		p.RockPh, p.RockT, p.RockCD, p.RockMoved, p.RockPad = 1, rt.AimDuration, rt.Cooldown, false, in.Pad
		p.RockZX, p.RockZY = p.X, p.Y
	}
	startJump := func() {
		p.RockWait = 0
		dur := math.Max(math.Hypot(p.RockZX-p.X, p.RockZY-p.Y)/rt.JumpSpeed, dt)
		p.RockPh, p.RockT, p.RockDur, p.RockX0, p.RockY0 = 2, dur, dur, p.X, p.Y
	}
	if p.RockPh == 1 {
		if p.RockWait > 0 { // let go: the ring is fixed, the ball spins on the spot until jump_delay is over
			if p.RockWait -= dt; p.RockWait < 1e-9 {
				startJump()
			}
			return events, true
		}
		ux, uy, stick := steerDir(p, in)
		if p.RockPad { // a phone: only the button's own drag steers, and letting the button go is the cast
			ux, uy, stick = 0, 0, false
			if n := math.Hypot(in.SteerX, in.SteerY); n > 1e-9 {
				ux, uy, stick = in.SteerX/n, in.SteerY/n, true
			}
		}
		if stick { // the skill's own button dragged, else the walk keys (8-way) or the stick's exact direction
			p.RockMoved = true
			zx, zy := p.RockZX+ux*rt.AimSpeed*dt, p.RockZY+uy*rt.AimSpeed*dt
			if d := math.Hypot(zx-p.X, zy-p.Y); d > rt.AimRange && d > 0 {
				zx, zy = p.X+(zx-p.X)/d*rt.AimRange, p.Y+(zy-p.Y)/d*rt.AimRange
			}
			p.RockZX, p.RockZY = math.Min(math.Max(zx, 0), g.court.Length), math.Min(math.Max(zy, 0), g.court.Width)
		}
		if p.RockT -= dt; (p.RockPad && !in.Pad) || (!p.RockPad && !stick && p.RockMoved) || p.RockT < 1e-9 { // let go (or out of time): off it jumps, after jump_delay
			if rt.JumpDelay > 0 {
				p.RockWait = rt.JumpDelay
			} else {
				startJump()
			}
		}
		return events, true
	}
	if p.RockPh == 2 {
		if p.RockT -= dt; p.RockT < 1e-9 {
			p.RockT, p.RockPh, p.Z = 0, 0, 0
			p.X, p.Y = p.RockZX, p.RockZY
			events = append(events, Event{T: "slam", X: p.X, Y: p.Y, R: rt.RingRadius})
			for _, j := range g.foes(i) {
				if foe := &g.P[j]; rt.Reach.hits(foe) && math.Hypot(foe.X-p.X, foe.Y-p.Y) <= rt.RingRadius+g.radius(j) {
					g.hit(foe, rt.Damage)
					g.launchAir(foe, rt.LaunchHeight, rt.LaunchDuration, rt.FreeInAir)
				}
			}
			g.hurtClones(i, rt.Reach, rt.Damage, circle(p.X, p.Y, rt.RingRadius))
			for n := 0; n < rt.Count; n++ {
				a := 2 * math.Pi * float64(n) / float64(rt.Count)
				x, y := p.X+math.Cos(a)*rt.RingRadius, p.Y+math.Sin(a)*rt.RingRadius
				if x < 0 || x > g.court.Length || y < 0 || y > g.court.Width {
					continue // out of the court
				}
				g.Balls = append(g.Balls, Ball{K: ballStone, Owner: i, Side: i + 1, X: x, Y: y, HP: rt.StoneHP, Life: rt.StoneDuration})
			}
		} else {
			u := 1 - p.RockT/p.RockDur
			p.X, p.Y = p.RockX0+(p.RockZX-p.RockX0)*u, p.RockY0+(p.RockZY-p.RockY0)*u
			p.Z = 4 * rt.JumpHeight * u * (1 - u)
		}
		return events, true
	}
	if p.Z != 0 {
		return events, false // lifted by something else
	}

	// ---- Rock Slide: the boulder spins over its head for charge_time, then goes at the foe (as far as the range lets it) ----
	if in.Slide && p.SlideCD == 0 && (dragged(in) || (!g.manualAim(i) && g.nearestSeenFoe(i) != nil)) { // a foe hidden in grass has to be aimed at by hand
		if p.RockSpotted = dragged(in); p.RockSpotted {
			p.RockSpotX, p.RockSpotY = g.draggedSpot(i, in, rs.Speed*rs.Duration)
		}
		p.SlideCD, p.SlideChargeT = rs.Cooldown, rs.ChargeTime
		if p.SlideChargeT == 0 {
			g.throwRock(i)
		}
	}
	return events, false
}

// throwRock lobs the Golem's boulder at the spot dragged out, else at the nearest foe in sight (hidden while it was spinning:
// where it was last seen): on it, or as near as the range (speed x duration) lets it get.
func (g *Game) throwRock(i int) {
	p, rs := &g.P[i], g.cfg.Golem.RockSlide
	ax, ay := p.RockSpotX, p.RockSpotY
	if !p.RockSpotted {
		other := g.nearestSeenFoe(i)
		if other == nil {
			other = &g.P[g.nearestFoe(i)]
		}
		ax, ay = seenSpot(other)
	}
	ux, uy := unit(ax-p.X, ay-p.Y)
	if ux == 0 && uy == 0 {
		ux, uy = unit(float64(p.FX), float64(p.FY))
	}
	d := math.Min(math.Hypot(ax-p.X, ay-p.Y), rs.Speed*rs.Duration)
	tx, ty := g.clampX(p.X+ux*d), g.clampY(p.Y+uy*d)
	g.Rocks = append(g.Rocks, rockBall{Owner: i, X: p.X, Y: p.Y, X0: p.X, Y0: p.Y, TX: tx, TY: ty})
}

// rockSlideBlast is what a lobbed boulder does where it comes down: the blast hurts, then the shards fly out of it.
func (g *Game) rockSlideBlast(owner int, x, y float64) []Event {
	rs := g.cfg.Golem.RockSlide
	events := []Event{{T: "rslam", X: x, Y: y, R: rs.SlamRadius}}
	for _, j := range g.foes(owner) {
		if foe := &g.P[j]; rs.Reach.hits(foe) && math.Hypot(foe.X-x, foe.Y-y) <= rs.SlamRadius+g.radius(j) {
			g.hit(foe, rs.Damage)
			g.stun(foe, rs.StunDuration) // the boulder stuns; the shards it sends out do not
		}
	}
	g.hurtClones(owner, rs.Reach, rs.Damage, circle(x, y, rs.SlamRadius))
	for n := 0; n < rs.ShardCount; n++ {
		a := 2 * math.Pi * float64(n) / float64(rs.ShardCount)
		ux, uy := math.Cos(a), math.Sin(a)
		g.addShard(rockShard{Owner: owner, X: x, Y: y, DX: ux, DY: uy, Max: rs.ShardSpreadDistance, Speed: rs.ShardSpreadSpeed,
			R: rs.ShardRadius, HP: rs.ShardHP, Dmg: rs.ShardDamage, Reach: rs.Reach, Arm: rs.ShardArmDelay, Rehit: rs.ShardRehit})
	}
	return events
}

func (g *Game) addShard(f rockShard) {
	g.Shards = append(g.Shards, f)
	if over := len(g.Shards) - maxRockShards; over > 0 {
		g.Shards = g.Shards[over:]
	}
}

// bounceShard mirrors a shard's direction when it has gone past the court's edge or into a rock, pillar or stone (it keeps its total distance).
func (g *Game) bounceShard(f *rockShard) {
	if f.X < 0 {
		f.X, f.DX = 0, math.Abs(f.DX)
	} else if f.X > g.court.Length {
		f.X, f.DX = g.court.Length, -math.Abs(f.DX)
	}
	if f.Y < 0 {
		f.Y, f.DY = 0, math.Abs(f.DY)
	} else if f.Y > g.court.Width {
		f.Y, f.DY = g.court.Width, -math.Abs(f.DY)
	}
	for j := range g.Balls {
		b := &g.Balls[j]
		if !solid(b.K) || b.HP <= 0 || b.Z > 0 {
			continue
		}
		_, r := g.solidBody(b)
		d := math.Hypot(f.X-b.X, f.Y-b.Y)
		if gap := f.R + r; d < gap {
			nx, ny := 1.0, 0.0
			if d > 1e-9 {
				nx, ny = (f.X-b.X)/d, (f.Y-b.Y)/d
			}
			f.X, f.Y = b.X+nx*gap, b.Y+ny*gap
			if dot := f.DX*nx + f.DY*ny; dot < 0 {
				f.DX, f.DY = f.DX-2*dot*nx, f.DY-2*dot*ny
			}
		}
	}
}

// stepShards flies the shards a boulder sent out; each shard hurts a foe once.
func (g *Game) stepShards(dt float64) {
	kept := g.Shards[:0]
	g.inShards = true // a shard does not wear down the foe's shards
	defer func() { g.inShards = false }()
	for _, f := range g.Shards {
		if f.HP <= 0 {
			continue // shot down
		}
		x0, y0 := f.X, f.Y
		step := math.Min(f.Speed*dt, f.Max-f.Dist)
		f.X, f.Y, f.Dist = f.X+f.DX*step, f.Y+f.DY*step, f.Dist+step
		g.bounceShard(&f)
		f.Age += dt
		for j := range f.Hurt {
			f.Hurt[j] -= dt
		}
		if f.Age >= f.Arm { // a shard that has only just landed hurts nobody
			g.ultNow = f.Ult
			for _, j := range g.foes(f.Owner) {
				if foe := &g.P[j]; f.Hurt[j] <= 0 && f.Reach.hits(foe) && segDist(foe.X, foe.Y, x0, y0, f.X, f.Y) <= f.R+g.radius(j) {
					f.Hurt[j] = f.Rehit
					if f.Rehit == 0 {
						f.Hurt[j] = math.Inf(1)
					}
					g.hit(foe, f.Dmg)
				}
			}
			g.hurtClones(f.Owner, f.Reach, f.Dmg, func(x, y, r float64) bool { return segDist(x, y, x0, y0, f.X, f.Y) <= f.R+r })
			g.ultNow = false
		}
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

// stepRockFall runs Rockfall: the gathering (rooted), then five bounces steered by the stick. It says whether the Golem is rooted (it moves itself).
func (g *Game) stepRockFall(i int, in Input, u Ultimate, dt float64) ([]Event, bool) {
	defer g.ultimateDamage()()
	p, rf := &g.P[i], g.cfg.Golem.RockFall
	var events []Event
	if p.FallN == 0 {
		switch {
		case p.UltT > 0: // gathering
			if p.UltT -= dt; p.UltT >= 1e-9 {
				return nil, true
			}
			p.UltT = 0
		case in.Ult && p.Charge >= u.Max && !p.Held && p.GolRollT == 0 && p.RockPh == 0 && p.Z == 0 && p.SlideChargeT == 0:
			p.Charge = 0
			if rf.RingDuration > 0 {
				p.UltT = rf.RingDuration
				return nil, true
			}
		default:
			return nil, false
		}
		p.FallN, p.FallT = 1, rf.Duration[0]
	}
	k := p.FallN - 1
	step := math.Min(dt, p.FallT)
	if in.DX != 0 || in.DY != 0 { // the stick's exact direction (the keys' 8 ways otherwise): the Golem is carried where it points
		p.X = math.Min(math.Max(p.X+p.AimX*rf.Speed[k]*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.AimY*rf.Speed[k]*step, 0), g.court.Width)
	}
	if p.FallT -= step; p.FallT >= 1e-9 {
		x := 1 - p.FallT/rf.Duration[k]
		p.Z = 4 * rf.Height[k] * x * (1 - x)
		return nil, true
	}
	p.Z = 0
	events = append(events, g.rockFallLanding(i, k)...)
	if p.FallN++; p.FallN > rockFallBounces {
		p.FallN, p.FallT = 0, 0
		return events, true
	}
	p.FallT = rf.Duration[p.FallN-1]
	return events, true
}

// rockFallLanding is what bounce k does where the Golem comes down: the blast hurts what is in `radius` and throws it away along a 45 degree arc.
func (g *Game) rockFallLanding(i, k int) []Event {
	p, rf := &g.P[i], g.cfg.Golem.RockFall
	events := g.bounceBlast(i, rf.Reach, rf.Radius[k], rf.Damage[k], rf.LaunchDistance[k], rf.FreeInAir)
	for n := 0; n < rf.ShardCount[k]; n++ {
		a := 2 * math.Pi * float64(n) / float64(rf.ShardCount[k])
		g.addShard(rockShard{Owner: i, X: p.X, Y: p.Y, DX: math.Cos(a), DY: math.Sin(a), Max: rf.ShardSpreadDistance, Speed: rf.ShardSpreadSpeed,
			R: rf.ShardRadius, HP: rf.ShardHP, Dmg: rf.ShardDamage, Reach: rf.Reach, Arm: rf.ShardArmDelay, Rehit: rf.ShardRehit, Ult: true})
	}
	return events
}

// bounceBlast is one landing of a bounce (Rockfall's, Gigantamax Pikachu's): what is within radius is hurt and thrown away along a 45 degree arc.
func (g *Game) bounceBlast(i int, reach Reach, radius float64, damage int, distance float64, free bool) []Event {
	p := &g.P[i]
	events := []Event{{T: "slam", X: p.X, Y: p.Y, R: radius}}
	for _, j := range g.foes(i) {
		foe := &g.P[j]
		d := math.Hypot(foe.X-p.X, foe.Y-p.Y)
		if !reach.hits(foe) || d > radius+g.radius(j) {
			continue
		}
		g.hit(foe, damage)
		if foe.Held || distance <= 0 { // what something else has hold of is hurt, not thrown
			continue
		}
		ux, uy := 1.0, 0.0
		if d > 1e-9 {
			ux, uy = (foe.X-p.X)/d, (foe.Y-p.Y)/d
		}
		gr := rockFallGravity * g.cfg.GravityScale
		v := math.Sqrt(distance * gr / 2) // 45 degrees: the sideways speed is the upward speed
		foe.ArcOn, foe.Held, foe.VZ, foe.ArcBounce, foe.ArcG, foe.ArcFx = true, !free, v, 0, gr, false
		foe.ArcFree, foe.Juggle, foe.JuggleFree = free, false, false // a throw it was in gives way to this flight
		foe.ArcVX, foe.ArcVY = ux*v, uy*v
	}
	g.hurtClones(i, reach, damage, circle(p.X, p.Y, radius))
	return events
}
