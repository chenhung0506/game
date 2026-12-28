package main

import (
	"fmt"
	"math"
)

// Gigantamax Pikachu (Z, see Config.Pikachu.Gigantamax): a bigger body and three skills of its own in place of the tail chain, the jump and the Spin.
//
// Dash (Skill): it curls up and rolls the way the stick points when pressed, faster or slower from `start_speed` to `end_speed` over `duration` seconds.
// The stick turns it by at most `turn_rate` radians a second. It mirrors off the court's walls and off rocks, pillars and stones, as a Rock Slide shard does. A foe it runs into takes
// `damage` and is pushed `knockback` along the roll, again every `rehit_interval` seconds (0: once a roll).
//
// Jump: the Golem's Rockfall without the shards, on a cooldown instead of a charge: it gathers for `ring_duration` seconds (rooted), then bounces
// five times, steered by the stick; each landing hurts what is within `radius[n]` and throws it away. From the ring on, nothing stuns or freezes it.
//
// Spin: the ground Spin only; it cannot be cast in the air.

type pikaDashCfg struct {
	Reach
	StartSpeed float64 `json:"start_speed"`
	EndSpeed   float64 `json:"end_speed"`
	Duration   float64 `json:"duration"`
	TurnRate   float64 `json:"turn_rate"` // radians a second the roll can turn towards the stick (0: it cannot be steered)
	Knockback  float64 `json:"knockback"`
	Damage     int     `json:"damage"`
	Cooldown   float64 `json:"cooldown"`       // counted from the press
	Rehit      float64 `json:"rehit_interval"` // seconds before the same foe can be hit again in one roll (0: once a roll)
}

// pikaBounceCfg is RockFallCfg without the shards, with a cooldown; the lists hold one value per bounce.
type pikaBounceCfg struct {
	Reach
	Cooldown       float64   `json:"cooldown"` // counted from the press
	FreeInAir      bool      `json:"free_in_air"`
	RingDuration   float64   `json:"ring_duration"`
	Height         []float64 `json:"height"`
	Speed          []float64 `json:"speed"`
	Duration       []float64 `json:"duration"`
	Damage         []int     `json:"damage"`
	LaunchDistance []float64 `json:"launch_distance"`
	Radius         []float64 `json:"radius"`
	BoltStart      float64   `json:"bolt_start"` // the bolts are only the picture
	BoltCount      int       `json:"bolt_count"`
	BoltInterval   float64   `json:"bolt_interval"`
	BoltOffsets    []float64 `json:"bolt_offsets"`
}

type pikaGmaxCfg struct {
	RingDuration float64       `json:"ring_duration"` // seconds of gathering before the change
	MaxHP        int           `json:"-"`             // derived: pikachu's max_hp × `hp_percent`
	HPPercent    float64       `json:"hp_percent"`
	WalkSpeed    float64       `json:"walk_speed"`
	Radius       float64       `json:"radius"`
	Duration     float64       `json:"duration"`
	Dash         pikaDashCfg   `json:"dash"`
	Jump         pikaBounceCfg `json:"jump"`
	Spin         struct {
		Ground pikaSpinGroundCfg `json:"ground"`
	} `json:"spin"`
}

func (c *Config) defaultPikaGmax() {
	c.Pikachu.Ultimate = Ultimate{Max: 100, GainTaken: 1, GainDealt: 1, GainUltDealt: 1, GainPerSecond: 1}
	gm := &c.Pikachu.Gigantamax
	gm.RingDuration, gm.MaxHP, gm.WalkSpeed, gm.Radius, gm.Duration = 1, 180, 165, 50, 12
	d := &gm.Dash
	d.Reach = Reach{MinHeight: 0, MaxHeight: 60}
	d.StartSpeed, d.EndSpeed, d.Duration, d.TurnRate, d.Knockback, d.Damage, d.Cooldown, d.Rehit = 500, 900, 4, 6, 80, 15, 7, 0.5
	j := &gm.Jump
	j.Reach = Reach{MinHeight: 0, MaxHeight: 120}
	j.Cooldown, j.FreeInAir, j.RingDuration = 10, true, 0.6
	j.Height = []float64{150, 170, 200, 250, 320}
	j.Speed = []float64{250, 250, 250, 250, 250}
	j.Duration = []float64{0.7, 0.7, 0.8, 0.9, 1.1}
	j.Damage = []int{5, 5, 10, 10, 15}
	j.LaunchDistance = []float64{150, 175, 200, 250, 500}
	j.Radius = []float64{130, 150, 170, 200, 250}
	j.BoltStart, j.BoltCount, j.BoltInterval, j.BoltOffsets = 0.2, 6, 0.2, []float64{60, -60, -120, 120}
	gm.Spin.Ground = c.Pikachu.Spin.Ground
}

func (c Config) validatePikaGmax() error {
	gm := c.Pikachu.Gigantamax
	if gm.MaxHP <= 0 || !(gm.WalkSpeed > 0 && gm.Radius > 0 && gm.Duration > 0 && gm.RingDuration >= 0) {
		return fmt.Errorf("pikachu.gigantamax: hp_percent, walk_speed, radius and duration above 0, ring_duration not negative")
	}
	d := gm.Dash
	if !(d.StartSpeed > 0 && d.EndSpeed > 0 && d.Duration > 0 && d.TurnRate >= 0 && d.Knockback >= 0 && d.Damage >= 0 && d.Cooldown >= 0 && d.Rehit >= 0 && d.MinHeight <= d.MaxHeight) {
		return fmt.Errorf("pikachu.gigantamax.dash: start_speed, end_speed and duration above 0, the others not negative, min_height not above max_height")
	}
	j := gm.Jump
	n := rockFallBounces
	if !(len(j.Height) == n && len(j.Speed) == n && len(j.Duration) == n && len(j.Damage) == n && len(j.LaunchDistance) == n && len(j.Radius) == n) {
		return fmt.Errorf("pikachu.gigantamax.jump: height, speed, duration, damage, launch_distance and radius each need exactly %d entries", n)
	}
	if !(j.Cooldown >= 0 && j.RingDuration >= 0 && j.MinHeight <= j.MaxHeight && j.BoltStart >= 0 && j.BoltCount >= 0 && j.BoltCount <= 20 && j.BoltInterval >= 0) {
		return fmt.Errorf("pikachu.gigantamax.jump: cooldown, ring_duration, bolt_start and bolt_interval not negative, bolt_count 0..20, min_height not above max_height")
	}
	for k := 0; k < n; k++ {
		if !(j.Height[k] >= 0 && j.Speed[k] >= 0 && j.Duration[k] > 0 && j.Damage[k] >= 0 && j.LaunchDistance[k] >= 0 && j.Radius[k] > 0) {
			return fmt.Errorf("pikachu.gigantamax.jump: bounce %d needs duration and radius above 0 and nothing negative", k+1)
		}
	}
	sg := gm.Spin.Ground
	if !(sg.Duration > 0 && sg.Radius > 0 && sg.RehitInterval > 0 && sg.Cooldown >= 0 && sg.Speed >= 0 && sg.EndSpeed >= 0 && sg.Damage >= 0 && sg.Knockback >= 0 && sg.MinHeight >= 0 && sg.MaxHeight >= sg.MinHeight) {
		return fmt.Errorf("pikachu.gigantamax.spin.ground: duration, radius and rehit_interval above 0, the others not negative, 0 <= min_height <= max_height")
	}
	return nil
}

// pikaSpinGround is the ground Spin p plays by: its own, or the Gigantamax one's.
func (g *Game) pikaSpinGround(p *Player) pikaSpinGroundCfg {
	if p.gigantamax() {
		return g.cfg.Pikachu.Gigantamax.Spin.Ground
	}
	return g.cfg.Pikachu.Spin.Ground
}

// stepPikaGmax runs the Gigantamax Pikachu's three skills, and reports whether it is rooted (the dash moves it itself; the bounces are steered here).
func (g *Game) stepPikaGmax(i int, in Input, dt float64) ([]Event, bool) {
	defer g.ultimateDamage()() // whatever it does like this is the ultimate's damage
	p := &g.P[i]
	gm := g.cfg.Pikachu.Gigantamax
	spinPress := in.Spin && !p.SpinHeld
	p.SpinHeld = in.Spin
	jumpPress := in.Jump && !p.PkJumpHeld
	p.PkJumpHeld = in.Jump
	p.TcHeld = in.Skill     // a key still down when it changes back is not a new press
	g.stepPikaHeight(i, dt) // a fall it was left in (a bounce cut short) goes on

	switch {
	case p.spinning():
		return g.stepSpinGround(i, dt), false // it can be steered
	case p.GolRollT > 0:
		d := gm.Dash
		step := math.Min(dt, p.GolRollT)
		if in.DX != 0 || in.DY != 0 { // turn towards the stick's exact direction (the keys' 8 ways otherwise), no faster than turn_rate
			a := math.Atan2(p.GolRollY, p.GolRollX)
			diff := math.Remainder(math.Atan2(p.AimY, p.AimX)-a, 2*math.Pi)
			a += math.Max(-d.TurnRate*step, math.Min(d.TurnRate*step, diff))
			p.GolRollX, p.GolRollY = math.Cos(a), math.Sin(a)
		}
		v := d.StartSpeed + (d.EndSpeed-d.StartSpeed)*math.Min(math.Max((d.Duration-p.GolRollT+step/2)/d.Duration, 0), 1)
		events := g.rollStep(i, step, v, d.Reach, d.Damage, d.Knockback, d.Rehit, dt)
		if p.GolRollT -= step; p.GolRollT < 1e-9 {
			p.GolRollT = 0
		}
		return events, true
	case p.PkWindT > 0: // gathering for the bounces
		if p.PkWindT -= dt; p.PkWindT < 1e-9 {
			p.PkWindT, p.FallN, p.FallT = 0, 1, gm.Jump.Duration[0]
		}
		return nil, true
	case p.FallN > 0:
		return g.stepPikaBounce(i, in, dt), true
	}

	if p.Held || p.Z != 0 || p.PkAir {
		return nil, false
	}
	switch {
	case in.Skill && p.GolRollCD == 0:
		dx, dy := float64(in.DX), float64(in.DY)
		if dx == 0 && dy == 0 {
			dx, dy = float64(p.FX), float64(p.FY)
		}
		if p.GolRollX, p.GolRollY = unit(dx, dy); p.GolRollX == 0 && p.GolRollY == 0 {
			p.GolRollX = 1
		}
		p.GolRollT, p.GolRollCD, p.GolRollHit = gm.Dash.Duration, gm.Dash.Cooldown, [maxSlots]float64{}
		return nil, true
	case jumpPress && p.PkJumpCD == 0 && p.BoundT == 0:
		p.PkJumpCD = gm.Jump.Cooldown
		if p.PkWindT = gm.Jump.RingDuration; p.PkWindT == 0 {
			p.FallN, p.FallT = 1, gm.Jump.Duration[0]
		}
		return []Event{{T: "pjump", X: p.X, Y: p.Y, S: i}}, true
	case spinPress && p.SpinCD == 0:
		return g.startSpin(i), false
	}
	return nil, false
}

// stepPikaBounce flies one tick of the five bounces and blasts where each one lands.
func (g *Game) stepPikaBounce(i int, in Input, dt float64) []Event {
	p, j := &g.P[i], g.cfg.Pikachu.Gigantamax.Jump
	k := p.FallN - 1
	step := math.Min(dt, p.FallT)
	if in.DX != 0 || in.DY != 0 {
		p.X = math.Min(math.Max(p.X+p.AimX*j.Speed[k]*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.AimY*j.Speed[k]*step, 0), g.court.Width)
	}
	if p.FallT -= step; p.FallT >= 1e-9 {
		x := 1 - p.FallT/j.Duration[k]
		p.Z = 4 * j.Height[k] * x * (1 - x)
		return nil
	}
	p.Z = 0
	events := g.bounceBlast(i, j.Reach, j.Radius[k], j.Damage[k], j.LaunchDistance[k], j.FreeInAir)
	if p.FallN++; p.FallN > rockFallBounces {
		p.FallN, p.FallT = 0, 0
		return events
	}
	p.FallT = j.Duration[p.FallN-1]
	return events
}

// endPikaGmax stops whatever the Gigantamax Pikachu was doing as it changes back; from a bounce it falls.
func (g *Game) endPikaGmax(i int) {
	p := &g.P[i]
	if p.FallN > 0 && p.Z > 0 {
		p.PkAir, p.VZ = true, 0
	}
	p.GolRollT, p.PkWindT, p.FallN, p.FallT, p.SpinT = 0, 0, 0, 0, 0
}
