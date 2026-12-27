package main

import (
	"fmt"
	"math"
)

// Mew: three skills (see Config.Mew).
//
// The main button (Skill) is Teleport: a short hop the way the left stick is held (else the way Mew faces). While a foe carries Mew's mark (Photon Geyser) the hop goes to that
// foe's side instead, throwing it up into the air, and black balls come out round Mew that shoot at it like Razor Leaf's leaves. Every
// hop also sends off the black balls lying on the ground.
//
// Photon Geyser (Input.Photon) is a small, fast ball of light. The foe it hits is marked and it bursts, throwing pink orbs and black balls onto the ground round the spot.
//
// Zen Headbutt (Input.Headbutt) rides the Surf code (see waveOf): Mew charges in a pink bubble, sweeping up the foes it meets and dropping `orbs` pink orbs evenly
// along its way, to the left and the right in turn. When the ride ends what it carries is knocked away along the ground (it never goes up into the air), and if anyone was, every pink orb of Mew's flies off their way.

// The stages of a pink orb (Ball.Phase).
const (
	orbScatter = iota // flying out of a burst to its spot on the ground
	orbLying          // on the ground, hurting nobody
	orbRecall         // sent off (a pink one by Zen Headbutt's throw, a black one by Teleport): it aims once, as it takes off, and flies straight
)

const (
	orbScatterTime = 0.3 // seconds an orb takes from the burst to the ground
	orbScatterTop  = 40  // and how high it goes on the way
)

type mewTeleportCfg struct {
	Reach            // of the black balls
	Distance float64 `json:"distance"`
	Cooldown float64 `json:"cooldown"`
	Balls    int     `json:"balls"` // how many black balls come out on a hop to a marked foe
	Scatter  float64 `json:"scatter_radius"`
	MinDelay float64 `json:"min_delay"`
	MaxDelay float64 `json:"max_delay"`
	Speed    float64 `json:"speed"`
	Radius   float64 `json:"radius"`
	HP       int     `json:"hp"`
	Damage   int     `json:"damage"`
	Mass     float64 `json:"mass"`
	// The marked foe Mew hops to is thrown up to launch_height for launch_duration seconds (0 in either = not thrown); with free_in_air it can
	// still walk and use its skills up there.
	LaunchHeight   float64 `json:"launch_height"`
	LaunchDuration float64 `json:"launch_duration"`
	FreeInAir      bool    `json:"free_in_air"`
}

type mewPhotonCfg struct {
	Reach
	Cooldown        float64 `json:"cooldown"`
	Speed           float64 `json:"speed"`
	Radius          float64 `json:"radius"`
	HP              int     `json:"hp"`
	Damage          int     `json:"damage"`
	Mass            float64 `json:"mass"`
	MarkDuration    float64 `json:"mark_duration"`
	ExplosionRadius float64 `json:"explosion_radius"`
	ExplosionDamage int     `json:"explosion_damage"`
	Orbs            int     `json:"orbs"`           // pink orbs the burst throws onto the ground
	BlackOrbs       int     `json:"black_orbs"`     // black balls it throws onto the ground; Mew's next Teleport sends them off (mew.orb's numbers, like the pink ones)
	OrbDistance     float64 `json:"orb_distance"`   // how far from the burst they come down, at most
	WarningRadius   float64 `json:"warning_radius"` // radius of the warning ring and lane shown round the flying ball (0 = no warning)
	Scale           float64 `json:"scale"`          // how big the flying ball is drawn (the page only; what hits is radius)
}

// mewOrbCfg is the pink orb lying on the ground (from Photon Geyser's burst or Zen Headbutt's trail) and flying back at a thrown foe.
type mewOrbCfg struct {
	Reach
	Radius         float64 `json:"radius"`
	HP             int     `json:"hp"`
	Mass           float64 `json:"mass"`
	Duration       float64 `json:"duration"` // seconds it lies on the ground
	Speed          float64 `json:"speed"`    // flying after a thrown foe
	Damage         int     `json:"damage"`
	RecallDuration float64 `json:"recall_duration"` // seconds it chases before it is gone
}

type mewHeadbuttCfg struct {
	WaveCfg // the ride itself; landing_damage is taken when the knocked foe stops sliding
	// Zen Headbutt is a pink wave first (after summon_duration): it runs wave_length forward at wave_speed, wave_width wide, and the foes it touches take wave_damage
	// and float float_height up for float_duration seconds. Only if it caught somebody does Mew rise to dive_height (rise_duration), dive (dive_duration) to dive_gap short
	// of the floating foe, and charge on along the wave's way: that charge is the ride the rest of these numbers describe.
	WaveLength    float64 `json:"wave_length"`
	WaveWidth     float64 `json:"wave_width"`
	WaveSpeed     float64 `json:"wave_speed"`
	WaveDamage    int     `json:"wave_damage"`
	FloatHeight   float64 `json:"float_height"`
	FloatDuration float64 `json:"float_duration"`
	RiseDuration  float64 `json:"rise_duration"`
	DiveHeight    float64 `json:"dive_height"`
	DiveDuration  float64 `json:"dive_duration"`
	DiveGap       float64 `json:"dive_gap"`
	DiveBack      float64 `json:"dive_back"`         // the rise also backs off along the lane, to this far from the floating foe (0 = straight up)
	ReturnSpeed   float64 `json:"wave_return_speed"` // how fast the wave comes back (0 = wave_speed)
	KickScale     float64 `json:"kick_scale"`        // how big the burst where a foe is thrown is drawn (the page only; 0 = none)
	PullDistance  float64 `json:"pull_distance"`     // the wave turns back at its end and drags the floating foes to this far ahead of Mew
	Orbs          int     `json:"orbs"`              // pink orbs dropped along the way, the first as it sets off and the last at the end
	KickDistance  float64 `json:"kick_distance"`     // how far the foe slides when the ride ends
	KickDuration  float64 `json:"kick_duration"`     // and how long that takes
}

// stepMew runs the three skills and reports whether Mew is rooted this tick (calling up or riding Zen Headbutt).
func (g *Game) stepMew(i int, in Input, dt float64) ([]Event, bool) {
	var events []Event
	p := &g.P[i]
	for _, t := range []*float64{&p.MwCD, &p.PhCD, &p.WaveCD} {
		if *t > 0 {
			if *t -= dt; *t < 1e-9 {
				*t = 0
			}
		}
	}
	press := in.Skill && !p.MwHeld
	p.MwHeld = in.Skill
	if p.Held {
		g.dropMew(i)
		return events, false
	}

	hover := g.cfg.Mew.FlyHigh
	if !p.airborne() && !p.JpFly && p.ZenPhase == 0 && p.Z < hover { // back up after it has been brought down (like Rowlet)
		p.Z = math.Min(p.Z+hover/flyRiseTime*dt, hover)
	}
	free := !p.airborne() && !p.JpFly // not in a throw, not falling

	hb := g.cfg.Mew.Headbutt
	if press && p.MwCD == 0 && p.ZenPhase == 0 && !p.surfing() && free {
		events = append(events, g.teleport(i, in)...)
	}
	if ph := g.cfg.Mew.Photon; in.Photon && p.PhCD == 0 && p.ZenPhase == 0 && !p.surfing() && free {
		p.PhCD = ph.Cooldown
		// Always at the nearest foe: the stick and any aimed direction are ignored.
		o := &g.P[g.nearestFoe(i)]
		ux, uy := unit(o.X-p.X, o.Y-p.Y)
		if ux == 0 && uy == 0 {
			ux, uy = unit(float64(p.FX), float64(p.FY))
		}
		r := g.radius(i) + ph.Radius
		g.Balls = append(g.Balls, Ball{K: ballPhoton, Owner: i, HP: ph.HP, DX: ux, DY: uy,
			X: math.Min(math.Max(p.X+ux*r, 0), g.court.Length), Y: math.Min(math.Max(p.Y+uy*r, 0), g.court.Width)})
		events = append(events, Event{T: "mwshot", S: i, X: p.X, Y: p.Y, DX: ux, DY: uy})
	}
	if in.Headbutt && p.ZenPhase == 0 && !p.surfing() && p.WaveCD == 0 && free {
		p.WaveCD, p.ZenPhase, p.ZenT = hb.Cooldown, zenSummon, hb.SummonDuration
		// Always at the nearest foe: the stick is ignored.
		o := &g.P[g.nearestFoe(i)]
		if p.SurfX, p.SurfY = unit(o.X-p.X, o.Y-p.Y); p.SurfX == 0 && p.SurfY == 0 {
			p.SurfX = float64(p.FX)
		}
		p.ZenX, p.ZenY, p.ZenCaught = p.X, p.Y, 0
	}

	rooted := p.ZenPhase != 0 || p.surfing() // through the tick the ride ends in, free from the next
	if p.ZenPhase != 0 {
		events = append(events, g.stepZen(i, dt)...)
		return events, rooted // the ride it may have just started runs from the next tick
	}
	if p.SurfT > 0 {
		if p.SurfT -= dt; p.SurfT < 1e-9 {
			p.SurfT = 0
		}
	} else if p.SurfLeft > 0 {
		step := math.Min(hb.Speed*dt, p.SurfLeft)
		events = append(events, g.surf(i, step)...)
		was := p.MwRun
		p.MwRun += step // counted here: a wall cuts SurfLeft to 0, which must not drop the rest of the orbs at once
		// The kick burst that throws the foe at the end also fires where the charge starts and halfway along it,
		// on whoever it is carrying: a 500 charge bursts at 0, 250 and (the throw) 500.
		for _, at := range []float64{0, hb.Distance / 2} {
			if p.MwFx < 2 && was <= at && p.MwRun >= at {
				p.MwFx++
				for v := range g.P {
					if f := &g.P[v]; f.SurfBy == i+1 {
						events = append(events, Event{T: "mwkick", S: i, X: f.X, Y: f.Y, Z: f.Z, R: 1, DX: p.SurfX, DY: p.SurfY}) // R: the burst scale, fixed at 1 for the first two
					}
				}
			}
		}
		due := min(hb.Orbs, int(p.MwRun/hb.Distance*float64(hb.Orbs-1)+1e-6)+1)
		for p.MwOrbN < due {
			side := hb.Width / 2
			if p.MwOrbN%2 == 1 {
				side = -side
			}
			p.MwOrbN++
			g.Balls = append(g.Balls, g.scatteredOrb(i, p.X, p.Y, p.X+p.SurfY*side, p.Y-p.SurfX*side))
		}
	}
	if p.MwRide && !p.surfing() {
		events = append(events, g.endHeadbutt(i)...)
	}
	return events, rooted
}

// Zen Headbutt before its charge (Player.ZenPhase). The wave runs on its own (Player.ZenWave) while Mew may already be going up.
const (
	zenSummon = 1 + iota // gathering, the lane shown
	zenWave              // on the ground, the wave out and nobody caught on the way out
	zenRise              // going up in the pink ball, and waiting up there until the wave is home
	zenDive              // coming down on the floating foe
)

// Player.ZenWave.
const (
	zenOut  = 1 + iota // running forward
	zenBack            // coming back, dragging what it caught
)

// returnSpeed is how fast the wave comes back.
func (c mewHeadbuttCfg) returnSpeed() float64 {
	if c.ReturnSpeed > 0 {
		return c.ReturnSpeed
	}
	return c.WaveSpeed
}

// stepZenWave moves the wave one tick: out to wave_length, then back to pull_distance.
func (g *Game) stepZenWave(i int, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	hb := g.cfg.Mew.Headbutt
	from := p.ZenFront
	switch p.ZenWave {
	case zenOut:
		p.ZenFront = math.Min(from+hb.WaveSpeed*dt, hb.WaveLength)
		events = g.zenSweep(i, math.Inf(-1), p.ZenFront)
		g.hurtZenClones(i, from, p.ZenFront)
		if p.ZenFront >= hb.WaveLength {
			p.ZenWave = zenBack
		}
	case zenBack:
		pull := math.Min(hb.PullDistance, hb.WaveLength)
		p.ZenFront = math.Max(from-hb.returnSpeed()*dt, pull)
		events = g.zenSweep(i, p.ZenFront, hb.WaveLength) // whoever stepped into it since
		g.zenPull(i, from, p.ZenFront, pull, hb.returnSpeed()*dt)
		if p.ZenFront <= pull {
			p.ZenWave = 0
		}
	}
	return events
}

// stepZen runs one tick of what comes before the charge: the wave, and only if it caught somebody on its way out, the rise and the dive.
func (g *Game) stepZen(i int, dt float64) []Event {
	var events []Event
	p := &g.P[i]
	hb := g.cfg.Mew.Headbutt
	p.ZenT -= dt
	over := p.ZenT < 1e-9
	for _, j := range g.foes(i) { // what the wave floated stays up until the charge takes it; if Mew is interrupted it just falls
		if f := &g.P[j]; p.ZenCaught&(1<<j) != 0 && f.Juggle {
			f.JuggleT = math.Max(f.JuggleT, 2*dt)
		}
	}
	outbound := p.ZenWave == zenOut
	events = append(events, g.stepZenWave(i, dt)...)
	switch p.ZenPhase {
	case zenSummon:
		if over {
			p.ZenPhase, p.ZenWave, p.ZenFront = zenWave, zenOut, 0
			events = append(events, Event{T: "mwwave", S: i, X: p.ZenX, Y: p.ZenY, DX: p.SurfX, DY: p.SurfY})
		}
	case zenWave:
		switch {
		case outbound && p.ZenCaught != 0: // caught on the way out: up at once
			p.ZenPhase, p.ZenT = zenRise, hb.RiseDuration
			p.ZenFromX, p.ZenFromY = p.X, p.Y
		case p.ZenWave == 0: // nothing on the way out: nothing follows, whatever the way back caught
			p.ZenPhase, p.ZenT = 0, 0
		}
	case zenRise:
		p.Z = g.cfg.Mew.FlyHigh + (hb.DiveHeight-g.cfg.Mew.FlyHigh)*math.Min(1-p.ZenT/hb.RiseDuration, 1)
		if hb.DiveBack > 0 { // up and away: the foe ends at pull_distance, so the spot is known while the wave is still out
			s := math.Min(1-p.ZenT/hb.RiseDuration, 1)
			a := math.Min(hb.PullDistance, hb.WaveLength) - hb.DiveBack
			x := math.Min(math.Max(p.ZenX+p.SurfX*a, 0), g.court.Length)
			y := math.Min(math.Max(p.ZenY+p.SurfY*a, 0), g.court.Width)
			p.X, p.Y = p.ZenFromX+(x-p.ZenFromX)*s, p.ZenFromY+(y-p.ZenFromY)*s
		}
		if over && p.ZenWave == 0 { // the wave has brought the foe to its spot
			p.ZenPhase, p.ZenT = zenDive, hb.DiveDuration
			p.ZenFromX, p.ZenFromY = p.X, p.Y
			p.ZenToX, p.ZenToY = g.zenLanding(i)
		}
	case zenDive:
		s := math.Min(1-p.ZenT/hb.DiveDuration, 1)
		p.X, p.Y = p.ZenFromX+(p.ZenToX-p.ZenFromX)*s, p.ZenFromY+(p.ZenToY-p.ZenFromY)*s
		p.Z = g.cfg.Mew.FlyHigh + (hb.DiveHeight-g.cfg.Mew.FlyHigh)*(1-s*s) // it falls faster and faster
		if over {
			p.ZenPhase, p.ZenT, p.Z = 0, 0, g.cfg.Mew.FlyHigh
			p.SurfT, p.SurfLeft = 0, hb.Distance
			p.MwRide, p.MwRun, p.MwOrbN, p.MwFx = true, 0, 0, 0
			events = append(events, Event{T: "surf", S: i, X: p.X, Y: p.Y, R: hb.Width, DX: p.SurfX, DY: p.SurfY},
				Event{T: "mwland", S: i, X: p.X, Y: p.Y})
		}
	}
	return events
}

// zenPull drags the floating foes back with the returning front (now at `to`, last tick at `from`) to `pull` ahead of the cast, onto the middle of the lane.
func (g *Game) zenPull(i int, from, to, pull, step float64) {
	p := &g.P[i]
	ux, uy := p.SurfX, p.SurfY
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if p.ZenCaught&(1<<j) == 0 || !f.Juggle {
			continue
		}
		dx, dy := f.X-p.ZenX, f.Y-p.ZenY
		along, across := dx*ux+dy*uy, dx*-uy+dy*ux
		switch {
		case to <= pull: // the wave is home: everyone is at the spot
			along, across = pull, 0
		case along < pull:
			along = math.Min(along+step, pull)
		case along > to: // the front has reached it: it goes along
			along, across = to, across*(to-pull)/math.Max(from-pull, 1e-9)
		}
		f.X = math.Min(math.Max(p.ZenX+ux*along-uy*across, 0), g.court.Length)
		f.Y = math.Min(math.Max(p.ZenY+uy*along+ux*across, 0), g.court.Width)
	}
}

// zenSweep catches the foes on the lane between `lo` and `hi` along it: each foe once.
func (g *Game) zenSweep(i int, lo, hi float64) []Event {
	var events []Event
	p := &g.P[i]
	hb := g.cfg.Mew.Headbutt
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if p.ZenCaught&(1<<j) != 0 || f.Held || f.Twirl != twirlNone || !hb.Reach.hits(f) {
			continue
		}
		rf := g.radius(j)
		if along, ok := g.zenBand(i, f.X, f.Y, rf); !ok || along > hi+rf || along < lo-rf {
			continue
		}
		p.ZenCaught |= 1 << j
		g.hit(f, hb.WaveDamage)
		if !g.gatheringBall(f) { // a gathering ultimate past its ring is only hurt
			g.launch(f, hb.FloatHeight, hb.FloatDuration)
		}
		events = append(events, Event{T: "surfhit", X: f.X, Y: f.Y, S: i})
	}
	return events
}

// zenBand is whether a circle is on the wave's lane, and how far along it.
func (g *Game) zenBand(i int, x, y, r float64) (along float64, ok bool) {
	p := &g.P[i]
	hb := g.cfg.Mew.Headbutt
	dx, dy := x-p.ZenX, y-p.ZenY
	along = dx*p.SurfX + dy*p.SurfY
	return along, math.Abs(dx*-p.SurfY+dy*p.SurfX) <= hb.WaveWidth/2+r && along >= -r && along <= hb.WaveLength+r
}

// hurtZenClones wears down clones and solids as the outgoing front (from `from` to `to`) reaches them, once.
func (g *Game) hurtZenClones(i int, from, to float64) {
	hb := g.cfg.Mew.Headbutt
	g.hurtClones(i, hb.Reach, hb.WaveDamage, func(x, y, r float64) bool {
		along, ok := g.zenBand(i, x, y, r)
		return ok && along+r > from && along+r <= to
	})
}

// zenLanding is where the dive comes down: on the lane, dive_gap short of the nearest foe the wave caught.
func (g *Game) zenLanding(i int) (float64, float64) {
	p := &g.P[i]
	hb := g.cfg.Mew.Headbutt
	near := math.Inf(1)
	for j := range g.P {
		if p.ZenCaught&(1<<j) != 0 && g.P[j].HP > 0 {
			near = math.Min(near, (g.P[j].X-p.ZenX)*p.SurfX+(g.P[j].Y-p.ZenY)*p.SurfY)
		}
	}
	if math.IsInf(near, 1) {
		near = 0
	}
	a := math.Max(near-hb.DiveGap, 0)
	return math.Min(math.Max(p.ZenX+p.SurfX*a, 0), g.court.Length), math.Min(math.Max(p.ZenY+p.SurfY*a, 0), g.court.Width)
}

// dropMew cuts Zen Headbutt short (stunned, frozen, held): dropSurf lets go of what it carries, and nobody is thrown.
func (g *Game) dropMew(i int) {
	p := &g.P[i]
	if p.ZenPhase != 0 {
		p.ZenPhase, p.ZenT, p.ZenWave = 0, 0, 0
		if p.Z > 0 && !p.Held { // it falls from where it is (stepArcs)
			p.JpFly, p.VZ, p.JpG = true, 0, 0
		}
	}
	if p.MwRide {
		p.MwRide = false
		g.dropSurf(i)
	}
}

// markedFoe is the nearest foe carrying slot i's mark, or -1.
func (g *Game) markedFoe(i int) int {
	p := &g.P[i]
	best, bd := -1, math.Inf(1)
	for _, j := range g.foes(i) {
		f := &g.P[j]
		if d := math.Hypot(f.X-p.X, f.Y-p.Y); f.PsyT > 0 && f.PsyBy == i+1 && f.HP > 0 && d < bd {
			best, bd = j, d
		}
	}
	return best
}

func (g *Game) teleport(i int, in Input) []Event {
	p := &g.P[i]
	tp := g.cfg.Mew.Teleport
	p.MwCD = tp.Cooldown
	x0, y0 := p.X, p.Y
	j := g.markedFoe(i)
	var x, y float64
	if j >= 0 { // to the marked foe's side, on the side Mew comes from
		f := &g.P[j]
		ux, uy := unit(p.X-f.X, p.Y-f.Y)
		if ux == 0 && uy == 0 {
			ux = -float64(p.FX)
		}
		d := g.radius(i) + g.radius(j)
		x, y = f.X+ux*d, f.Y+uy*d
	} else {
		var ux, uy float64
		if in.DX != 0 || in.DY != 0 {
			ux, uy = unit(p.AimX, p.AimY) // the stick's exact direction (Step put the 8-way one there if there is no joystick)
		} else {
			ux, uy = unit(float64(p.FX), float64(p.FY))
		}
		x, y = p.X+ux*tp.Distance, p.Y+uy*tp.Distance
	}
	p.X, p.Y = math.Min(math.Max(x, 0), g.court.Length), math.Min(math.Max(y, 0), g.court.Width)
	events := []Event{{T: "mwtp", S: i, X: p.X, Y: p.Y, DX: x0, DY: y0}} // DX, DY: the spot it left
	prey := j
	if prey < 0 {
		prey = g.nearestFoe(i)
	}
	for n := range g.Balls { // the black orbs lying about take off, each after its own delay; they stay orbs (mew.orb's numbers)
		if b := &g.Balls[n]; b.K == ballOrb && b.Black && b.Owner == i && b.Phase == orbLying && b.HP > 0 {
			b.Phase, b.Prey, b.Life = orbRecall, prey+1, g.cfg.Mew.Orb.RecallDuration
			b.Delay, b.DX, b.DY = tp.MinDelay+g.rng.Float64()*(tp.MaxDelay-tp.MinDelay), 0, 0
		}
	}
	if j < 0 {
		return events
	}
	if f := &g.P[j]; !g.gatheringBall(f) { // a gathering ultimate past its ring stays put
		g.launchAir(f, tp.LaunchHeight, tp.LaunchDuration, tp.FreeInAir)
	}
	near := g.radius(i) + tp.Radius // not inside the body
	for n := 0; n < tp.Balls; n++ {
		a := g.rng.Float64() * 2 * math.Pi
		d := near + g.rng.Float64()*math.Max(tp.Scatter-near, 0)
		g.Balls = append(g.Balls, Ball{
			K: ballShade, Owner: i, Wait: true, HP: tp.HP, Prey: j + 1,
			X:     math.Min(math.Max(p.X+math.Cos(a)*d, 0), g.court.Length),
			Y:     math.Min(math.Max(p.Y+math.Sin(a)*d, 0), g.court.Width),
			Delay: tp.MinDelay + g.rng.Float64()*(tp.MaxDelay-tp.MinDelay),
		})
	}
	return events
}

// lyingOrb is a pink orb of slot i lying at (x, y).
func (g *Game) lyingOrb(i int, x, y float64) Ball {
	o := g.cfg.Mew.Orb
	return Ball{K: ballOrb, Owner: i, Phase: orbLying, X: x, Y: y, HP: o.HP, Life: o.Duration}
}

// scatteredOrb is a pink orb of slot i flying from (x, y) to come down at (tx, ty), kept inside the court.
func (g *Game) scatteredOrb(i int, x, y, tx, ty float64) Ball {
	tx, ty = math.Min(math.Max(tx, 0), g.court.Length), math.Min(math.Max(ty, 0), g.court.Width)
	o := g.lyingOrb(i, x, y)
	o.Phase, o.Delay, o.BaseX, o.BaseY = orbScatter, orbScatterTime, (tx-x)/orbScatterTime, (ty-y)/orbScatterTime
	return o
}

// endHeadbutt throws away what the ride carries; if it threw anyone, Mew's orbs fly after them.
func (g *Game) endHeadbutt(i int) []Event {
	var events []Event
	p := &g.P[i]
	hb := g.cfg.Mew.Headbutt
	p.MwRide = false
	var thrown []int
	for v := range g.P {
		f := &g.P[v]
		if f.SurfBy != i+1 {
			continue
		}
		f.SurfBy, f.SurfOff, f.SurfIn, f.Held, f.Z, f.VZ = 0, 0, 0, false, 0, 0 // set down: it is knocked along the ground
		if g.gatheringBall(f) {                                                 // a gathering ultimate past its ring goes on
			continue
		}
		f.Held, f.SlideT, f.SlideDmg = true, hb.KickDuration, hb.LandingDamage
		f.SlideVX, f.SlideVY = p.SurfX*hb.KickDistance/hb.KickDuration, p.SurfY*hb.KickDistance/hb.KickDuration
		thrown = append(thrown, v)
		events = append(events, Event{T: "mwkick", S: i, X: f.X, Y: f.Y, Z: f.Z, R: hb.KickScale, DX: p.SurfX, DY: p.SurfY})
	}
	if len(thrown) == 0 {
		return events
	}
	for n := range g.Balls {
		b := &g.Balls[n]
		if b.K != ballOrb || b.Black || b.Owner != i || b.HP <= 0 {
			continue
		}
		best, bd := thrown[0], math.Inf(1)
		for _, v := range thrown {
			if d := math.Hypot(g.P[v].X-b.X, g.P[v].Y-b.Y); d < bd {
				best, bd = v, d
			}
		}
		// they take off when the throw is over, so the foe is on its feet and can step out of the way
		b.Phase, b.Prey, b.Life, b.Delay, b.DX, b.DY, b.Z = orbRecall, best+1, g.cfg.Mew.Orb.RecallDuration, hb.KickDuration, 0, 0, 0
	}
	return append(events, Event{T: "mwrecall", S: i, X: p.X, Y: p.Y})
}

// stepSlides moves the foes Zen Headbutt knocked away; each takes its damage where it stops.
func (g *Game) stepSlides(dt float64) {
	for i := range g.P {
		p := &g.P[i]
		if p.SlideT <= 0 {
			continue
		}
		step := math.Min(dt, p.SlideT)
		p.X = math.Min(math.Max(p.X+p.SlideVX*step, 0), g.court.Length)
		p.Y = math.Min(math.Max(p.Y+p.SlideVY*step, 0), g.court.Width)
		p.Held = true
		if p.SlideT -= step; p.SlideT < 1e-9 {
			p.SlideT, p.Held = 0, false
			g.hit(p, p.SlideDmg)
		}
	}
}

// stepMewBall moves one of Mew's projectiles by a tick and reports whether it stays in play. Balls it gives birth to go into born.
func (g *Game) stepMewBall(b *Ball, dt float64, born *[]Ball) ([]Event, bool) {
	if b.HP <= 0 {
		return nil, false
	}
	switch b.K {
	case ballPhoton:
		return g.stepPhoton(b, dt, born)
	case ballShade:
		return g.stepShade(b, dt)
	}
	return g.stepOrb(b, dt)
}

func (g *Game) inCourt(x, y float64) bool {
	return x > 0 && x < g.court.Length && y > 0 && y < g.court.Width
}

func (g *Game) stepPhoton(b *Ball, dt float64, born *[]Ball) ([]Event, bool) {
	ph := g.cfg.Mew.Photon
	x0, y0 := b.X, b.Y
	b.X += b.DX * ph.Speed * dt
	b.Y += b.DY * ph.Speed * dt
	foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
		return ph.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= ph.Radius+rad
	})
	if !ok {
		return nil, g.inCourt(b.X, b.Y)
	}
	x, y := closestOnSegment(foe.X, foe.Y, x0, y0, b.X, b.Y)
	g.hit(foe, ph.Damage)
	foe.PsyT, foe.PsyBy = ph.MarkDuration, b.Owner+1
	for _, j := range g.foes(b.Owner) {
		if f := &g.P[j]; ph.Reach.hits(f) && math.Hypot(f.X-x, f.Y-y) <= ph.ExplosionRadius+g.radius(j) {
			g.hit(f, ph.ExplosionDamage)
		}
	}
	g.hurtClones(b.Owner, ph.Reach, ph.ExplosionDamage, circle(x, y, ph.ExplosionRadius))
	turn := g.rng.Float64() * 2 * math.Pi
	total, black := ph.Orbs+ph.BlackOrbs, 0
	for n := 0; n < total; n++ { // evenly round the burst, each a different way out, the two colours mixed
		a := turn + 2*math.Pi*float64(n)/float64(total)
		d := ph.OrbDistance * (0.5 + 0.5*g.rng.Float64())
		o := g.scatteredOrb(b.Owner, x, y, x+math.Cos(a)*d, y+math.Sin(a)*d)
		if (n+1)*ph.BlackOrbs/total > black {
			black++
			o.Black = true
		}
		*born = append(*born, o)
	}
	return []Event{{T: "mwpop", S: b.Owner, X: x, Y: y, R: ph.ExplosionRadius}}, false
}

// stepShade is a black ball: like a Razor Leaf it hangs where it came out until its delay is up, then flies straight at where the marked foe is then.
func (g *Game) stepShade(b *Ball, dt float64) ([]Event, bool) {
	tp := g.cfg.Mew.Teleport
	if b.Wait {
		if b.Delay -= dt; b.Delay > 1e-9 {
			return nil, true
		}
		foe := g.foeNearTo(b.Owner, b.X, b.Y)
		if j := b.Prey - 1; j >= 0 && g.P[j].HP > 0 {
			foe = &g.P[j]
		}
		ux, uy := unit(foe.X-b.X, foe.Y-b.Y)
		if ux == 0 && uy == 0 {
			ux = float64(g.P[b.Owner].FX)
		}
		b.DX, b.DY, b.Wait = ux, uy, false
		return nil, true
	}
	x0, y0 := b.X, b.Y
	b.X += b.DX * tp.Speed * dt
	b.Y += b.DY * tp.Speed * dt
	if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
		return tp.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= tp.Radius+rad
	}); ok {
		g.hit(foe, tp.Damage)
		return []Event{{T: "mwhit", S: b.Owner, X: foe.X, Y: foe.Y, Z: foe.Z, K: 1}}, false
	}
	return nil, g.inCourt(b.X, b.Y)
}

func (g *Game) stepOrb(b *Ball, dt float64) ([]Event, bool) {
	o := g.cfg.Mew.Orb
	switch b.Phase {
	case orbScatter:
		step := math.Min(dt, b.Delay)
		b.X = math.Min(math.Max(b.X+b.BaseX*step, 0), g.court.Length)
		b.Y = math.Min(math.Max(b.Y+b.BaseY*step, 0), g.court.Width)
		b.Delay -= step
		s := 1 - b.Delay/orbScatterTime
		b.Z = 4 * orbScatterTop * s * (1 - s)
		if b.Delay < 1e-9 {
			b.Phase, b.Delay, b.Z = orbLying, 0, 0
		}
		return nil, true
	case orbLying:
		b.Life -= dt
		return nil, b.Life > 1e-9
	}
	if b.Delay > 0 { // waiting for the throw to end
		if b.Delay -= dt; b.Delay > 1e-9 {
			return nil, true
		}
		b.Delay = 0
		f := &g.P[b.Prey-1]
		if b.DX, b.DY = unit(f.X-b.X, f.Y-b.Y); b.DX == 0 && b.DY == 0 {
			b.DX = float64(g.P[b.Owner].FX)
		}
		return nil, true
	}
	if b.Life -= dt; b.Life <= 1e-9 || !g.inCourt(b.X, b.Y) {
		return nil, false
	}
	x0, y0 := b.X, b.Y
	b.X, b.Y = x0+b.DX*o.Speed*dt, y0+b.DY*o.Speed*dt
	if foe, ok := g.touchedFoe(b.Owner, func(v *Player, rad float64) bool {
		return o.Reach.hits(v) && segDist(v.X, v.Y, x0, y0, b.X, b.Y) <= o.Radius+rad
	}); ok {
		g.hit(foe, o.Damage)
		return []Event{{T: "mwhit", S: b.Owner, X: foe.X, Y: foe.Y, Z: foe.Z}}, false
	}
	return nil, true
}

// validateMew checks the numbers of Mew's skills.
func (c Config) validateMew() error {
	tp, ph, o, hb := c.Mew.Teleport, c.Mew.Photon, c.Mew.Orb, c.Mew.Headbutt
	for name, v := range map[string]float64{
		"teleport.distance": tp.Distance, "teleport.speed": tp.Speed, "teleport.radius": tp.Radius, "teleport.hp": float64(tp.HP),
		"photon_geyser.speed": ph.Speed, "photon_geyser.radius": ph.Radius, "photon_geyser.scale": ph.Scale, "photon_geyser.hp": float64(ph.HP), "photon_geyser.mark_duration": ph.MarkDuration,
		"orb.radius": o.Radius, "orb.hp": float64(o.HP), "orb.duration": o.Duration, "orb.speed": o.Speed, "orb.recall_duration": o.RecallDuration,
		"zen_headbutt.speed": hb.Speed, "zen_headbutt.distance": hb.Distance, "zen_headbutt.width": hb.Width, "zen_headbutt.carry_interval": hb.CarryInterval,
		"zen_headbutt.kick_duration": hb.KickDuration,
		"zen_headbutt.wave_length":   hb.WaveLength, "zen_headbutt.wave_width": hb.WaveWidth, "zen_headbutt.wave_speed": hb.WaveSpeed,
		"zen_headbutt.float_height": hb.FloatHeight, "zen_headbutt.float_duration": hb.FloatDuration, "zen_headbutt.rise_duration": hb.RiseDuration,
		"zen_headbutt.dive_height": hb.DiveHeight, "zen_headbutt.dive_duration": hb.DiveDuration,
	} {
		if v <= 0 {
			return fmt.Errorf("mew.%s must be above 0, got %v", name, v)
		}
	}
	for name, v := range map[string]float64{
		"teleport.cooldown": tp.Cooldown, "teleport.balls": float64(tp.Balls), "teleport.scatter_radius": tp.Scatter, "teleport.min_delay": tp.MinDelay,
		"teleport.damage": float64(tp.Damage), "teleport.mass": tp.Mass, "photon_geyser.cooldown": ph.Cooldown, "photon_geyser.damage": float64(ph.Damage),
		"photon_geyser.mass": ph.Mass, "photon_geyser.explosion_radius": ph.ExplosionRadius, "photon_geyser.explosion_damage": float64(ph.ExplosionDamage),
		"photon_geyser.orbs": float64(ph.Orbs), "photon_geyser.black_orbs": float64(ph.BlackOrbs),
		"teleport.launch_height": tp.LaunchHeight, "teleport.launch_duration": tp.LaunchDuration, "photon_geyser.orb_distance": ph.OrbDistance, "photon_geyser.warning_radius": ph.WarningRadius, "orb.damage": float64(o.Damage), "orb.mass": o.Mass,
		"zen_headbutt.cooldown": hb.Cooldown, "zen_headbutt.summon_duration": hb.SummonDuration, "zen_headbutt.damage": float64(hb.Damage),
		"zen_headbutt.lift_height": hb.LiftHeight, "zen_headbutt.carry_damage": float64(hb.CarryDamage), "zen_headbutt.landing_damage": float64(hb.LandingDamage),
		"zen_headbutt.kick_distance": hb.KickDistance, "zen_headbutt.wave_damage": float64(hb.WaveDamage), "zen_headbutt.dive_gap": hb.DiveGap, "zen_headbutt.dive_back": hb.DiveBack, "zen_headbutt.pull_distance": hb.PullDistance, "zen_headbutt.wave_return_speed": hb.ReturnSpeed, "zen_headbutt.kick_scale": hb.KickScale, "zen_headbutt.orbs": float64(hb.Orbs),
	} {
		if v < 0 {
			return fmt.Errorf("mew.%s must not be negative, got %v", name, v)
		}
	}
	if tp.MaxDelay < tp.MinDelay {
		return fmt.Errorf("mew.teleport.max_delay must not be below min_delay")
	}
	if tp.Balls > 50 || ph.Orbs > 50 || ph.BlackOrbs > 50 || hb.Orbs > 50 {
		return fmt.Errorf("mew.teleport.balls, mew.photon_geyser.orbs, mew.photon_geyser.black_orbs and mew.zen_headbutt.orbs must be at most 50")
	}
	return nil
}
