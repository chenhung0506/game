package main

import (
	"fmt"
	"math"
)

// Eevee: three skills (see Config.Eevee).
//
// The main button (Skill) is the Quick Attack chain, four blows, one per press: Eevee sidesteps (left of the line to the foe on the first and third blows, right
// on the second and fourth), then leaps at the spot the foe stands on and straight through it, wrapped in lightning. A press made while a blow is on is kept and starts
// the next one when it ends, like Jigglypuff's chain; the chain has a window from its first press, and its cooldown starts when it is finished or runs out.
//
// Pounce (Input.Pounce) kicks the foe in front of it up at 45 degrees, leaps after it and slaps it down (stunning it): it lands in a burst of water that hurts what is near, and Eevee, spinning
// round in the air, brings its tail down on the ground there as it lands: the foe is stunned again, in another burst.
//
// Ram (Input.Pounce's sibling, Input.Ram) is Gyarados's Surf with fire: a wave that carries the foes it meets, flames bursting along the way, and a run of flames where it ends that throws
// them up. It rides on the Surf code (Player.SurfT/SurfLeft/SurfBy..., waveOf).

const (
	eeveeBlows   = 4   // blows in the Quick Attack chain
	eeveePillars = 3   // pillars of water in Pounce
	finishHold   = 0.3 // seconds a foe stays up after a finishing flame (so it stays up while they follow one another)
)

// stepEevee runs the three skills and reports whether Eevee is rooted this tick (the walking code stays out of it).
func (g *Game) stepEevee(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	for _, t := range []*float64{&p.EvCD, &p.PoCD, &p.WaveCD, &p.StarCD, &p.SandCD} {
		if *t > 0 {
			if *t -= dt; *t < 1e-9 {
				*t = 0
			}
		}
	}
	if p.Held { // something else has it: it does not run its own skills
		g.dropEevee(i)
		return events, false
	}
	if p.gigantamax() { // the Gigantamax Eevee: the hug and the stars in place of the chain and Pounce (eevee_gmax.go); its damage is its ultimate's
		defer g.ultimateDamage()()
		return g.stepEeveeGmax(i, in, dt)
	}
	p.StarT, p.SandT = 0, 0 // the Gigantamax form is over: a cast that was running no longer roots it
	events = append(events, g.stepPounce(i, in, dt)...)
	ev, ramRooted := g.stepRam(i, in, dt)
	events = append(events, ev...)
	events = append(events, g.stepZap(i, in, dt)...)
	events = append(events, g.stepFinish(i, dt)...)
	return events, p.EvPhase != 0 || p.PoLeft > 0 || p.PoChargeT > 0 || ramRooted
}

// endZap stops the chain and starts its cooldown.
func (p *Player) endZap(cooldown float64) {
	p.EvChain, p.EvN, p.EvWin, p.EvQ = false, 0, 0, false
	p.EvPhase, p.EvT, p.EvLeft = 0, 0, 0
	p.EvCD = cooldown
}

// dropEevee cuts all three skills short (stunned, frozen, held): a chain that was running starts its cooldown, a jump comes down, a wave that was riding is let go by dropSurf.
func (g *Game) dropEevee(i int) {
	p := &g.P[i]
	if p.EvChain || p.EvPhase != 0 {
		p.endZap(g.cfg.Eevee.Combo.Cooldown)
	}
	p.EvQ, p.PoChargeT = false, 0
	if p.PoLeft > 0 {
		p.PoLeft = 0
		if p.Z > 0 && !p.Held { // it falls from where it is (stepArcs)
			p.JpFly, p.VZ, p.JpG = true, 0, 0
		}
	}
	p.EvRide = false
}

// ---- Quick Attack ----

func (g *Game) stepZap(i int, in Input, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	cb := g.cfg.Eevee.Combo
	press := in.Skill && !p.EvHeld
	p.EvHeld = in.Skill
	if press {
		p.EvQ = true
	}
	if p.EvPhase != 0 {
		events = append(events, g.zapMove(i, dt)...)
	}
	if p.EvQ && p.EvPhase == 0 && p.PoLeft == 0 && p.PoChargeT == 0 && !p.surfing() && p.Z == 0 {
		if p.EvChain || p.EvCD == 0 {
			if !p.EvChain {
				p.EvChain, p.EvN, p.EvWin = true, 0, cb.UseWindow
			}
			p.EvQ = false
			events = append(events, g.zapStart(i)...)
		}
	}
	if p.EvPhase == 0 && !(p.EvChain && p.EvQ) {
		p.EvQ = false // a press that could not start anything is not kept
	}
	if p.EvChain && p.EvPhase == 0 {
		if p.EvWin -= dt; p.EvWin < 1e-9 {
			p.endZap(cb.Cooldown)
		}
	}
	return events
}

// zapStart begins blow EvN: the sidestep, to the left of the line to the foe on even blows and to the right on odd ones.
func (g *Game) zapStart(i int) []Event {
	p := &g.P[i]
	cb := g.cfg.Eevee.Combo
	n := p.EvN
	ux, uy := g.eeveeAim(i)
	p.EvDX, p.EvDY = ux, uy
	p.EvSX, p.EvSY = uy, -ux // the left of someone facing (ux, uy), the screen's y pointing down
	if n%2 == 1 {
		p.EvSX, p.EvSY = -uy, ux
	}
	p.EvPhase, p.EvT, p.EvLeft, p.EvHits = 1, cb.HopDuration, cb.SideDistance[n], 0
	return []Event{{T: "evhop", S: i, X: p.X, Y: p.Y, DX: p.EvSX, DY: p.EvSY, K: n}}
}

// eeveeAim is the way Quick Attack, Ram and the Hug go on their own: at the nearest foe in sight. A foe hidden in grass is never aimed at: with nobody in sight
// it is the way the left stick is held, else the way Eevee faces. Under 禁用自動攻擊 it is always the walking stick's last
// direction (else the way Eevee faces), never at the foe.
func (g *Game) eeveeAim(i int) (float64, float64) {
	p := &g.P[i]
	if g.manualAim(i) {
		if ux, uy := unit(p.AimX, p.AimY); ux != 0 || uy != 0 {
			return ux, uy
		}
		return unit(float64(p.FX), float64(p.FY))
	}
	if o := g.nearestSeenFoe(i); o != nil {
		if ux, uy := unit(o.X-p.X, o.Y-p.Y); ux != 0 || uy != 0 {
			return ux, uy
		}
	} else if p.In.DX != 0 || p.In.DY != 0 {
		return p.AimX, p.AimY
	}
	return unit(float64(p.FX), float64(p.FY))
}

// leapDir is the way a Quick Attack leap goes: the left stick's direction (the exact one of a joystick, else the key's 8-way one; Step has already put it in AimX/AimY) while the stick is held, otherwise eeveeAim.
func (g *Game) leapDir(i int) (float64, float64) {
	p := &g.P[i]
	if p.In.DX != 0 || p.In.DY != 0 {
		return p.AimX, p.AimY
	}
	return g.eeveeAim(i)
}

// zapMove moves Eevee through the sidestep or the leap it is in, and hurts what the leap passes.
func (g *Game) zapMove(i int, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	cb := g.cfg.Eevee.Combo
	n := p.EvN
	if p.EvPhase == 1 {
		step := p.EvLeft
		if cb.HopDuration > 0 {
			step = math.Min(p.EvLeft, cb.SideDistance[n]/cb.HopDuration*dt)
		}
		p.X = math.Min(math.Max(p.X+p.EvSX*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.EvSY*step, 0), g.court.Width)
		p.EvLeft -= step
		if p.EvT -= dt; p.EvT < 1e-9 || p.EvLeft < 1e-9 {
			// the leap goes the way the left stick is held, and with no stick at the spot the foe stands on now
			p.EvDX, p.EvDY = g.leapDir(i)
			p.EvPhase, p.EvT, p.EvLeft, p.EvHits = 2, cb.Duration[n], cb.LeapDistance[n], 0
			events = append(events, Event{T: "evleap", S: i, X: p.X, Y: p.Y, DX: p.EvDX, DY: p.EvDY, R: cb.LeapDistance[n], K: n})
		}
		return events
	}
	step := math.Min(p.EvLeft, cb.LeapDistance[n]/cb.Duration[n]*dt)
	if p.EvT-dt < 1e-9 {
		step = p.EvLeft // the last tick takes what is left, so the leap is exactly as long as set
	}
	ux, uy := p.EvDX, p.EvDY
	x0, y0 := p.X, p.Y
	p.X = math.Min(math.Max(x0+ux*step, 0), g.court.Length)
	p.Y = math.Min(math.Max(y0+uy*step, 0), g.court.Width)
	p.EvLeft -= step
	rg := g.radius(i)
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if p.EvHits&(1<<j) != 0 || !cb.Reach.hits(f) || segDist(f.X, f.Y, x0, y0, p.X, p.Y) > rg+g.radius(j)+cb.Radius {
			continue
		}
		p.EvHits |= 1 << j
		g.hit(f, cb.Damage[n])
		g.knockBack(x0, y0, f, cb.Knockback[n], ux, uy)
		dur := g.cfg.Paralyze.RecoveryTime
		if n < len(cb.ParalyzeDuration) {
			dur = cb.ParalyzeDuration[n]
		}
		g.paralyzeFor(f, dur)
		events = append(events, Event{T: "evhit", S: i, X: f.X, Y: f.Y, Z: f.Z, DX: ux, DY: uy, K: n})
	}
	vx, vy := -uy, ux
	g.hurtClones(i, cb.Reach, cb.Damage[n], func(x, y, r float64) bool { // a clone or a solid is crossed once: on the tick the leap passes it
		along, across := (x-x0)*ux+(y-y0)*uy, (x-x0)*vx+(y-y0)*vy
		return along > 0 && along <= step && math.Abs(across) <= rg+r+cb.Radius
	})
	if p.EvT -= dt; p.EvT < 1e-9 { // the blow is over: the next press starts the next one, the last one ends the chain
		p.EvPhase, p.EvT, p.EvLeft = 0, 0, 0
		if p.EvN++; p.EvN >= eeveeBlows {
			p.endZap(cb.Cooldown)
		}
	}
	return events
}

// ---- Pounce ----

func (g *Game) stepPounce(i int, in Input, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	po := g.pounceNow()
	events = append(events, g.stepPillars(i, dt)...)
	if p.PoChargeT > 0 { // gathering water, rooted; when it is gathered the pillars rise (and Eevee jumps whether or not they hit anyone)
		if p.PoChargeT -= dt; p.PoChargeT > 1e-9 {
			return events
		}
		p.PoChargeT = 0
		events = append(events, g.pounceStart(i)...)
	} else if p.PoLeft == 0 {
		ax, ay, aimed := g.handAim(i, in) // aimed by hand, else at a foe in sight
		if !in.Pounce || !aimed || p.PoCD > 0 || p.EvPhase != 0 || p.surfing() || p.Z != 0 {
			return events
		}
		if po.ChargeDuration > 0 {
			if p.EvChain { // pouncing from between the blows of a chain ends it, with no cooldown
				p.endZap(0)
			}
			p.EvQ, p.PoChargeT, p.PoCD = false, po.ChargeDuration, po.Cooldown
			g.aimPounce(i, ax, ay)
			return events
		}
		g.aimPounce(i, ax, ay)
		events = append(events, g.pounceStart(i)...)
	}
	if p.PoSmashed && p.PoPause > 0 { // after the slap it hangs where it is
		p.PoPause = math.Max(p.PoPause-dt, 0)
		return events
	}
	if p.PoLeft -= dt; p.PoLeft < 1e-9 { // down
		p.PoLeft, p.Z = 0, 0
		p.X, p.Y = p.PoTX, p.PoTY
		if p.PoSmashed { // it has spun round in the air and its tail comes down on the ground: the foe where it landed is stunned again, in another burst of water
			if f := &g.P[p.PoTarget-1]; math.Hypot(f.X-p.PoTX, f.Y-p.PoTY) <= po.SlamRadius+g.radius(p.PoTarget-1) {
				f.BoundT, f.BoundWater = math.Max(f.BoundT, po.TailBindDuration), true // rooted in water, like Greninja's X Slash: no walking and no movement skills, the rest still work
				events = append(events, Event{T: "evslam", S: i, X: f.X, Y: f.Y, R: po.SlamRadius})
			}
		}
		return events
	}
	ts, dive := po.jumpTimes()
	t := ts + dive - p.PoLeft // seconds since take-off: up, a stay at the top, down (like Magikarp's jump)
	if t < 0 {                // waiting for the foe to reach the top of its flight
		return events
	}
	if p.PoSmashed { // the dive after the pause: down from where it hung, over to the foe's landing spot, spinning (the page) for its tail
		s := math.Min(1, math.Max(0, 1-p.PoLeft/dive))
		p.Z = p.PoZ0 * (1 - s*s)
		p.X, p.Y = p.PoX0+(p.PoTX-p.PoX0)*s, p.PoY0+(p.PoTY-p.PoY0)*s
		return events
	}
	if po.RiseDuration > 0 { // a straight rise, slowing as it reaches the foe; the slap is at the top
		s := math.Min(1, t/ts)
		p.Z = po.Height * (1 - (1-s)*(1-s))
		p.X, p.Y = p.PoX0+(p.PoTX-p.PoX0)*s, p.PoY0+(p.PoTY-p.PoY0)*s
		if !p.PoSmashed && t >= ts {
			events = append(events, g.pounceSlap(i)...)
		}
		return events
	}
	rise := (po.Duration - po.HighestPointDuration) / 2
	switch {
	case t < rise && rise > 0:
		s := t / rise
		p.Z = po.Height * (1 - (1-s)*(1-s))
	case t < rise+po.HighestPointDuration || rise <= 0: // (a stay as long as the jump: it hangs at the top all the way)
		p.Z = po.Height
	default:
		s := (t - rise - po.HighestPointDuration) / rise
		p.Z = po.Height * (1 - s*s)
	}
	k := math.Min(1, t/p.PoTS)
	if p.PoSmashed { // after the slap it drifts on, over the foe's new landing spot
		k = math.Min(1, (t-p.PoTS)/math.Max(po.Duration-p.PoTS, 1e-9))
	}
	p.X, p.Y = p.PoX0+(p.PoTX-p.PoX0)*k, p.PoY0+(p.PoTY-p.PoY0)*k
	if !p.PoSmashed && t >= p.PoTS { // at the middle of the jump it is over the foe: down it goes
		events = append(events, g.pounceSlap(i)...)
	}
	return events
}

// pounceStart raises the three pillars (stepPillars, one after another) and sets Eevee off: it jumps only if the third pillar throws a foe up, to where the foe the third pillar
// throws up will be when the jump is half over, just short of it.
func (g *Game) pounceStart(i int) []Event {
	p := &g.P[i]
	po := g.pounceNow()
	if p.EvChain || p.EvPhase != 0 { // pouncing from between the blows of a chain ends it, with no cooldown
		p.endZap(0)
	}
	p.EvQ = false
	ux, uy := p.EvDX, p.EvDY
	back := 2 * g.radius(i)
	if j := g.nearestFoe(i); j >= 0 {
		back = g.radius(i) + g.radius(j)
	}
	p.PoPillarN, p.PoPillarIn = 0, 0
	v := math.Sqrt(2 * po.FoeGravity * po.KickHeight)
	t := 2 * v / po.FoeGravity
	top := v / po.FoeGravity // seconds to the top of the foe's flight; it floats there hang_duration, and Eevee jumps so that it is over the foe, at the middle of its own jump, when that is over
	ts, dive := po.jumpTimes()
	lastAt := float64(eeveePillars-1) * po.PillarInterval // the third pillar rises then; Eevee leaves the ground only if it threw a foe up
	delay := math.Max(lastAt+1.0/tickRate, lastAt+top+po.HangDuration-ts)
	p.PoLeft, p.PoCD, p.PoTarget, p.PoSmashed, p.PoTS = ts+dive+delay, po.Cooldown, 0, false, ts
	cx, cy := g.pillarSpot(i, eeveePillars)
	p.PoTX = math.Min(math.Max(cx+ux*po.KickDistance/t*top-ux*back, 0), g.court.Length)
	p.PoTY = math.Min(math.Max(cy+uy*po.KickDistance/t*top-uy*back, 0), g.court.Width)
	return nil
}

// aimPounce fixes where Pounce's pillars will rise: along (ux, uy) from where Eevee stands now. With a charge this is done when the charge begins, so neither the foe
// moving nor anything else shifts the pillars while it gathers (and the page can mark them).
func (g *Game) aimPounce(i int, ux, uy float64) {
	p := &g.P[i]
	p.EvDX, p.EvDY, p.PoX0, p.PoY0 = ux, uy, p.X, p.Y
}

// pillarSpot is where pillar n (1..3) rises: along Eevee's way, pillar_distance from where it stood and pillar_spacing between one and the next.
func (g *Game) pillarSpot(i, n int) (float64, float64) {
	p := &g.P[i]
	po := g.pounceNow()
	d := po.PillarDistance + float64(n-1)*po.PillarSpacing
	return math.Min(math.Max(p.PoX0+p.EvDX*d, 0), g.court.Length), math.Min(math.Max(p.PoY0+p.EvDY*d, 0), g.court.Width)
}

// stepPillars slides the foes the pillars have pushed, and raises the next pillar when it is due (one every pillar_interval).
func (g *Game) stepPillars(i int, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	for j := range g.P {
		if f := &g.P[j]; f.PshBy == i+1 {
			f.X = math.Min(math.Max(f.X+f.PshVX*dt, 0), g.court.Length)
			f.Y = math.Min(math.Max(f.Y+f.PshVY*dt, 0), g.court.Width)
			if f.PshT -= dt; f.PshT < 1e-9 {
				f.PshBy, f.PshT = 0, 0
			}
		}
	}
	if p.PoPillarN >= eeveePillars || p.PoLeft == 0 {
		return events
	}
	po := g.pounceNow()
	for p.PoPillarIn -= dt; p.PoPillarN < eeveePillars && p.PoPillarIn < 1e-9; p.PoPillarIn += po.PillarInterval {
		p.PoPillarN++
		events = append(events, g.pillar(i, p.PoPillarN)...)
	}
	if p.PoPillarN == eeveePillars && p.PoTarget == 0 && p.PoLeft > 0 && !p.PoSmashed && p.Z == 0 { // the pillars caught no one: there is nothing to jump after
		p.PoLeft = 0
	}
	return events
}

// pillar raises pillar n: each foe it catches takes pillar_damage; the first two push it on to the next pillar, the third throws it up (as high as Pounce always has).
func (g *Game) pillar(i, n int) []Event {
	p := &g.P[i]
	po := g.pounceNow()
	cx, cy := g.pillarSpot(i, n)
	events := []Event{{T: "evpillar", S: i, X: cx, Y: cy, R: po.PillarRadius, K: n, L: po.PillarDuration}}
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if f.Held || !po.Reach.hits(f) || math.Hypot(f.X-cx, f.Y-cy) > po.PillarRadius+g.radius(j) {
			continue
		}
		g.hit(f, po.PillarDamage)
		if g.gatheringBall(f) { // past its ring a gathering ultimate cannot be broken: the pillar hurts, nothing more
			continue
		}
		if n < eeveePillars {
			nx, ny := g.pillarSpot(i, n+1)
			push := math.Max(po.PillarInterval*0.8, 1.0/tickRate)
			f.PshBy, f.PshT, f.PshVX, f.PshVY = i+1, push, (nx-f.X)/push, (ny-f.Y)/push
			g.stun(f, push)
			continue
		}
		v := math.Sqrt(2 * po.FoeGravity * po.KickHeight)
		t := 2 * v / po.FoeGravity
		f.ArcOn, f.Held, f.VZ, f.ArcBounce, f.ArcG, f.ArcBy, f.ArcWater = true, true, v, 0, po.FoeGravity, i+1, false
		f.ArcVX, f.ArcVY = p.EvDX*po.KickDistance/t, p.EvDY*po.KickDistance/t
		f.ArcHang = po.HangDuration
		p.PoTarget = j + 1
		events = append(events, Event{T: "evkick", S: i, X: f.X, Y: f.Y, Z: f.Z, DX: p.EvDX, DY: p.EvDY})
	}
	return events
}

// waterSlam is a foe that Pounce slapped down landing: the foes of whoever slapped it near the spot take slam_damage, in a burst of water.
func (g *Game) waterSlam(f *Player) []Event {
	o := f.ArcBy - 1
	f.ArcBy = 0
	if o < 0 || o >= len(g.P) {
		return nil
	}
	po := g.pounceNow()
	for _, j := range g.foes(o) {
		if v := &g.P[j]; po.Reach.hits(v) && math.Hypot(v.X-f.X, v.Y-f.Y) <= po.SlamRadius+g.radius(j) {
			g.hit(v, po.SlamDamage)
		}
	}
	g.hurtClones(o, po.Reach, po.SlamDamage, circle(f.X, f.Y, po.SlamRadius))
	return []Event{{T: "evslam", S: o, X: f.X, Y: f.Y, R: po.SlamRadius}}
}

// ---- Ram ----

// stepRam calls the wave up and rides it (the Surf code, see waveOf), with flames bursting along the way; it says whether Eevee is rooted.
func (g *Game) stepRam(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	rm := g.cfg.Eevee.Ram
	if in.Ram && !p.surfing() && p.WaveCD == 0 && p.EvPhase == 0 && p.PoLeft == 0 && p.PoChargeT == 0 && p.Z == 0 {
		if p.EvChain { // a ram between the blows of a chain ends it, with no cooldown
			p.endZap(0)
		}
		p.EvQ = false
		p.WaveCD, p.SurfT, p.SurfLeft = rm.Cooldown, rm.SummonDuration, rm.Distance
		p.SurfX, p.SurfY = g.surfDir(i, in)
		p.EvDX, p.EvDY = p.SurfX, p.SurfY
		p.EvRide, p.EvFlameN = true, 0
		events = append(events, Event{T: "surf", S: i, X: p.X, Y: p.Y, R: rm.Width, DX: p.SurfX, DY: p.SurfY})
	}
	rooted := p.surfing() // through the tick the ride ends in, free from the next
	if p.SurfT > 0 {
		if p.SurfT -= dt; p.SurfT < 1e-9 {
			p.SurfT = 0
		}
	} else if p.SurfLeft > 0 {
		events = append(events, g.surf(i, math.Min(rm.Speed*dt, p.SurfLeft))...)
		if rm.CarryFlames > 0 { // a flame every distance/carry_flames of the ride
			due := min(rm.CarryFlames, int((rm.Distance-p.SurfLeft)/(rm.Distance/float64(rm.CarryFlames))+1e-9))
			for ; p.EvFlameN < due; p.EvFlameN++ {
				x, y := g.flameSpot(i, p.X, p.Y)
				events = append(events, g.flame(i, x, y, false))
			}
		}
	}
	if p.EvRide && !p.surfing() { // the ride is over (the distance, or a wall)
		events = append(events, g.endRam(i)...)
	}
	return events, rooted
}

// endRam is the ride coming to its end: what the wave carries is thrown up (it falls, and takes landing_damage, when the flames are done) and the finishing flames start.
func (g *Game) endRam(i int) []Event {
	p := &g.P[i]
	rm := g.cfg.Eevee.Ram
	p.EvRide = false
	for v := range g.P {
		if f := &g.P[v]; f.SurfBy == i+1 {
			f.SurfBy, f.SurfOff, f.SurfIn, f.Held = 0, 0, 0, false
			if g.gatheringBall(f) { // set down, not thrown up: a gathering ultimate past its ring goes on
				continue
			}
			g.launch(f, math.Max(f.Z, rm.LiftHeight), finishHold)
			f.JuggleFall = rm.LandingDamage
		}
	}
	p.EvFinLeft, p.EvFinIn = rm.FinishFlames, 0
	p.EvFinX, p.EvFinY = p.X, p.Y
	return nil
}

// stepFinish bursts the finishing flames one after another.
func (g *Game) stepFinish(i int, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	if p.EvFinLeft == 0 {
		return nil
	}
	rm := g.cfg.Eevee.Ram
	for p.EvFinIn -= dt; p.EvFinLeft > 0 && p.EvFinIn < 1e-9; p.EvFinIn += rm.FinishFlameInterval {
		x, y := g.flameSpot(i, p.EvFinX, p.EvFinY)
		events = append(events, g.flame(i, x, y, true))
		p.EvFinLeft--
	}
	return events
}

// flameSpot is where a flame near (ox, oy) bursts: on the nearest foe the wave can have in it (a little off its middle), else in front of the wave.
func (g *Game) flameSpot(i int, ox, oy float64) (float64, float64) {
	p := &g.P[i]
	rm := g.cfg.Eevee.Ram
	jx, jy := (g.rng.Float64()*2-1)*rm.FlameRadius/3, (g.rng.Float64()*2-1)*rm.FlameRadius/3
	best, bestD := -1, math.Inf(1)
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if d := math.Hypot(f.X-ox, f.Y-oy); d < bestD && d <= rm.Width/2+rm.FlameRadius+g.radius(j) {
			best, bestD = j, d
		}
	}
	if best >= 0 {
		return g.P[best].X + jx, g.P[best].Y + jy
	}
	lat := (g.rng.Float64()*2 - 1) * rm.Width / 2
	return ox + p.SurfX*(g.radius(i)+rm.FlameRadius/2) - p.SurfY*lat, oy + p.SurfY*(g.radius(i)+rm.FlameRadius/2) + p.SurfX*lat
}

// flame is one burst of fire at (x, y): the foes within flame_radius take flame_damage. A finishing flame also lifts them finish_launch_height higher than they are, and they
// stay up for the next; the flames along the way push no one.
func (g *Game) flame(i int, x, y float64, finish bool) Event {
	rm := g.cfg.Eevee.Ram
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if !(rm.Reach.hits(f) || f.Juggle) || math.Hypot(f.X-x, f.Y-y) > rm.FlameRadius+g.radius(j) {
			continue
		}
		g.hit(f, rm.FlameDamage)
		if finish && rm.FinishLaunchHeight > 0 && !g.gatheringBall(f) {
			h := f.Z
			if f.Juggle {
				h = math.Max(h, f.JuggleH)
			}
			g.relaunch(f, h+rm.FinishLaunchHeight, finishHold)
		}
	}
	g.hurtClones(i, rm.Reach, rm.FlameDamage, circle(x, y, rm.FlameRadius))
	e := Event{T: "evflame", S: i, X: x, Y: y, R: rm.FlameRadius}
	if finish {
		e.K = 1
	}
	return e
}

// validateEevee checks the lists and numbers of Eevee's skills.
func (c Config) validateEevee() error {
	cb, po, rm := c.Eevee.Combo, c.Eevee.Pounce, c.Eevee.Ram
	lists := []struct {
		name string
		v    []float64
	}{
		{"combo.duration", cb.Duration}, {"combo.side_distance", cb.SideDistance}, {"combo.leap_distance", cb.LeapDistance},
		{"combo.knockback", cb.Knockback},
	}
	for _, l := range lists {
		if len(l.v) != eeveeBlows {
			return fmt.Errorf("eevee.%s must have %d entries, got %d", l.name, eeveeBlows, len(l.v))
		}
		for _, v := range l.v {
			if !(v >= 0) || math.IsInf(v, 0) {
				return fmt.Errorf("eevee.%s must not be negative, got %v", l.name, v)
			}
		}
	}
	if len(cb.Damage) != eeveeBlows {
		return fmt.Errorf("eevee.combo.damage must have %d entries, got %d", eeveeBlows, len(cb.Damage))
	}
	for _, d := range cb.Damage {
		if d < 0 {
			return fmt.Errorf("eevee.combo.damage must not be negative, got %d", d)
		}
	}
	for _, d := range cb.Duration {
		if !(d > 0) {
			return fmt.Errorf("eevee.combo.duration entries must be above 0, got %v", d)
		}
	}
	for name, v := range map[string]float64{"combo.use_window": cb.UseWindow, "combo.cooldown": cb.Cooldown, "combo.hop_duration": cb.HopDuration, "combo.radius": cb.Radius,
		"pounce.cooldown": po.Cooldown, "pounce.rise_duration": po.RiseDuration, "pounce.dive_duration": po.DiveDuration, "pounce.charge_duration": po.ChargeDuration, "pounce.pillar_distance": po.PillarDistance, "pounce.pillar_spacing": po.PillarSpacing, "pounce.pillar_interval": po.PillarInterval, "pounce.pillar_radius": po.PillarRadius, "pounce.pillar_duration": po.PillarDuration, "pounce.kick_distance": po.KickDistance, "pounce.slam_radius": po.SlamRadius, "pounce.smash_stun_duration": po.SmashStunDuration, "pounce.smash_distance": po.SmashDistance, "pounce.slam_pause": po.SlamPause, "pounce.hang_duration": po.HangDuration, "pounce.tail_bind_duration": po.TailBindDuration,
		"ram.flame_radius": rm.FlameRadius, "ram.finish_launch_height": rm.FinishLaunchHeight, "ram.finish_flame_interval": rm.FinishFlameInterval} {
		if !(v >= 0) || math.IsInf(v, 0) {
			return fmt.Errorf("eevee.%s must not be negative, got %v", name, v)
		}
	}
	for name, v := range map[string]float64{"pounce.height": po.Height, "pounce.duration": po.Duration, "pounce.kick_height": po.KickHeight, "pounce.foe_gravity": po.FoeGravity, "pounce.slam_speed": po.SlamSpeed,
		"ram.speed": rm.Speed, "ram.distance": rm.Distance, "ram.width": rm.Width, "ram.carry_interval": rm.CarryInterval} {
		if !(v > 0) || math.IsInf(v, 0) {
			return fmt.Errorf("eevee.%s must be above 0, got %v", name, v)
		}
	}
	if !(po.HighestPointDuration >= 0 && po.HighestPointDuration <= po.Duration) {
		return fmt.Errorf("eevee.pounce.highest_point_duration must be 0 up to duration, got %v", po.HighestPointDuration)
	}
	for name, v := range map[string]int{"pounce.slam_damage": po.SlamDamage, "pounce.pillar_damage": po.PillarDamage, "pounce.smash_damage": po.SmashDamage, "ram.damage": rm.Damage, "ram.carry_damage": rm.CarryDamage, "ram.landing_damage": rm.LandingDamage,
		"ram.flame_damage": rm.FlameDamage, "ram.carry_flames": rm.CarryFlames, "ram.finish_flames": rm.FinishFlames} {
		if v < 0 {
			return fmt.Errorf("eevee.%s must not be negative, got %d", name, v)
		}
	}
	for name, v := range map[string]float64{"ram.cooldown": rm.Cooldown, "ram.summon_duration": rm.SummonDuration, "ram.lift_height": rm.LiftHeight} {
		if !(v >= 0) || math.IsInf(v, 0) {
			return fmt.Errorf("eevee.%s must not be negative, got %v", name, v)
		}
	}
	return nil
}

// jumpTimes is how long Pounce's jump takes up to the slap (the rise) and from the pause to the ground (the dive): rise_duration and dive_duration, else half of `duration` each.
func (po pounceCfg) jumpTimes() (rise, dive float64) {
	rise, dive = po.Duration/2, po.Duration/2
	if po.RiseDuration > 0 {
		rise = po.RiseDuration
	}
	if po.DiveDuration > 0 {
		dive = po.DiveDuration
	}
	return rise, dive
}

// pounceSlap is the slap at the top of the jump: the kicked foe is driven down and forward and stunned, and Eevee hangs where it is for slam_pause.
func (g *Game) pounceSlap(i int) []Event {
	var events []Event
	p := &g.P[i]
	po := g.pounceNow()
	p.PoSmashed, p.PoZ0, p.PoPause = true, p.Z, po.SlamPause
	if f := &g.P[p.PoTarget-1]; f.ArcOn && f.ArcBy == i+1 && math.Hypot(f.X-p.X, f.Y-p.Y) <= po.SlamRadius+g.radius(i)+g.radius(p.PoTarget-1) {
		f.VZ, f.ArcBounce, f.ArcWater, f.ArcHang = -po.SlamSpeed, 0, true, 0
		// down and forward: the time to fall from here at slam_speed under the foe's gravity sets how fast it goes along, so it lands smash_distance away
		fall := math.Max((-po.SlamSpeed+math.Sqrt(po.SlamSpeed*po.SlamSpeed+2*po.FoeGravity*f.Z))/po.FoeGravity, 0.03)
		f.ArcVX, f.ArcVY = p.EvDX*po.SmashDistance/fall, p.EvDY*po.SmashDistance/fall
		back := g.radius(i) + g.radius(p.PoTarget-1)
		p.PoX0, p.PoY0 = p.X, p.Y
		p.PoTX = math.Min(math.Max(f.X+p.EvDX*(po.SmashDistance-back), 0), g.court.Length)
		p.PoTY = math.Min(math.Max(f.Y+p.EvDY*(po.SmashDistance-back), 0), g.court.Width)
		g.hit(f, po.SmashDamage)
		g.stun(f, po.SmashStunDuration)
		events = append(events, Event{T: "evsplash", S: i, X: f.X, Y: f.Y, Z: f.Z, DX: p.EvDX, DY: p.EvDY, R: po.SlamRadius})
	}
	return events
}
