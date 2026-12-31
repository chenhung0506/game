package main

import (
	"fmt"
	"math"
)

// Jigglypuff: a ball of a body with two skills (see Config.Jigglypuff).
//
// The main button (Skill) is a chain of blows, one per press: on the ground five hand blows, in the air three stomps/kicks. Each press starts a swing
// that takes `duration[n]` seconds (rooted, the fan it will hit drawn on the ground for the opponent to see) and lands at the end of it. A press made
// while a swing is still on is remembered and starts the next one the moment it lands. The chain has `use_window` seconds from its first press; when
// it is finished, runs out, or (in the air) a stomp misses or Jigglypuff lands, the cooldown starts.
//
// The second skill (Roll) rolls along the stick and kicks whoever it reaches at 45 degrees; both fly up together.
//
// A foe that is stomped or kicked is a ball: Held, and flown by stepArcs (gravity, a bounce when it lands if it has one coming).

// rollTime is how long the roll takes: its distance at its speed.
// slapStepTime is how long the step forward after a ground blow takes.
const slapStepTime = 0.12

func (rk rollKickCfg) rollTime() float64 {
	if rk.RollSpeed <= 0 {
		return 0
	}
	return rk.RollDistance / rk.RollSpeed
}

// stepJigglypuff runs both skills and reports whether Jigglypuff is rooted this tick (swinging or rolling: the walking code stays out of it).
func (g *Game) stepJigglypuff(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	jp := g.cfg.Jigglypuff
	for _, t := range []*float64{&p.SlapCD, &p.RollCD, &p.SlapRecT, &p.JumpSkillCD} {
		if *t > 0 {
			if *t -= dt; *t < 1e-9 {
				*t = 0
			}
		}
	}
	press := in.Skill && !p.SlapHeld
	p.SlapHeld = in.Skill
	if press {
		p.SlapQ = true
	}
	rollPress := in.Roll && !p.RollHeld
	p.RollHeld = in.Roll

	// Sing, the ultimate: with the charge full the notes go out (between the blows of a chain too, but not in the middle of a swing or a roll)
	// A ring_duration first: Jigglypuff stands gathering (UltT; a stun, a freeze or a catch ends it, see Step, and the charge is lost).
	if p.UltT > 0 {
		if p.UltT -= dt; p.UltT < 1e-9 {
			p.UltT = 0
			events = append(events, g.sing(i)...)
		}
		return events, true // (Step lets no skill start while UltT is on; the tick the notes go out is still rooted)
	}
	if u := jp.Ultimate; in.Ult && p.Charge >= u.Max && p.SlapT == 0 && p.RollT == 0 && !p.Held {
		p.Charge = 0
		if ct := jp.Sing.RingDuration; ct > 0 {
			p.UltT, p.SlapQ, p.StepLeft = ct, false, 0
			if p.SlapChain { // gathering ends a chain it was cast between the blows of, with no cooldown (like the roll)
				p.endChain(0)
			}
			return events, true
		}
		events = append(events, g.sing(i)...)
	}
	// Jump (K): a jump, from the ground or from the air; coming down on a foe in the air stomps it to the floor
	jumpPress := in.Jump && !p.JumpHeld
	p.JumpHeld = in.Jump
	if hs := jp.Jump; jumpPress && p.JumpSkillCD == 0 && p.SlapT == 0 && p.RollT == 0 && !p.Held {
		if p.SlapChain { // jumping out of a chain ends it, with no cooldown, like the roll
			p.endChain(0)
		}
		p.SlapQ = false
		p.JumpSkillCD = hs.Cooldown // counted from the take-off
		p.VZ, p.JpG = 4*hs.Height/hs.Duration, 8*hs.Height/(hs.Duration*hs.Duration)
		p.JpArmed = p.Z > 0 || p.JpFly // only a Jump cast in the air stomps (and hurts); from the ground it is only a jump
		p.JpFly, p.JpJump, p.JpStomped, p.JpVX, p.JpVY = true, true, false, 0, 0
		if p.JpArmed {
			events = append(events, Event{T: "jumpair", X: p.X, Y: p.Y, Z: p.Z, S: i})
		}
	}

	// the roll: along the stick (or where it faces), then the kick
	if rollPress && p.RollT == 0 && p.RollCD == 0 && p.SlapT == 0 && !p.Held && p.Z == 0 && !p.JpFly { // (between the blows of a chain too: use_window does not lock the roll out)
		rk := jp.RollKick
		dx, dy := float64(in.DX), float64(in.DY)
		if n := math.Hypot(in.AimX, in.AimY); n > 1e-9 && !math.IsInf(n, 0) { // the stick's exact angle (any angle), the 8-way keys when there is none
			dx, dy = in.AimX/n, in.AimY/n
		}
		if dx == 0 && dy == 0 {
			dx, dy = float64(p.FX), float64(p.FY)
		}
		n := math.Hypot(dx, dy)
		p.RollX, p.RollY = dx/n, dy/n
		p.RollT, p.RollCD = rk.rollTime(), rk.Cooldown
		p.SlapQ = false
		if p.SlapChain { // rolling out of a chain ends it, with no cooldown, so the air chain after the kick starts fresh
			p.endChain(0)
		}
		if p.RollT == 0 {
			events = append(events, g.rollKick(i)...)
		}
	}
	if p.RollT > 0 {
		rk := jp.RollKick
		step := math.Min(dt, p.RollT)
		p.X = math.Min(math.Max(p.X+p.RollX*rk.RollSpeed*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.RollY*rk.RollSpeed*step, 0), g.court.Width)
		if p.RollT -= dt; p.RollT < 1e-9 {
			p.RollT = 0
			events = append(events, g.rollKick(i)...)
		}
	}

	// the step forward after a blow: a short slide along the aim that stops at a foe's body
	g.stepForward(i, dt)
	// the chain: a swing in progress lands, or the next press starts one
	if p.SlapT > 0 {
		if p.SlapT -= dt; p.SlapT < 1e-9 {
			p.SlapT = 0
			events = append(events, g.comboStrike(i)...)
		}
	}
	if p.SlapQ && p.SlapT == 0 && p.RollT == 0 && !p.Held {
		if p.SlapChain || p.SlapCD == 0 {
			if !p.SlapChain {
				p.SlapChain, p.SlapAir, p.SlapN, p.SlapWin = true, p.Z > 0 || p.JpFly, 0, jp.Combo.UseWindow
			}
			p.SlapQ = false
			p.SlapX, p.SlapY = g.seenOrStick(i, in)
			p.SlapT = p.comboDuration(jp, p.SlapN)
			if p.SlapN == 0 && !p.SlapAir && jp.Combo.Ground.LungeDistance > 0 { // the first blow: it closes in while the hand comes down
				p.StepLeft, p.StepDX, p.StepDY = jp.Combo.Ground.LungeDistance, p.SlapX, p.SlapY
				p.StepV = p.StepLeft / math.Max(p.SlapT, slapStepTime)
			}
			if p.SlapT == 0 {
				events = append(events, g.comboStrike(i)...)
			}
		}
	}
	if p.SlapT == 0 && !(p.SlapChain && p.SlapQ) {
		p.SlapQ = false // a press that could not start anything is not kept
	}
	if p.SlapChain && p.SlapT == 0 {
		if p.SlapWin -= dt; p.SlapWin < 1e-9 {
			p.endChain(jp.Combo.Cooldown)
		}
	}
	return events, p.SlapT > 0 || p.RollT > 0 // rooted through the tick it ends in, free from the next
}

// stepForward is the step a blow takes forward (Jigglypuff's slap, Ash's punch, Pikachu's tail): a short slide along the aim that stops at a foe's body.
func (g *Game) stepForward(i int, dt float64) {
	p := &g.P[i]
	if p.StepLeft > 0 {
		step := math.Min(p.StepLeft, p.StepV*dt)
		nx, ny := math.Min(math.Max(p.X+p.StepDX*step, 0), g.court.Length), math.Min(math.Max(p.Y+p.StepDY*step, 0), g.court.Width)
		blocked, over := false, 10.0 // a body this far above does not stop the step
		if p.Kind == pikachu {
			over = g.cfg.Pikachu.Combo.Ground.MaxHeight // nor does it slip under a foe its own tail has floated
		}
		for _, j := range g.foes(i) {
			if f := &g.P[j]; math.Hypot(f.X-nx, f.Y-ny) < g.radius(i)+g.radius(j) && f.Z <= p.Z+over {
				blocked = true
			}
		}
		if blocked {
			p.StepLeft = 0
		} else {
			p.X, p.Y, p.StepLeft = nx, ny, p.StepLeft-step
		}
	}
}

// comboDuration is how long the swing n of the running chain takes.
func (p *Player) comboDuration(jp jigglypuffCfg, n int) float64 {
	if p.SlapAir {
		return jp.Combo.Air.Duration[n]
	}
	return jp.Combo.Ground.Duration[n]
}

// endChain stops the chain and starts its cooldown.
func (p *Player) endChain(cooldown float64) {
	p.SlapChain, p.SlapAir, p.SlapN, p.SlapT, p.SlapQ, p.SlapWin = false, false, 0, 0, false, 0
	p.SlapCD = cooldown
}

// dropJigglypuff cuts both skills short (stunned, frozen, held): a chain that was running starts its cooldown.
func (g *Game) dropJigglypuff(i int) {
	p := &g.P[i]
	if p.SlapChain {
		p.endChain(g.cfg.Jigglypuff.Combo.Cooldown)
	}
	p.SlapT, p.SlapQ, p.RollT, p.StepLeft = 0, false, 0, 0
}

// comboStrike is the swing landing: the ground fan, or the air stomp.
func (g *Game) comboStrike(i int) []Event {
	p := &g.P[i]
	c := g.cfg.Jigglypuff.Combo
	n := p.SlapN
	var events []Event
	if p.SlapAir {
		hit, ev := g.stomp(i, n)
		events = ev
		if n++; !hit || n >= len(c.Air.Duration) {
			p.endChain(c.Cooldown)
		} else {
			p.SlapN = n
		}
		return events
	}
	events = g.slap(i, n)
	if n++; n >= len(c.Ground.Duration) {
		p.endChain(c.Cooldown)
	} else {
		p.SlapN = n
	}
	return events
}

// slapStartSwing is how many palm swings the chain has shown before blow n; its parity says which hand opens blow n (even: right).
func slapStartSwing(hits []int, n int) int {
	s := 0
	for _, h := range hits[:n] {
		s += h
	}
	return s
}

// slap is a hand coming down: everyone in the fan fixed when the swing started is hurt, knocked back and stunned.
func (g *Game) slap(i, n int) []Event {
	p := &g.P[i]
	gr := g.cfg.Jigglypuff.Combo.Ground
	p.SlapRecT, p.JpPose = 0.2, 0 // for the page: the hand is down (0: the right hand did it)
	if last := slapStartSwing(gr.Hits, n) + gr.Hits[n] - 1; last%2 == 1 {
		p.JpPose = 3 // the left hand did the last swing of this blow (the hands alternate through the whole chain)
	}
	ux, uy := p.SlapX, p.SlapY
	var events []Event
	for _, j := range g.foes(i) {
		other := &g.P[j]
		dx, dy := other.X-p.X, other.Y-p.Y
		d := math.Hypot(dx, dy)
		if gr.Reach.hits(other) && d <= gr.Length+g.radius(j) && (d < 1e-9 || (dx*ux+dy*uy)/d >= math.Cos(gr.Angle/2*math.Pi/180)) {
			g.hit(other, gr.Damage[n])
			events = append(events, Event{T: "slaphit", X: other.X, Y: other.Y, Z: other.Z, DX: ux, DY: uy, K: n})
			g.knockBack(p.X, p.Y, other, gr.Knockback[n], ux, uy)
			if gr.StunDuration[n] > 0 {
				g.stun(other, gr.StunDuration[n])
			}
		}
	}
	g.hurtClones(i, gr.Reach, gr.Damage[n], fan(p.X, p.Y, ux, uy, gr.Length, gr.Angle))
	if d := gr.StepDistance[n]; d > 0 {
		p.StepLeft, p.StepV, p.StepDX, p.StepDY = d, d/slapStepTime, ux, uy
	}
	return append(events, Event{T: "slap", X: p.X, Y: p.Y, R: gr.Length, DX: ux, DY: uy, K: n})
}

// stomp is an air swing landing (n: 0 and 1 stomp, 2 kicks): it says whether it hit anyone.
func (g *Game) stomp(i, n int) (bool, []Event) {
	p := &g.P[i]
	jp := g.cfg.Jigglypuff
	air := jp.Combo.Air
	p.SlapRecT, p.JpPose = 0.2, 1+n/2
	var hit bool
	var events []Event
	for _, j := range g.foes(i) {
		f := &g.P[j]
		dx, dy := f.X-p.X, f.Y-p.Y
		d := math.Hypot(dx, dy)
		below := f.Z <= p.Z+10 // a stomp needs the foe under it; the kick (the third blow) takes a ball flying anywhere within `radius` above or below
		if n == 2 {
			below = math.Abs(f.Z-p.Z) <= air.Radius
		}
		if d > air.Radius+g.radius(j) || !air.Reach.hits(f) || !below || (f.Held && !f.ArcOn) {
			continue
		}
		ux, uy := p.SlapX, p.SlapY
		if d > 1e-9 {
			ux, uy = dx/d, dy/d
		}
		hit = true
		g.hit(f, air.Damage[n])
		if n < 2 || air.KickDownSpeed == 0 {
			g.knockBack(p.X, p.Y, f, air.Knockback[n], ux, uy)
		}
		if n < 2 { // driven down: it lands, then bounces up like a ball
			f.ArcOn, f.Held, f.VZ, f.ArcVX, f.ArcVY = true, true, -air.SlamSpeed, 0, 0
			f.ArcBounce, f.ArcDist, f.ArcDX, f.ArcDY = air.FoeBounceHeight[n], air.FoeBounceDistance[n], ux, uy
			f.ArcG = 0 // a stomped foe is a ball under `gravity`
			events = append(events, Event{T: "stomp", X: f.X, Y: f.Y, Z: f.Z, R: air.Radius, K: n})
		} else { // kicked away: it falls, and bounces up when it lands, `foe_bounce_height[2]` high, drifting `foe_bounce_distance[2]` along the kick
			f.ArcBounce, f.ArcDist, f.ArcDX, f.ArcDY, f.ArcVX, f.ArcVY, f.VZ = air.FoeBounceHeight[2], air.FoeBounceDistance[2], ux, uy, 0, 0, math.Min(f.VZ, 0)
			f.ArcOn, f.Held = true, true
			f.ArcG = jp.Gravity // kicked away: it falls under `gravity`, like a stomped foe
			if v := air.KickDownSpeed; v > 0 {
				f.ArcVX, f.ArcVY, f.VZ, f.ArcG = ux*v, uy*v, -v, -jp.Gravity
			}
			events = append(events, Event{T: "stomp", X: f.X, Y: f.Y, Z: f.Z, R: air.Radius, K: n, DX: ux, DY: uy})
		}
	}
	if hit && n < 2 { // and it bounces higher off the foe
		p.VZ, p.JpFly = math.Sqrt(2*jp.SelfGravity*math.Max(0, air.SelfBounceHeight[n]-p.Z)), true
		if d := air.SelfBounceDistance[n]; d > 0 && p.VZ > 0 { // it drifts the way the blow was aimed, over the whole flight (up to the top and down again to the ground)
			t := (p.VZ + math.Sqrt(p.VZ*p.VZ+2*jp.SelfGravity*p.Z)) / jp.SelfGravity
			p.JpVX, p.JpVY = p.SlapX*d/t, p.SlapY*d/t
		}
	}
	return hit, events
}

// rollKick is the end of the roll: whoever is within reach is kicked up and away at 45 degrees, and Jigglypuff flies up with them.
func (g *Game) rollKick(i int) []Event {
	p := &g.P[i]
	jp := g.cfg.Jigglypuff
	rk := jp.RollKick
	var hit bool
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if !rk.Reach.hits(f) || math.Hypot(f.X-p.X, f.Y-p.Y) > g.radius(i)+g.radius(j)+rk.KickRadius || (f.Held && !f.ArcOn) {
			continue
		}
		hit = true
		g.hit(f, rk.Damage)
		g.stun(f, rk.StunDuration)
		v := math.Sqrt(2 * jp.SelfGravity * rk.KickHeight)
		t := 2 * v / jp.SelfGravity
		f.ArcOn, f.Held, f.VZ, f.ArcBounce, f.ArcG = true, true, v, 0, jp.SelfGravity
		f.ArcVX, f.ArcVY = p.RollX*rk.KickDistance/t, p.RollY*rk.KickDistance/t
	}
	g.hurtClones(i, rk.Reach, rk.Damage, circle(p.X, p.Y, g.radius(i)+rk.KickRadius))
	events := []Event{{T: "rollkick", X: p.X, Y: p.Y, R: rk.KickRadius, DX: p.RollX, DY: p.RollY}}
	if hit {
		p.SlapRecT, p.JpPose, p.SlapX, p.SlapY = 0.4, 2, p.RollX, p.RollY // for the page: the kick
		p.VZ, p.JpFly = math.Sqrt(2*jp.SelfGravity*rk.SelfHeight), true
		t := 2 * p.VZ / jp.SelfGravity
		p.JpVX, p.JpVY = p.RollX*rk.SelfDistance/t, p.RollY*rk.SelfDistance/t
	}
	return events
}

// stepArcs flies the bodies Jigglypuff threw (a stomped foe is a ball under `gravity`, one the roll kicked under `self_gravity`, with a bounce when it lands if one is due) and Jigglypuff's own
// flights (a ball too: it ends when it lands, and an air chain with it).
func (g *Game) stepArcs(dt float64) []Event {
	var events []Event
	gr, sg := g.cfg.Jigglypuff.Gravity, g.cfg.Jigglypuff.SelfGravity
	for i := range g.P {
		p := &g.P[i]
		if p.ArcOn {
			if p.ArcHang > 0 && p.VZ <= 0 { // at the top of a kick from Eevee's Pounce: it floats there a moment
				p.ArcHang = math.Max(p.ArcHang-dt, 0)
				p.Held = true
				continue
			}
			gr := gr
			if p.ArcG != 0 {
				gr = math.Abs(p.ArcG)
			}
			fall := gr
			if p.ArcG < 0 && p.VZ < 0 { // driven down in a straight line; gravity is back once it has bounced
				fall = 0
			}
			if !p.ArcFree {
				p.Held = true
			}
			p.Z += p.VZ*dt - 0.5*fall*dt*dt
			p.VZ -= fall * dt
			p.X = math.Min(math.Max(p.X+p.ArcVX*dt, 0), g.court.Length)
			p.Y = math.Min(math.Max(p.Y+p.ArcVY*dt, 0), g.court.Width)
			if p.Z <= 0 {
				p.Z = 0
				if p.ArcWater { // slapped down by Eevee's Pounce: it lands in a burst of water
					p.ArcWater = false
					events = append(events, g.waterSlam(p)...)
				}
				if p.ArcFx { // driven down by a Jump: it hits the floor with a bang
					events = append(events, Event{T: "jslam", X: p.X, Y: p.Y, R: p.ArcFxR})
					p.ArcFx = false
				}
				if p.ArcBounce > 0 {
					p.VZ = math.Sqrt(2 * gr * p.ArcBounce)
					t := 2 * p.VZ / gr
					p.ArcVX, p.ArcVY = p.ArcDX*p.ArcDist/t, p.ArcDY*p.ArcDist/t
					if p.ArcG < 0 {
						p.ArcG = gr // the straight drive is over: the bounce falls normally
					}
					p.ArcBounce = 0
					events = append(events, Event{T: "bounce", X: p.X, Y: p.Y})
				} else {
					p.ArcOn, p.VZ, p.ArcVX, p.ArcVY, p.ArcG = false, 0, 0, 0, 0
					if p.ArcFree {
						p.ArcFree = false // it was never Held by this: whatever else holds it still does
					} else {
						p.Held = false
					}
				}
			}
		}
		if p.JpFly {
			if p.Held { // something else has it now
				p.JpFly, p.JpVX, p.JpVY = false, 0, 0
				continue
			}
			sgi := sg
			if p.JpG > 0 {
				sgi = p.JpG // a jump of its own (Jump) has its own parabola
			}
			p.Z += p.VZ*dt - 0.5*sgi*dt*dt
			p.VZ -= sgi * dt
			p.X = math.Min(math.Max(p.X+p.JpVX*dt, 0), g.court.Length)
			p.Y = math.Min(math.Max(p.Y+p.JpVY*dt, 0), g.court.Width)
			if p.JpJump && p.JpArmed && !p.JpStomped && p.VZ < 0 {
				events = append(events, g.stompInAir(i)...)
			}
			if p.Z <= 0 {
				p.Z, p.VZ, p.JpFly, p.JpVX, p.JpVY = 0, 0, false, 0, 0
				if p.JpJump {
					armed := p.JpArmed
					p.JpJump, p.JpArmed, p.JpG = false, false, 0
					if armed {
						events = append(events, g.stompLanding(i)...)
					}
				}
				if p.SlapChain && p.SlapAir && p.SlapT == 0 { // (a blow already on its way still lands: coming down in the middle of the third swing must not lose the kick)
					p.endChain(g.cfg.Jigglypuff.Combo.Cooldown) // landing ends the air chain
				}
			}
		}
	}
	return events
}

// validateJigglypuff checks the lists and numbers of Jigglypuff's skills.
func (c Config) validateJigglypuff() error {
	jp := c.Jigglypuff
	gr, ar, rk := jp.Combo.Ground, jp.Combo.Air, jp.RollKick
	lists := []struct {
		name string
		n    int
		v    []float64
	}{
		{"combo.ground.duration", 5, gr.Duration}, {"combo.ground.knockback", 5, gr.Knockback}, {"combo.ground.stun_duration", 5, gr.StunDuration}, {"combo.ground.step_distance", 5, gr.StepDistance},
		{"combo.air.duration", 3, ar.Duration}, {"combo.air.knockback", 3, ar.Knockback},
		{"combo.air.self_bounce_height", 2, ar.SelfBounceHeight}, {"combo.air.self_bounce_distance", 2, ar.SelfBounceDistance}, {"combo.air.foe_bounce_height", 3, ar.FoeBounceHeight}, {"combo.air.foe_bounce_distance", 3, ar.FoeBounceDistance},
	}
	for _, l := range lists {
		if len(l.v) != l.n {
			return fmt.Errorf("jigglypuff.%s must have %d entries, got %d", l.name, l.n, len(l.v))
		}
		for _, v := range l.v {
			if !(v >= 0) || math.IsInf(v, 0) {
				return fmt.Errorf("jigglypuff.%s must not be negative, got %v", l.name, v)
			}
		}
	}
	if len(gr.Hits) != 5 {
		return fmt.Errorf("jigglypuff.combo.ground.hits must have 5 entries, got %d", len(gr.Hits))
	}
	for _, h := range gr.Hits {
		if h < 1 || h > 6 {
			return fmt.Errorf("jigglypuff.combo.ground.hits entries must be 1..6, got %d", h)
		}
	}
	for name, d := range map[string][]int{"combo.ground.damage": gr.Damage, "combo.air.damage": ar.Damage} {
		want := 5
		if name == "combo.air.damage" {
			want = 3
		}
		if len(d) != want {
			return fmt.Errorf("jigglypuff.%s must have %d entries, got %d", name, want, len(d))
		}
		for _, v := range d {
			if v < 0 {
				return fmt.Errorf("jigglypuff.%s must not be negative, got %d", name, v)
			}
		}
	}
	if ar.KickDownSpeed < 0 {
		return fmt.Errorf("jigglypuff.combo.air.kick_down_speed must not be negative")
	}
	if !(jp.Gravity > 0) || !(jp.SelfGravity > 0) || !(ar.SlamSpeed > 0) || !(gr.Length > 0) || !(ar.Radius > 0) || !(rk.RollSpeed > 0) {
		return fmt.Errorf("jigglypuff: gravity, combo.air.slam_speed, combo.ground.length and combo.air.radius must be positive, roll_kick.roll_speed positive")
	}
	hs := jp.Jump
	if !(hs.Height > 0) || !(hs.Duration > 0) || hs.MinHeight > hs.MaxHeight || !(hs.SlamRadius > 0) || !(hs.SlamSpeed > 0) || hs.Damage < 0 || hs.FoeDamage < 0 {
		return fmt.Errorf("jigglypuff.jump: height, duration, slam_radius and slam_speed must be above 0, damages not negative, min_height not above max_height")
	}
	for name, v := range map[string]float64{"jump.cooldown": hs.Cooldown, "jump.air_speed_first_half": hs.AirSpeedFirstHalf, "jump.air_speed_second_half": hs.AirSpeedSecondHalf, "jump.catch_radius": hs.CatchRadius, "jump.foe_bounce_height": hs.FoeBounceHeight, "jump.foe_bounce_distance": hs.FoeBounceDistance, "jump.foe_stun_duration": hs.FoeStunDuration} {
		if !(v >= 0) || math.IsInf(v, 0) {
			return fmt.Errorf("jigglypuff.%s must not be negative, got %v", name, v)
		}
	}
	sg := jp.Sing
	if sg.Count < 1 || sg.Count > maxNotes || sg.MarksToSleep < 1 || !(sg.HP > 0) || sg.MinHeight > sg.MaxHeight || !(sg.Radius > 0) || !(sg.SpreadSpeed > 0) || !(sg.ConvergenceSpeed > 0) || !(sg.SleepDuration > 0) || !(sg.Scale >= 0) {
		return fmt.Errorf("jigglypuff.sing: count must be 1..%d, marks_to_sleep and hp at least 1, radius, spread_speed, convergence_speed and sleep_duration above 0, min_height not above max_height", maxNotes)
	}
	if sg.SwayWidth > 0 && !(sg.SwayLength > 0) {
		return fmt.Errorf("jigglypuff.sing.sway_length must be above 0 while sway_width is")
	}
	for name, v := range map[string]float64{"sing.ring_duration": sg.RingDuration, "sing.ring_radius": sg.RingRadius, "sing.mass": sg.Mass, "sing.duration": sg.Duration, "sing.mark_duration": sg.MarkDuration, "sing.sway_width": sg.SwayWidth, "sing.sway_length": sg.SwayLength} {
		if !(v >= 0) || math.IsInf(v, 0) {
			return fmt.Errorf("jigglypuff.%s must not be negative, got %v", name, v)
		}
	}
	if !(gr.PalmScale >= 0 && gr.PalmScale <= 10) {
		return fmt.Errorf("jigglypuff.combo.ground.palm_scale must be between 0 and 10, got %v", gr.PalmScale)
	}
	if !(gr.Angle > 0 && gr.Angle <= 360) {
		return fmt.Errorf("jigglypuff.combo.ground.angle must be between 0 (exclusive) and 360, got %v", gr.Angle)
	}
	for name, v := range map[string]float64{"combo.use_window": jp.Combo.UseWindow, "combo.cooldown": jp.Combo.Cooldown, "combo.ground.lunge_distance": gr.LungeDistance, "roll_kick.roll_distance": rk.RollDistance, "roll_kick.stun_duration": rk.StunDuration, "roll_kick.kick_radius": rk.KickRadius, "roll_kick.kick_distance": rk.KickDistance, "roll_kick.kick_height": rk.KickHeight,
		"roll_kick.self_height": rk.SelfHeight, "roll_kick.self_distance": rk.SelfDistance, "roll_kick.cooldown": rk.Cooldown} {
		if !(v >= 0) || math.IsInf(v, 0) {
			return fmt.Errorf("jigglypuff.%s must not be negative, got %v", name, v)
		}
	}
	if rk.Damage < 0 {
		return fmt.Errorf("jigglypuff.roll_kick.damage must not be negative, got %d", rk.Damage)
	}
	for name, r := range map[string]Reach{"combo.ground": gr.Reach, "combo.air": ar.Reach, "roll_kick": rk.Reach} {
		if r.MinHeight > r.MaxHeight {
			return fmt.Errorf("jigglypuff.%s.min_height must not exceed max_height", name)
		}
	}
	return nil
}

// stompInAir is Jigglypuff coming down in its Jump: a foe in the air within reach of its feet is stomped down to the floor, and bounces up from it (one a jump).
func (g *Game) stompInAir(i int) []Event {
	p, hs := &g.P[i], g.cfg.Jigglypuff.Jump
	for _, j := range g.foes(i) {
		f := &g.P[j]
		dx, dy := f.X-p.X, f.Y-p.Y
		d := math.Hypot(dx, dy)
		if f.Z <= 5 || math.Abs(p.Z-f.Z) > 25 || d > hs.CatchRadius+g.radius(i)+g.radius(j) || (f.Held && !f.ArcOn) {
			continue
		}
		ux, uy := float64(p.FX), float64(p.FY)
		if d > 1e-9 {
			ux, uy = dx/d, dy/d
		}
		p.JpStomped = true
		g.hit(f, hs.FoeDamage)
		if hs.FoeStunDuration > 0 {
			g.stun(f, hs.FoeStunDuration)
		}
		f.ArcOn, f.Held, f.VZ, f.ArcVX, f.ArcVY, f.ArcG = true, true, -hs.SlamSpeed, 0, 0, 0
		f.ArcBounce, f.ArcDist, f.ArcDX, f.ArcDY = hs.FoeBounceHeight, hs.FoeBounceDistance, ux, uy
		f.ArcFx, f.ArcFxR = true, hs.CatchRadius
		return []Event{{T: "jstomp", X: f.X, Y: f.Y, Z: f.Z, R: hs.CatchRadius, S: i, DX: ux, DY: uy}}
	}
	return nil
}

// stompLanding is the shock of a Jump cast in the air coming down: the foes within slam_radius (by height) and the projectiles it reaches are hurt `damage`.
func (g *Game) stompLanding(i int) []Event {
	p, hs := &g.P[i], g.cfg.Jigglypuff.Jump
	for _, j := range g.foes(i) {
		if f := &g.P[j]; dist(p, f) < hs.SlamRadius+g.radius(j) && hs.Reach.hits(f) {
			g.hit(f, hs.Damage)
		}
	}
	for k := range g.Balls {
		if b := &g.Balls[k]; g.side(b.Owner) != g.side(i) && math.Hypot(b.X-p.X, b.Y-p.Y) < hs.SlamRadius+g.ballRadius(b) {
			b.HP -= hs.Damage
		}
	}
	return []Event{{T: "slam", X: p.X, Y: p.Y, R: hs.SlamRadius}}
}
