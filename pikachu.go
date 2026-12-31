package main

import (
	"fmt"
	"math"
)

// Pikachu (the new one; the old one is Pichu): its tail is a sword (see Config.Pikachu).
//
// The main button (Skill) is a chain of tail cuts, one per press, four on the ground and five in the air. Each takes `duration[n]` seconds (rooted),
// carries Pikachu `step_distance[n]` forward and lands at the end. The time to press the next cut (counted only between the cuts) starts at
// `use_window`; every later press adds `window_per_press` to what is left, never past `use_window`. The chain shares one
// `cooldown`, started when it is finished, runs out or is interrupted; a cut that hits nobody does not end it.
//
// In the air Pikachu stops falling for as long as the chain is on, and whoever its tail has caught is held level with it.
//
// The second skill (Jump) is a jump from the ground, which is how the air chain is reached.

// The pictures of the cuts, sent in the "ptail" event.
const (
	cutDownLeft  = iota // from the upper right to the lower left, in a front roll
	cutDownRight        // from the upper left to the lower right, in a front roll
	cutUp               // from below to above, in a backflip
	cutSlam             // from above to below, in a double front flip
	cutCatch            // the double backflip that opens the air chain
)

// PikaCutCfg is one of Pikachu's two chains; the lists hold one value per cut.
type PikaCutCfg struct {
	Reach
	Duration     []float64 `json:"duration"`
	Damage       []int     `json:"damage"`
	Knockback    []float64 `json:"knockback"`
	StepDistance []float64 `json:"step_distance"` // how far Pikachu moves forward during each cut (stops at a foe's body)
	StunDuration []float64 `json:"stun_duration"` // 0 = no stun
	Angle        float64   `json:"angle"`         // the fan in front, in degrees
	Length       float64   `json:"length"`        // and how far it reaches (plus the foe's body)
}

type pikaComboCfg struct {
	UseWindow      float64 `json:"use_window"`       // the most seconds there can be to press the next cut
	WindowPerPress float64 `json:"window_per_press"` // what each press adds to them
	Cooldown       float64 `json:"cooldown"`
	SlamSpeed      float64 `json:"slam_speed"` // how fast the last cut drives a foe in the air down to the floor
	Ground         struct {
		PikaCutCfg
		FloatHeight   float64 `json:"float_height"`   // the third cut lifts the foe this high
		FloatDuration float64 `json:"float_duration"` // and it hangs there this long
		FreeInAir     bool    `json:"free_in_air"`    // it is not helpless up there: it can still walk and use its skills, only its height is held
	} `json:"ground"`
	// In the air min_height and max_height are measured from Pikachu's own height: -300..300 at a height of 600 reaches 300..900.
	Air struct {
		PikaCutCfg
		PullSpeed    float64 `json:"pull_speed"`    // how fast a caught foe is drawn to Pikachu's height
		LaunchHeight float64 `json:"launch_height"` // the fourth cut knocks the caught foes this far above Pikachu
	} `json:"air"`
}

type pikaJumpCfg struct {
	Height             float64 `json:"height"`
	Duration           float64 `json:"duration"` // the whole parabola
	Cooldown           float64 `json:"cooldown"` // counted from the take-off
	AirSpeedFirstHalf  float64 `json:"air_speed_first_half"`
	AirSpeedSecondHalf float64 `json:"air_speed_second_half"`
}

// pikaGravity is what pulls Pikachu in its jump (and the foes its last cut drives down), by gravity_scale.
func (c Config) pikaGravity() float64 {
	j := c.Pikachu.Jump
	return 8 * j.Height / (j.Duration * j.Duration) * c.GravityScale
}

// pikaHoldT is how long a caught foe stays up after the chain stops refreshing it.
const pikaHoldT = 0.1

// stepPikachu runs the tail chain and the jump, and reports whether Pikachu is rooted this tick (in the middle of a cut).
func (g *Game) stepPikachu(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	pk := g.cfg.Pikachu
	for _, t := range []*float64{&p.TcCD, &p.PkJumpCD, &p.SpinCD, &p.GolRollCD} {
		if *t > 0 {
			if *t -= dt; *t < 1e-9 {
				*t = 0
			}
		}
	}
	if p.UltT > 0 { // gathering to Gigantamax: nothing else starts
		in = Input{}
	}
	if p.gigantamax() {
		return g.stepPikaGmax(i, in, dt)
	}
	spinPress := in.Spin && !p.SpinHeld
	p.SpinHeld = in.Spin
	if spinPress && p.SpinCD == 0 && !p.spinning() && p.TcT == 0 && !p.Held {
		events = append(events, g.startSpin(i)...)
	}
	if p.spinning() { // nothing else starts while it spins
		in.Skill, in.Jump = false, false
		p.TcQ = false
		if p.SpinAir {
			events = append(events, g.stepSpinFall(i, dt)...)
			return events, false // it can be steered
		}
		p.TcHeld, p.PkJumpHeld = false, false
		events = append(events, g.stepSpinGround(i, dt)...)
		return events, false // it can be steered
	}
	press := in.Skill && !p.TcHeld
	p.TcHeld = in.Skill
	if press {
		p.TcQ = true
	}
	jumpPress := in.Jump && !p.PkJumpHeld
	p.PkJumpHeld = in.Jump
	if jumpPress && p.PkJumpCD == 0 && p.TcT == 0 && p.Z == 0 && p.BoundT == 0 && !p.Held {
		if p.TcChain { // jumping out of the ground chain ends it with no cooldown, so the air chain starts fresh
			p.endTail(0)
		}
		p.TcQ, p.PkAir, p.PkJumpCD = false, true, pk.Jump.Cooldown
		p.VZ = 4 * pk.Jump.Height / pk.Jump.Duration * math.Sqrt(g.cfg.GravityScale)
		events = append(events, Event{T: "pjump", X: p.X, Y: p.Y, S: i})
	}

	g.stepForward(i, dt)
	if p.TcT > 0 {
		if p.TcT -= dt; p.TcT < 1e-9 {
			p.TcT = 0
			events = append(events, g.tailCut(i)...)
		}
	}
	if p.TcQ && p.TcT == 0 && !p.Held && (p.TcChain || p.TcCD == 0) {
		if !p.TcChain {
			p.TcChain, p.TcAir, p.TcN, p.TcWin = true, p.Z > 0, 0, pk.Combo.UseWindow
			p.TcHold, p.TcLift = [maxSlots]bool{}, 0
			p.PkAir = p.PkAir || p.TcAir
		} else {
			p.TcWin = math.Min(pk.Combo.UseWindow, p.TcWin+pk.Combo.WindowPerPress)
		}
		c := p.cut(pk.Combo)
		p.TcQ = false
		p.TcX, p.TcY = g.seenOrStick(i, in)
		p.TcT = c.Duration[p.TcN]
		p.StepLeft, p.StepDX, p.StepDY = c.StepDistance[p.TcN], p.TcX, p.TcY
		p.StepV = p.StepLeft / p.TcT
	}
	if p.TcT == 0 && !(p.TcChain && p.TcQ) {
		p.TcQ = false // a press that could not start anything is not kept
	}
	if p.TcChain && p.TcT == 0 {
		if p.TcWin -= dt; p.TcWin < 1e-9 {
			p.endTail(pk.Combo.Cooldown)
		}
	}

	g.stepPikaHeight(i, dt)
	g.holdCaught(i, dt)
	return events, p.TcT > 0
}

func (p *Player) cut(c pikaComboCfg) PikaCutCfg {
	if p.TcAir {
		return c.Air.PikaCutCfg
	}
	return c.Ground.PikaCutCfg
}

// stepPikaHeight flies the jump. While the air chain is on it may still rise to the top of the jump but never falls.
func (g *Game) stepPikaHeight(i int, dt float64) {
	p := &g.P[i]
	if !p.PkAir {
		return
	}
	if p.Held || p.airborne() { // something else has its height now
		p.PkAir = false
		return
	}
	if p.TcChain && p.TcAir && p.VZ <= 0 {
		p.VZ = 0
		return
	}
	gr := g.cfg.pikaGravity()
	p.Z += p.VZ*dt - 0.5*gr*dt*dt
	p.VZ -= gr * dt
	if p.Z <= 1e-9 {
		p.Z, p.VZ, p.PkAir = 0, 0, false
	}
}

// holdCaught keeps the foes the air chain has caught level with Pikachu (TcLift higher after the fourth cut). They are held up the way a thrown body is
// (stepJuggle), refreshed every tick, so they drop by themselves as soon as the chain is over.
func (g *Game) holdCaught(i int, dt float64) {
	p := &g.P[i]
	if !p.TcChain || !p.TcAir {
		return
	}
	h := p.Z + p.TcLift
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if !p.TcHold[j] {
			continue
		}
		if (f.Held && !f.Juggle && !f.ArcOn) || g.gatheringBall(f) { // something else has it (a tornado, a toss)
			p.TcHold[j] = false
			continue
		}
		step := g.cfg.Pikachu.Combo.Air.PullSpeed * dt
		f.Held, f.Juggle, f.JuggleFree, f.ArcOn, f.ArcFree = true, true, false, false, false
		f.JuggleH, f.JuggleT, f.JuggleFall, f.VZ = h, pikaHoldT, 0, 0
		f.Z += math.Max(-step, math.Min(step, h-f.Z))
	}
}

// tailCut is a cut landing: everyone in the fan is hurt and knocked back, and then each cut does its own thing to their height.
func (g *Game) tailCut(i int) []Event {
	p := &g.P[i]
	combo := g.cfg.Pikachu.Combo
	c := p.cut(combo)
	n, ux, uy := p.TcN, p.TcX, p.TcY
	reach := c.Reach
	if p.TcAir { // the band moves with Pikachu: too high a jump misses a foe on the ground
		reach = Reach{MinHeight: math.Max(0, p.Z+c.MinHeight), MaxHeight: p.Z + c.MaxHeight} // never below the ground: a Gengar under it is safe
	}
	var events []Event
	var hit bool
	for _, j := range g.foes(i) {
		f := &g.P[j]
		dx, dy := f.X-p.X, f.Y-p.Y
		d := math.Hypot(dx, dy)
		if !reach.hits(f) || d > c.Length+g.radius(j) || (d > 1e-9 && (dx*ux+dy*uy)/d < math.Cos(c.Angle/2*math.Pi/180)) {
			continue
		}
		if f.Held && !f.Juggle && !f.ArcOn {
			continue
		}
		hit = true
		g.hit(f, c.Damage[n])
		events = append(events, Event{T: "ptailhit", X: f.X, Y: f.Y, Z: f.Z, DX: ux, DY: uy, K: p.cutStyle(n)})
		g.knockBack(p.X, p.Y, f, c.Knockback[n], ux, uy)
		if c.StunDuration[n] > 0 {
			g.stun(f, c.StunDuration[n])
		}
		if g.gatheringBall(f) { // an ultimate past its ring is hurt but not moved up or down
			continue
		}
		switch {
		case n == len(c.Duration)-1: // the last cut: down to the floor
			p.TcHold[j] = false
			if f.Z > 0 {
				f.Juggle, f.JuggleFree, f.JuggleT = false, false, 0
				f.ArcOn, f.ArcFree, f.Held, f.VZ = true, false, true, -combo.SlamSpeed
				f.ArcVX, f.ArcVY, f.ArcBounce, f.ArcG = 0, 0, 0, g.cfg.pikaGravity()
			}
		case p.TcAir:
			p.TcHold[j] = true
		case n == 2: // the backflip on the ground: it floats a little
			if f.ArcOn {
				f.ArcOn, f.Held = false, false
			}
			if gr := combo.Ground; f.Juggle {
				g.relaunch(f, gr.FloatHeight, gr.FloatDuration) // up already: whether it can act stays as that throw had it
			} else {
				g.launchAir(f, gr.FloatHeight, gr.FloatDuration, gr.FreeInAir)
			}
		}
	}
	if p.TcAir && n == 3 && hit {
		p.TcLift = combo.Air.LaunchHeight
	}
	g.hurtClones(i, reach, c.Damage[n], fan(p.X, p.Y, ux, uy, c.Length, c.Angle))
	events = append(events, Event{T: "ptail", X: p.X, Y: p.Y, Z: p.Z, S: i, R: c.Length, DX: ux, DY: uy, K: p.cutStyle(n)})
	if p.TcN++; p.TcN >= len(c.Duration) { // a cut that hits nobody does not end the chain, on the ground or in the air
		p.endTail(combo.Cooldown)
	}
	return events
}

// cutStyle is the picture of cut n of the running chain.
func (p *Player) cutStyle(n int) int {
	if p.TcAir {
		return [...]int{cutCatch, cutDownLeft, cutDownRight, cutUp, cutSlam}[n]
	}
	return [...]int{cutDownLeft, cutDownRight, cutUp, cutSlam}[n]
}

// endTail stops the chain and starts its cooldown; the caught foes are no longer refreshed, so they fall.
func (p *Player) endTail(cooldown float64) {
	p.TcChain, p.TcAir, p.TcN, p.TcT, p.TcQ, p.TcWin, p.TcLift = false, false, 0, 0, false, 0, 0
	p.TcHold = [maxSlots]bool{}
	p.TcCD = cooldown
}

// dropPikachu cuts the chain short (stunned, frozen, held): a chain that was running starts its cooldown. A jump goes on falling.
func (g *Game) dropPikachu(i int) {
	p := &g.P[i]
	if p.Kind != pikachu {
		return
	}
	if p.TcChain {
		p.endTail(g.cfg.Pikachu.Combo.Cooldown)
	}
	p.TcQ, p.StepLeft = false, 0
	if p.FallN > 0 && !p.Held { // bounces cut short: it falls
		p.PkAir, p.VZ = true, 0
	}
	p.GolRollT, p.PkWindT, p.FallN, p.FallT = 0, 0, 0, 0
	p.SpinT, p.SpinAir = 0, false // a spin stops where it is; its cooldown was started when it was cast
}

// validatePikachu checks the lists and numbers of Pikachu's skills.
func (c Config) validatePikachu() error {
	if err := c.validatePikaGmax(); err != nil {
		return err
	}
	combo, jump, spin := c.Pikachu.Combo, c.Pikachu.Jump, c.Pikachu.Spin
	for name, r := range map[string]Reach{"ground": spin.Ground.Reach, "air": spin.Air.Reach} {
		if r.MinHeight < 0 || r.MaxHeight < r.MinHeight {
			return fmt.Errorf("pikachu.spin.%s: 0 <= min_height <= max_height", name)
		}
	}
	for _, chain := range []struct {
		name string
		cuts int
		c    PikaCutCfg
		low  float64 // the lowest min_height allowed: the air band is measured from Pikachu, so it goes below 0
	}{{"ground", 4, combo.Ground.PikaCutCfg, 0}, {"air", 5, combo.Air.PikaCutCfg, -minHeightFloor}} {
		name := "pikachu.combo." + chain.name
		s := chain.c
		for list, v := range map[string]int{"duration": len(s.Duration), "damage": len(s.Damage), "knockback": len(s.Knockback), "step_distance": len(s.StepDistance), "stun_duration": len(s.StunDuration)} {
			if v != chain.cuts {
				return fmt.Errorf("%s.%s must have %d values", name, list, chain.cuts)
			}
		}
		for n := range chain.cuts {
			if s.Duration[n] <= 0 || s.Damage[n] < 0 || s.Knockback[n] < 0 || s.StepDistance[n] < 0 || s.StunDuration[n] < 0 {
				return fmt.Errorf("%s: cut %d needs a duration above 0 and nothing negative", name, n+1)
			}
		}
		if s.Angle <= 0 || s.Angle > 360 || s.Length <= 0 || s.MinHeight < chain.low || s.MaxHeight < s.MinHeight {
			return fmt.Errorf("%s: angle (0..360], length > 0 and %v <= min_height <= max_height", name, chain.low)
		}
	}
	for name, v := range map[string]float64{"combo.use_window": combo.UseWindow, "combo.window_per_press": combo.WindowPerPress, "combo.slam_speed": combo.SlamSpeed, "combo.air.pull_speed": combo.Air.PullSpeed,
		"jump.height": jump.Height, "jump.duration": jump.Duration, "spin.ground.duration": spin.Ground.Duration, "spin.ground.radius": spin.Ground.Radius,
		"spin.ground.rehit_interval": spin.Ground.RehitInterval, "spin.air.roll_duration": spin.Air.RollDuration, "spin.air.radius": spin.Air.Radius} {
		if v <= 0 {
			return fmt.Errorf("pikachu.%s must be above 0", name)
		}
	}
	for name, v := range map[string]float64{"combo.cooldown": combo.Cooldown, "combo.ground.float_height": combo.Ground.FloatHeight,
		"combo.ground.float_duration": combo.Ground.FloatDuration,
		"combo.air.launch_height":     combo.Air.LaunchHeight, "jump.cooldown": jump.Cooldown,
		"spin.ground.cooldown": spin.Ground.Cooldown, "spin.air.cooldown": spin.Air.Cooldown, "spin.ground.speed": spin.Ground.Speed, "spin.ground.end_speed": spin.Ground.EndSpeed, "spin.air.speed": spin.Air.Speed, "spin.ground.knockback": spin.Ground.Knockback,
		"spin.ground.damage": float64(spin.Ground.Damage), "spin.air.damage": float64(spin.Air.Damage), "spin.air.hop_height": spin.Air.HopHeight, "spin.air.hop_duration": spin.Air.HopDuration, "spin.air.stun_duration": spin.Air.StunDuration,
		"jump.air_speed_first_half": jump.AirSpeedFirstHalf, "jump.air_speed_second_half": jump.AirSpeedSecondHalf} {
		if v < 0 {
			return fmt.Errorf("pikachu.%s must not be negative", name)
		}
	}
	return nil
}
