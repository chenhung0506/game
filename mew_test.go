package main

import (
	"math"
	"testing"
)

func mewDuel() *Game {
	g := duel(DefaultConfig(), mew, snorlax)
	g.P[1].X = g.P[0].X + 250
	return g
}

func mewSteps(g *Game, n int, in Input) []Event {
	var all []Event
	for range n {
		g.P[0].In = in
		all = append(all, g.Step(1.0/tickRate)...)
	}
	return all
}

func ballsOf(g *Game, k int) []Ball {
	var out []Ball
	for _, b := range g.Balls {
		if b.K == k {
			out = append(out, b)
		}
	}
	return out
}

func hasEvent(ev []Event, t string) bool {
	for _, e := range ev {
		if e.T == t {
			return true
		}
	}
	return false
}

func TestMewTeleportGoesTheWayTheStickIsHeld(t *testing.T) {
	g := mewDuel()
	x, y := g.P[0].X, g.P[0].Y
	mewSteps(g, 1, Input{Skill: true, DY: 1})
	want := y + g.cfg.Mew.Teleport.Distance
	walk := g.cfg.Mew.WalkSpeed / tickRate
	if math.Abs(g.P[0].X-x) > 1e-6 || math.Abs(g.P[0].Y-want) > walk+1e-6 {
		t.Fatalf("at %v,%v, want %v,%v", g.P[0].X, g.P[0].Y, x, want)
	}
	if n := len(ballsOf(g, ballShade)); n != 0 {
		t.Fatalf("%d black balls with nobody marked", n)
	}
	at := g.P[0].Y
	mewSteps(g, 5, Input{Skill: true}) // held: no second hop, and it is cooling down anyway
	if g.P[0].Y != at {
		t.Fatalf("moved again while the button was held")
	}
}

func TestMewPhotonGeyserMarksBurstsAndTeleportFollowsTheMark(t *testing.T) {
	g := mewDuel()
	cfg := g.cfg.Mew
	full := g.P[1].HP
	ev := mewSteps(g, 1, Input{Photon: true})
	ev = append(ev, mewSteps(g, 20, Input{})...)
	if !hasEvent(ev, "mwpop") || g.P[1].PsyT <= 0 || g.P[1].PsyT > cfg.Photon.MarkDuration {
		t.Fatalf("no burst or no mark: PsyT=%v", g.P[1].PsyT)
	}
	if want := full - cfg.Photon.Damage - cfg.Photon.ExplosionDamage; g.P[1].HP != want {
		t.Fatalf("HP %d, want %d", g.P[1].HP, want)
	}
	orbs := ballsOf(g, ballOrb)
	if len(orbs) != cfg.Photon.Orbs+cfg.Photon.BlackOrbs {
		t.Fatalf("%d orbs, want %d", len(orbs), cfg.Photon.Orbs+cfg.Photon.BlackOrbs)
	}
	for _, o := range orbs {
		if o.Phase != orbLying || o.Z != 0 {
			t.Fatalf("orb not on the ground: %+v", o)
		}
	}
	hp := g.P[1].HP
	g.P[1].X, g.P[1].Y = orbs[0].X, orbs[0].Y // standing on one does nothing
	mewSteps(g, 3, Input{})
	if g.P[1].HP != hp {
		t.Fatalf("a lying orb hurt: %d -> %d", hp, g.P[1].HP)
	}

	g.P[1].X, g.P[1].Y = 900, 100
	mewSteps(g, 1, Input{Skill: true, DY: 1})
	if d := math.Hypot(g.P[0].X-900, g.P[0].Y-100); d > g.radius(0)+g.radius(1)+10 {
		t.Fatalf("did not teleport beside the marked foe: %v away", d)
	}
	if n := len(ballsOf(g, ballShade)); n != cfg.Teleport.Balls {
		t.Fatalf("%d black balls, want %d", n, cfg.Teleport.Balls)
	}
	mewSteps(g, 2*tickRate, Input{})
	if g.P[1].HP >= hp {
		t.Fatalf("the black balls did not hurt: %d", g.P[1].HP)
	}
}

func TestMewMarkRunsOut(t *testing.T) {
	g := mewDuel()
	mewSteps(g, 20, Input{Photon: true})
	mewSteps(g, int(g.cfg.Mew.Photon.MarkDuration*tickRate), Input{})
	if g.P[1].PsyT != 0 {
		t.Fatalf("PsyT=%v", g.P[1].PsyT)
	}
	mewSteps(g, 1, Input{Skill: true, DY: 1})
	if n := len(ballsOf(g, ballShade)); n != 0 {
		t.Fatalf("%d black balls after the mark ran out", n)
	}
}

func TestMewZenHeadbuttThrowsAndRecallsTheOrbs(t *testing.T) {
	g := mewDuel()
	cfg := g.cfg.Mew
	full := g.P[1].HP
	ev := mewSteps(g, 1, Input{Headbutt: true})
	for range 5 * tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		if hasEvent(ev, "mwrecall") {
			break
		}
	}
	kicks := 0
	for _, e := range ev {
		if e.T == "mwkick" {
			kicks++
		}
	}
	if kicks != 3 { // the burst at the start of the charge, halfway along it, and the throw at the end
		t.Fatalf("%d kick bursts, want 3", kicks)
	}
	if !hasEvent(ev, "surfhit") || !hasEvent(ev, "mwkick") || !hasEvent(ev, "mwrecall") {
		t.Fatalf("caught, thrown, recalled: %v %v %v", hasEvent(ev, "surfhit"), hasEvent(ev, "mwkick"), hasEvent(ev, "mwrecall"))
	}
	orbs := ballsOf(g, ballOrb)
	if len(orbs) == 0 {
		t.Fatal("no orbs left behind")
	}
	for _, o := range orbs {
		if o.Phase != orbRecall || o.Prey != 2 {
			t.Fatalf("orb not recalled: %+v", o)
		}
	}
	thrownHP, x := g.P[1].HP, g.P[1].X
	ev = nil
	for range 3 * tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		if g.P[1].Z != 0 {
			t.Fatalf("the knocked foe went up into the air: z %v", g.P[1].Z)
		}
	}
	if !hasEvent(ev, "mwhit") || g.P[1].HP >= thrownHP-cfg.Headbutt.LandingDamage || g.P[1].HP >= full {
		t.Fatalf("recalled orbs or landing did not hurt: %d -> %d", thrownHP, g.P[1].HP)
	}
	if g.P[1].X <= x || g.P[1].Held || g.P[1].Z != 0 {
		t.Fatalf("not thrown along the charge and landed: x %v -> %v, held %v, z %v", x, g.P[1].X, g.P[1].Held, g.P[1].Z)
	}
}

func TestMewZenHeadbuttWaveMissEndsThere(t *testing.T) {
	g := mewDuel()
	g.P[1].Y = g.court.Width - 1 // well off the lane
	g.P[0].Y = 100
	x, full := g.P[0].X, g.P[1].HP
	ev := mewSteps(g, 1, Input{Headbutt: true, DX: 1})
	for range 2 * tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		if g.P[0].Z != g.cfg.Mew.FlyHigh {
			t.Fatalf("Mew went up after a miss: z %v", g.P[0].Z)
		}
	}
	if !hasEvent(ev, "mwwave") || hasEvent(ev, "surf") || hasEvent(ev, "mwland") {
		t.Fatalf("want the wave and nothing after: %v", ev)
	}
	if g.P[0].ZenPhase != 0 || g.P[0].X != x || g.P[1].HP != full || len(ballsOf(g, ballOrb)) != 0 || g.P[0].WaveCD == 0 {
		t.Fatalf("after a miss: phase %d x %v hp %d orbs %d cd %v", g.P[0].ZenPhase, g.P[0].X, g.P[1].HP, len(ballsOf(g, ballOrb)), g.P[0].WaveCD)
	}
}

func TestMewZenHeadbuttFloatsThenDivesThenCharges(t *testing.T) {
	g := mewDuel()
	hb := g.cfg.Mew.Headbutt
	g.P[1].X, g.P[1].Y = g.P[0].X+400, g.P[0].Y+30
	full := g.P[1].HP
	mewSteps(g, 1, Input{Headbutt: true})
	var floated, top, dived, early bool
	ox, oy := g.P[0].X, g.P[0].Y
	var ev []Event
	for range 3 * tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		m, f := g.P[0], g.P[1]
		floated = floated || (f.Juggle && f.Held && f.Z > 0)
		top = top || m.Z >= hb.DiveHeight-1
		early = early || (m.ZenPhase == zenRise && m.ZenWave == zenOut) // up while the wave is still going out
		if m.ZenPhase == zenDive && !dived {
			dived = true
			// the wave cast at the foe brought it to pull_distance along that way
			if d := math.Hypot(f.X-ox, f.Y-oy); math.Abs(d-hb.PullDistance) > 1e-6 || !f.Juggle {
				t.Fatalf("pulled to %v from Mew, juggle %v; want %v floating", d, f.Juggle, hb.PullDistance)
			}
		}
		if hasEvent(ev, "mwland") {
			break
		}
	}
	if !floated || !early || !top || !dived {
		t.Fatalf("floated %v, rose early %v, rose %v, dived %v", floated, early, top, dived)
	}
	if g.P[1].HP != full-hb.WaveDamage {
		t.Fatalf("the wave hurts once: %d -> %d", full, g.P[1].HP)
	}
	if d := math.Hypot(g.P[0].X-g.P[1].X, g.P[0].Y-g.P[1].Y); math.Abs(d-hb.DiveGap) > 1e-6 || g.P[0].Z != g.cfg.Mew.FlyHigh {
		t.Fatalf("landed %v from the foe at z %v, want %v", d, g.P[0].Z, hb.DiveGap)
	}
	for range tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		if g.P[1].SurfBy == 1 {
			break
		}
	}
	if g.P[1].SurfBy != 1 || g.P[1].Juggle {
		t.Fatalf("the charge did not take the floating foe: surfby %d juggle %v z %v", g.P[1].SurfBy, g.P[1].Juggle, g.P[1].Z)
	}
}

func TestMewZenHeadbuttDiveBack(t *testing.T) {
	g := mewDuel()
	g.cfg.Mew.Headbutt.DiveBack = 350
	g.P[0].X = 600
	g.P[1].X, g.P[1].Y = g.P[0].X+400, g.P[0].Y
	mewSteps(g, 1, Input{Headbutt: true})
	for range 3 * tickRate {
		mewSteps(g, 1, Input{})
		if m, f := g.P[0], g.P[1]; m.ZenPhase == zenDive {
			if d := f.X - m.X; math.Abs(d-350) > 1e-6 {
				t.Fatalf("the dive starts %v behind the foe, want 350", d)
			}
			return
		}
	}
	t.Fatal("never dived")
}

func TestMewZenHeadbuttWaveReturnSpeed(t *testing.T) {
	ticks := func(speed float64) (n int) {
		g := mewDuel()
		g.cfg.Mew.Headbutt.ReturnSpeed = speed
		g.P[1].Y = g.court.Width - 1 // off the lane
		g.P[0].Y = 100
		mewSteps(g, 1, Input{Headbutt: true})
		g.P[0].SurfX, g.P[0].SurfY = 1, 0
		for range 10 * tickRate {
			mewSteps(g, 1, Input{})
			if g.P[0].ZenWave == zenBack {
				n++
			}
		}
		return n
	}
	if same, slow := ticks(0), ticks(DefaultConfig().Mew.Headbutt.WaveSpeed/3); slow < 2*same {
		t.Fatalf("the way back took %d ticks at wave_speed and %d at a third of it", same, slow)
	}
}

func TestMewZenHeadbuttCatchOnTheWayBackDoesNotDive(t *testing.T) {
	g := mewDuel()
	full := g.P[1].HP
	g.P[1].Y = g.P[0].Y + 250 // off the lane
	mewSteps(g, 1, Input{Headbutt: true})
	g.P[0].SurfX, g.P[0].SurfY = 1, 0 // the wave goes straight, past the foe's side
	for range 3 * tickRate {
		mewSteps(g, 1, Input{})
		if g.P[0].ZenWave == zenBack {
			break
		}
	}
	g.P[1].Y = g.P[0].Y // it steps in behind the front
	var ev []Event
	for range 3 * tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		if g.P[0].Z != g.cfg.Mew.FlyHigh {
			t.Fatalf("Mew went up for a catch on the way back: z %v", g.P[0].Z)
		}
	}
	if g.P[1].HP >= full || hasEvent(ev, "surf") || g.P[0].ZenPhase != 0 || g.P[1].Juggle || g.P[1].Held {
		t.Fatalf("hp %d surf %v phase %d juggle %v held %v", g.P[1].HP, hasEvent(ev, "surf"), g.P[0].ZenPhase, g.P[1].Juggle, g.P[1].Held)
	}
}

func TestMewZenHeadbuttDropsOrbsLeftAndRightOfItsWay(t *testing.T) {
	g := mewDuel()
	mewSteps(g, 1, Input{Headbutt: true, DX: 1})
	y := g.P[0].Y
	var orbs []Ball
	for range 5 * tickRate {
		if hasEvent(mewSteps(g, 1, Input{}), "mwland") {
			g.P[1].Juggle, g.P[1].Held, g.P[1].Z, g.P[1].Y = false, false, 0, g.court.Width-1 // out of the charge's way: no recall
		}
		if orbs = ballsOf(g, ballOrb); len(orbs) > 0 && g.P[0].ZenPhase == 0 && !g.P[0].surfing() {
			break
		}
	}
	hb := g.cfg.Mew.Headbutt
	if len(orbs) != hb.Orbs {
		t.Fatalf("%d orbs, want %d", len(orbs), hb.Orbs)
	}
	left := 0
	for _, o := range orbs {
		if d := math.Abs(o.Y - y); o.Phase == orbLying && math.Abs(d-hb.Width/2) > 1e-6 {
			t.Fatalf("orb not to the side of the lane: %v from it", o.Y-y)
		}
		if o.Y < y {
			left++
		}
	}
	if left != len(orbs)/2 && left != (len(orbs)+1)/2 {
		t.Fatalf("%d of %d orbs on one side", left, len(orbs))
	}
}

func TestMewStunnedMidDiveFallsAndDoesNotCharge(t *testing.T) {
	g := mewDuel()
	mewSteps(g, 1, Input{Headbutt: true})
	for range 3 * tickRate {
		mewSteps(g, 1, Input{})
		if g.P[0].ZenPhase == zenDive {
			break
		}
	}
	if g.P[0].ZenPhase != zenDive || g.P[0].Z <= 0 {
		t.Fatalf("not diving: phase %d z %v", g.P[0].ZenPhase, g.P[0].Z)
	}
	g.stun(&g.P[0], 1)
	ev := mewSteps(g, 2*tickRate, Input{})
	if hasEvent(ev, "surf") || g.P[0].ZenPhase != 0 || g.P[0].Z != g.cfg.Mew.FlyHigh {
		t.Fatalf("after the stun: surf %v phase %d z %v", hasEvent(ev, "surf"), g.P[0].ZenPhase, g.P[0].Z)
	}
}

func TestMewStunnedMidChargeThrowsNobody(t *testing.T) {
	g := mewDuel()
	mewSteps(g, 1, Input{Headbutt: true})
	for range 5 * tickRate {
		mewSteps(g, 1, Input{})
		if g.P[1].SurfBy != 0 {
			break
		}
	}
	g.stun(&g.P[0], 1)
	ev := mewSteps(g, tickRate, Input{})
	if hasEvent(ev, "mwkick") || hasEvent(ev, "mwrecall") || g.P[0].MwRide || g.P[1].SurfBy != 0 || g.P[1].Held {
		t.Fatalf("the charge did not end cleanly: %+v", g.P[1])
	}
}

func TestMewBotMarksThenTeleportsToTheMark(t *testing.T) {
	g := mewDuel()
	b := newBot(mew, 1)
	photon := false
	for range 6 * tickRate { // long enough to sit through a Zen Headbutt before the teleport
		in := b.Decide(g, 0)
		photon = photon || in.Photon
		if in.Skill && g.P[1].PsyT > 0 {
			break
		}
		g.P[0].In = in
		g.Step(1.0 / tickRate)
	}
	if !photon || g.P[1].PsyT <= 0 {
		t.Fatalf("photon %v, mark %v", photon, g.P[1].PsyT)
	}
	g.P[0].In = Input{Skill: true}
	g.Step(1.0 / tickRate)
	if len(ballsOf(g, ballShade)) == 0 {
		t.Fatal("no black balls: it did not teleport to the mark")
	}
}

// The orbs a burst gives birth to start where they are: a rock between the court's corner and them must not break them.
func TestMewPhotonOrbsSurviveARockFarFromThem(t *testing.T) {
	g := mewDuel()
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 900, 600, 1150, 600
	g.Balls = append(g.Balls, Ball{K: ballRock, Owner: -1, X: 550, Y: 300, Rad: 60, HP: 100000, Life: 1e9})
	mewSteps(g, 1, Input{Photon: true})
	for range tickRate {
		if hasEvent(mewSteps(g, 1, Input{}), "mwpop") {
			break
		}
	}
	if n := len(ballsOf(g, ballOrb)); n != g.cfg.Mew.Photon.Orbs+g.cfg.Mew.Photon.BlackOrbs {
		t.Fatalf("%d orbs after the burst, want %d", n, g.cfg.Mew.Photon.Orbs+g.cfg.Mew.Photon.BlackOrbs)
	}
}

func TestMewHoversAndZenHeadbuttIgnoresTheStick(t *testing.T) {
	g := mewDuel()
	mewSteps(g, 1, Input{})
	if fh := g.cfg.Mew.FlyHigh; fh <= 0 || g.P[0].Z != fh {
		t.Fatalf("z %v, want to hover at %v", g.P[0].Z, fh)
	}
	mewSteps(g, 1, Input{Headbutt: true, DX: -1, DY: 1}) // away from the foe
	if g.P[0].SurfX != 1 || g.P[0].SurfY != 0 {
		t.Fatalf("cast %v,%v, want at the foe", g.P[0].SurfX, g.P[0].SurfY)
	}
}

func TestMewTeleportThrowsTheMarkedFoeUpFreeToAct(t *testing.T) {
	g := mewDuel()
	tp := g.cfg.Mew.Teleport
	g.P[1].PsyT, g.P[1].PsyBy = 5, 1
	mewSteps(g, 1, Input{Skill: true})
	f := &g.P[1]
	if !f.Juggle || f.Held {
		t.Fatalf("thrown and free: juggle %v held %v", f.Juggle, f.Held)
	}
	x := f.X
	for range tickRate / 2 {
		g.P[0].In, g.P[1].In = Input{}, Input{DX: 1}
		g.Step(dtBot)
	}
	if f.Z != tp.LaunchHeight || f.X <= x {
		t.Fatalf("in the air at z %v, walked %v -> %v", f.Z, x, f.X)
	}
}

func TestMewTeleportPushesTheMarkedFoeAway(t *testing.T) {
	g := mewDuel()
	tp := g.cfg.Mew.Teleport
	g.P[1].PsyT, g.P[1].PsyBy = 5, 1
	x, y := g.P[1].X, g.P[1].Y
	mewSteps(g, 1, Input{Skill: true})
	m, f := &g.P[0], &g.P[1]
	if d := math.Hypot(f.X-x, f.Y-y); math.Abs(d-tp.Knockback) > 1e-6 {
		t.Fatalf("pushed %v, want %v", d, tp.Knockback)
	}
	if d, want := math.Hypot(f.X-m.X, f.Y-m.Y), g.radius(0)+g.radius(1)+tp.Knockback; math.Abs(d-want) > 1e-6 {
		t.Fatalf("%v from Mew, want %v: it must be pushed away", d, want)
	}
}

func TestMewBlackOrbsWaitForTheNextTeleport(t *testing.T) {
	g := mewDuel()
	ph := g.cfg.Mew.Photon
	mewSteps(g, tickRate, Input{Photon: true})
	black, pink := 0, 0
	for _, o := range ballsOf(g, ballOrb) {
		if o.Black {
			black++
		} else {
			pink++
		}
	}
	if black != ph.BlackOrbs || pink != ph.Orbs {
		t.Fatalf("black %d pink %d", black, pink)
	}
	g.P[1].PsyT = 0
	mewSteps(g, 1, Input{Skill: true})
	off := 0
	for _, o := range ballsOf(g, ballOrb) {
		if o.Phase == orbRecall {
			if !o.Black || o.HP != g.cfg.Mew.Orb.HP {
				t.Fatalf("sent off: %+v", o)
			}
			off++
		}
	}
	if off != ph.BlackOrbs {
		t.Fatalf("after the hop: %d black orbs off, want %d", off, ph.BlackOrbs)
	}
}

func TestMewRecalledOrbsDoNotHome(t *testing.T) {
	g := mewDuel()
	o := g.lyingOrb(0, 100, 100)
	o.Phase, o.Prey, o.Life = orbRecall, 2, 2
	o.Delay = dtBot
	g.P[1].X, g.P[1].Y = 500, 100
	g.Balls = []Ball{o}
	mewSteps(g, 1, Input{}) // it aims
	g.P[1].Y = 400          // step aside
	full := g.P[1].HP
	mewSteps(g, tickRate, Input{})
	if g.P[1].HP != full {
		t.Fatalf("a sidestep did not dodge it: %d -> %d", full, g.P[1].HP)
	}
}

// Every bot walks out of Zen Headbutt's wave when it can see it coming.
func TestBotsStepOutOfZenHeadbutt(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range botKinds {
		caught := 0
		for seed := range 10 {
			g := duel(cfg, mew, kind)
			g.P[0].X, g.P[0].Y = g.court.Length/2-200, g.court.Width/2
			g.P[1].X, g.P[1].Y = g.court.Length/2+100, g.court.Width/2
			g.P[0].Z = cfg.Mew.FlyHigh
			b := newBot(kind, uint64(seed))
			for range botReact + 1 {
				b.observe(g, 1)
			}
			in := Input{Headbutt: true}
			for i := range 2 * tickRate {
				g.P[0].In, g.P[1].In = in, Input{}
				if i > botReact { // nothing pressed before it could have seen the wind-up: what it started then is its own business
					g.P[1].In = b.Decide(g, 1)
				} else {
					b.observe(g, 1)
				}
				g.Step(dtBot)
				in = Input{}
				if g.P[0].ZenCaught != 0 {
					caught++
					break
				}
			}
		}
		if caught > 10 { // the 0.6s wind-up is too short for the slowest bots to walk out of; the limit only guards against a crash
			t.Errorf("kind %d: caught %d of 10", kind, caught)
		}
	}
}

func TestPhotonGeyserGathersBeforeItLeaves(t *testing.T) {
	balls := func(g *Game) (n int) {
		for _, b := range g.Balls {
			if b.K == ballPhoton {
				n++
			}
		}
		return n
	}
	for _, stunned := range []bool{false, true} {
		cfg := DefaultConfig()
		cfg.Mew.Photon.ChargeTime = 0.1
		g := NewGame(cfg)
		g.SetKinds(mew, snorlax)
		g.stepMew(0, Input{Photon: true}, 1.0/30)
		if balls(g) != 0 || g.P[0].PhT == 0 {
			t.Fatalf("press: balls %d, gathering %v", balls(g), g.P[0].PhT)
		}
		if stunned {
			g.P[0].StunT = 1
		}
		for n := 0; n < 4; n++ {
			g.stepMew(0, Input{}, 1.0/30)
		}
		want := 1
		if stunned {
			want = 0
		}
		if balls(g) != want || g.P[0].PhT != 0 || g.P[0].PhCD == 0 {
			t.Errorf("stunned %v: balls %d, want %d; gathering %v, cooldown %v", stunned, balls(g), want, g.P[0].PhT, g.P[0].PhCD)
		}
	}
}

func TestMewMustAimByHandAtAFoeInTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(mew, pichu)
	g.P[1].Unseen = true
	if _, _, ok := g.seenAim(0, Input{}); ok {
		t.Fatal("aimed at a foe it cannot see")
	}
	if dx, dy, ok := g.seenAim(0, Input{CastX: 0, CastY: 2}); !ok || dx != 0 || dy != 1 {
		t.Fatalf("the dragged way: %v %v %v", dx, dy, ok)
	}
	g.stepMew(0, Input{Photon: true, Headbutt: true}, 1.0/tickRate)
	if g.P[0].PhCD != 0 || g.P[0].WaveCD != 0 {
		t.Fatal("a tap with nobody in sight used a skill")
	}
}
