package main

import (
	"math"
	"testing"
)

// eev is an Eevee (slot 0, at 300,250) with a Snorlax (slot 1) `gap` in front of it.
func eev(gap float64) *Game {
	g := duel(DefaultConfig(), eevee, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+gap, g.P[0].Y
	return g
}

func evCount(ev []Event, name string) (n int) {
	for _, e := range ev {
		if e.T == name {
			n++
		}
	}
	return n
}

// untilPhase steps until Eevee's chain is in `phase` (at most 2 s), and says whether it got there.
func untilPhase(g *Game, phase int) bool {
	for n := 0; n < 60; n++ {
		g.Step(dt)
		if g.P[0].EvPhase == phase {
			return true
		}
	}
	return false
}

func TestQuickAttackSidestepsToTheLeftThenTheRightAndLeapsThroughTheFoe(t *testing.T) {
	g := eev(150)
	cb := g.cfg.Eevee.Combo
	for n := 0; n < eeveeBlows; n++ {
		g.P[1].X, g.P[1].Y, g.P[1].ParalyzeT = g.P[0].X+150, g.P[0].Y, 0 // the foe stands in front of it again
		y0, hp := g.P[0].Y, g.P[1].HP
		press(g, 0, Input{Skill: true})
		if !untilPhase(g, 2) {
			t.Fatalf("blow %d never got to the leap", n+1)
		}
		want := -cb.SideDistance[n] // facing right on the screen, its left is up (y decreasing)
		if n%2 == 1 {
			want = cb.SideDistance[n]
		}
		if got := g.P[0].Y - y0; math.Abs(got-want) > 1.5 {
			t.Fatalf("blow %d sidestepped %v, want %v", n+1, got, want)
		}
		x0 := g.P[0].X
		var ev []Event
		paralyzed := false
		for g.P[0].EvPhase == 2 {
			e := g.Step(dt)
			ev = append(ev, e...)
			paralyzed = paralyzed || (evCount(e, "evhit") > 0 && g.P[1].ParalyzeT > 0)
		}
		if evCount(ev, "evhit") != 1 {
			t.Fatalf("blow %d: %d evhit events, want 1", n+1, evCount(ev, "evhit"))
		}
		if got := hp - g.P[1].HP; got != cb.Damage[n] {
			t.Fatalf("blow %d hurt the foe %d, want %d", n+1, got, cb.Damage[n])
		}
		if !paralyzed {
			t.Fatalf("blow %d did not paralyze the foe", n+1)
		}
		if got := g.P[0].X - x0; got < cb.LeapDistance[n]*0.5 || g.P[0].X <= g.P[1].X-cb.Knockback[n]-1 {
			t.Fatalf("blow %d: Eevee at %v did not get through the foe at %v", n+1, g.P[0].X, g.P[1].X)
		}
		if n < eeveeBlows-1 && g.P[0].EvCD != 0 {
			t.Fatal("cooldown started before the last blow")
		}
	}
	if g.P[0].EvCD <= 0 || g.P[0].EvChain {
		t.Fatalf("after the fourth blow: cooldown %v, chain %v", g.P[0].EvCD, g.P[0].EvChain)
	}
}

func TestQuickAttackLeapHurtsAFoeOnlyOncePerBlow(t *testing.T) {
	g := eev(100)
	hp := g.P[1].HP
	press(g, 0, Input{Skill: true})
	steps(g, 60)
	if got := hp - g.P[1].HP; got != g.cfg.Eevee.Combo.Damage[0] {
		t.Fatalf("one blow hurt %d, want %d", got, g.cfg.Eevee.Combo.Damage[0])
	}
}

func TestPounceKicksTheFoeUpAndSlapsItDownInABurstOfWater(t *testing.T) {
	g := eev(150) // in the first pillar
	po := g.cfg.Eevee.Pounce
	hp := g.P[1].HP
	ev := press(g, 0, Input{Pounce: true})
	if g.P[0].PoChargeT <= 0 || g.P[1].ArcOn {
		t.Fatalf("it should be gathering water first: PoChargeT %v, foe ArcOn %v", g.P[0].PoChargeT, g.P[1].ArcOn)
	}
	for n := 0; n < int((po.ChargeDuration+3*po.PillarInterval)*tickRate)+4 && evCount(ev, "evkick") == 0; n++ {
		ev = g.Step(dt)
	}
	if evCount(ev, "evkick") != 1 || !g.P[1].ArcOn || g.P[0].PoLeft <= 0 {
		t.Fatalf("no kick: events %v ArcOn %v PoLeft %v", ev, g.P[1].ArcOn, g.P[0].PoLeft)
	}
	var maxZ, splashZ, splashX, tailStun, hangZ, hangAfter float64
	var splash, slam int
	hangTicks := 0
	for n := 0; n < 200; n++ {
		if g.P[1].ArcOn && g.P[1].ArcHang > 0 && g.P[1].Z >= po.KickHeight*0.95 && g.P[1].VZ <= 0 {
			hangTicks++
		}
		for _, e := range g.Step(dt) {
			switch e.T {
			case "evsplash":
				splash++
				splashZ, splashX = e.Z, e.X
				hangZ = g.P[0].Z
			case "evslam":
				slam++
				if slam == 2 {
					tailStun = g.P[1].BoundT
				}
			}
		}
		if hangZ > 0 && hangAfter == 0 && g.P[0].PoPause > 0 && g.P[0].PoPause < po.SlamPause/2 {
			hangAfter = g.P[0].Z // halfway through the pause
		}
		maxZ = math.Max(maxZ, g.P[0].Z)
	}
	if splash != 1 || slam != 2 || splashZ <= 20 {
		t.Fatalf("splash %d (at height %v), slam %d: want one splash in the air and two bursts on the ground (the landing and the tail)", splash, splashZ, slam)
	}
	if po.SlamPause > 0 && (hangAfter == 0 || math.Abs(hangAfter-hangZ) > 0.5) {
		t.Fatalf("Eevee was at %v when it slapped and %v halfway through the pause: it should hang still", hangZ, hangAfter)
	}
	if float64(hangTicks)/tickRate < po.HangDuration*0.8 {
		t.Fatalf("the foe hung at the top for %v s, want about hang_duration %v", float64(hangTicks)/tickRate, po.HangDuration)
	}
	if got := g.P[1].X - splashX; got < po.SmashDistance*0.9 {
		t.Fatalf("the foe landed %v past where it was slapped, want about smash_distance %v", got, po.SmashDistance)
	}
	if math.Abs(maxZ-po.Height) > 1 {
		t.Fatalf("Eevee rose to %v, want %v", maxZ, po.Height)
	}
	if got := hp - g.P[1].HP; got != po.SlamDamage+3*po.PillarDamage {
		t.Fatalf("the foe took %d, want slam_damage %d plus three pillars of %d", got, po.SlamDamage, po.PillarDamage)
	}
	if tailStun < po.TailBindDuration-0.1 {
		t.Fatalf("the tail slam left the foe bound %v, want about %v", tailStun, po.TailBindDuration)
	}
	if g.P[1].ArcOn || g.P[1].Held || g.P[1].Z != 0 || g.P[0].Z != 0 || g.P[0].PoLeft != 0 {
		t.Fatalf("not back on the ground: foe ArcOn %v Held %v Z %v, Eevee Z %v", g.P[1].ArcOn, g.P[1].Held, g.P[1].Z, g.P[0].Z)
	}
}

func TestPounceThatCatchesNoOneRaisesThePillarsButEeveeStaysOnTheGround(t *testing.T) {
	g := eev(900)
	ev := press(g, 0, Input{Pounce: true})
	pillars, maxZ := 0, 0.0
	for n := 0; n < 200; n++ {
		pillars += evCount(ev, "evpillar")
		maxZ = math.Max(maxZ, g.P[0].Z)
		ev = g.Step(dt)
	}
	if pillars != 3 || maxZ != 0 || g.P[1].ArcOn || g.P[0].PoLeft != 0 {
		t.Fatalf("pillars %d, Eevee rose to %v (want it to stay down), foe ArcOn %v, PoLeft %v", pillars, maxZ, g.P[1].ArcOn, g.P[0].PoLeft)
	}
}

func TestPouncePillarsPushAFoeFromOneToTheNextThenThrowItUp(t *testing.T) {
	g := eev(150)
	po := g.cfg.Eevee.Pounce
	x0 := g.P[0].X
	hp := g.P[1].HP
	press(g, 0, Input{Pounce: true})
	var xs []float64
	for n := 0; n < 90; n++ {
		for _, e := range g.Step(dt) {
			if e.T == "evpillar" {
				xs = append(xs, g.P[1].X)
			}
		}
	}
	if len(xs) != 3 {
		t.Fatalf("pillars rose %d times, want 3", len(xs))
	}
	for k, x := range xs {
		want := x0 + po.PillarDistance + float64(k)*po.PillarSpacing
		if math.Abs(x-want) > po.PillarRadius {
			t.Fatalf("at pillar %d the foe was at %v, want near %v", k+1, x, want)
		}
	}
	if got := hp - g.P[1].HP; got < 3*po.PillarDamage {
		t.Fatalf("the foe took %d, want all three pillars (%d each)", got, po.PillarDamage)
	}
}

func TestPounceCutShortByAStunComesDownAndTheFoeStillLands(t *testing.T) {
	g := eev(150)
	press(g, 0, Input{Pounce: true})
	steps(g, int((g.cfg.Eevee.Pounce.ChargeDuration+3*g.cfg.Eevee.Pounce.PillarInterval)*tickRate)+6)
	g.stun(&g.P[0], 1)
	steps(g, 90)
	if g.P[0].Z != 0 || g.P[0].PoLeft != 0 || g.P[1].ArcOn || g.P[1].Held {
		t.Fatalf("Eevee Z %v PoLeft %v, foe ArcOn %v Held %v: both should be down", g.P[0].Z, g.P[0].PoLeft, g.P[1].ArcOn, g.P[1].Held)
	}
}

func TestRamCarriesTheFoeWithFlamesThenThrowsItUpAndItFallsHurt(t *testing.T) {
	g := eev(100)
	rm := g.cfg.Eevee.Ram
	hp := g.P[1].HP
	press(g, 0, Input{Ram: true, DX: 1})
	var ride, finish int
	var maxZ float64
	carried := false
	for n := 0; n < 300; n++ {
		ev := g.Step(dt)
		for _, e := range ev {
			if e.T == "evflame" {
				if e.K == 1 {
					finish++
				} else {
					ride++
				}
			}
		}
		carried = carried || g.P[1].SurfBy == 1
		maxZ = math.Max(maxZ, g.P[1].Z)
	}
	if !carried {
		t.Fatal("the foe was never carried")
	}
	if ride != rm.CarryFlames || finish != rm.FinishFlames {
		t.Fatalf("flames: %d along the way, %d at the end; want %d and %d", ride, finish, rm.CarryFlames, rm.FinishFlames)
	}
	if want := rm.LiftHeight + float64(rm.FinishFlames)*rm.FinishLaunchHeight; maxZ < want-1 {
		t.Fatalf("the foe was thrown up to %v, want %v (lift_height plus a step per finishing flame)", maxZ, want)
	}
	if g.P[1].Held || g.P[1].Juggle || g.P[1].SurfBy != 0 || g.P[1].Z != 0 {
		t.Fatalf("the foe is not down: Held %v Juggle %v SurfBy %d Z %v", g.P[1].Held, g.P[1].Juggle, g.P[1].SurfBy, g.P[1].Z)
	}
	if lost := hp - g.P[1].HP; lost < rm.Damage+rm.LandingDamage+(rm.CarryFlames+rm.FinishFlames)*rm.FlameDamage {
		t.Fatalf("the foe lost only %d: the hit, the flames and the landing add up to more", lost)
	}
	if g.P[0].EvRide {
		t.Fatal("still riding after the ride")
	}
}

func TestRamInterruptedLetsTheFoeGoWithNoFinishingFlames(t *testing.T) {
	g := eev(100)
	press(g, 0, Input{Ram: true, DX: 1})
	steps(g, int((g.cfg.Eevee.Ram.SummonDuration+0.5)*tickRate))
	if g.P[1].SurfBy != 1 {
		t.Fatal("the foe is not being carried yet")
	}
	g.stun(&g.P[0], 1)
	n := 0
	for i := 0; i < 90; i++ {
		n += evCount(g.Step(dt), "evflame")
	}
	if g.P[1].SurfBy != 0 || g.P[1].Held || g.P[1].Z != 0 {
		t.Fatalf("the foe is still held: SurfBy %d Held %v Z %v", g.P[1].SurfBy, g.P[1].Held, g.P[1].Z)
	}
	if n != 0 {
		t.Fatalf("%d flames burst after the ram was stopped", n)
	}
}

func TestEeveeConfigRejectsBadLists(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Eevee.Combo.Damage = cfg.Eevee.Combo.Damage[:3]
	if err := cfg.validate(); err == nil {
		t.Fatal("a damage list of 3 should be refused")
	}
	cfg = DefaultConfig()
	cfg.Eevee.Pounce.HighestPointDuration = cfg.Eevee.Pounce.Duration + 0.1
	if err := cfg.validate(); err == nil {
		t.Fatal("a stay as long as the jump should be refused")
	}
}

func TestPounceRiseAndDiveDurationsSetHowLongEeveeTakesGoingUpAndDown(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Eevee.Pounce.RiseDuration, cfg.Eevee.Pounce.DiveDuration, cfg.Eevee.Pounce.SlamPause = 0.6, 0.9, 0.2
	g := duel(cfg, eevee, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
	press(g, 0, Input{Pounce: true})
	var takeoff, slap, landed int
	for n := 1; n < 300 && landed == 0; n++ {
		ev := g.Step(dt)
		if takeoff == 0 && g.P[0].Z > 0 {
			takeoff = n
		}
		if slap == 0 && evCount(ev, "evsplash") > 0 {
			slap = n
		}
		if slap > 0 && g.P[0].Z == 0 && g.P[0].PoLeft == 0 {
			landed = n
		}
	}
	if takeoff == 0 || slap == 0 || landed == 0 {
		t.Fatalf("takeoff %d slap %d landed %d", takeoff, slap, landed)
	}
	if up := float64(slap-takeoff) / tickRate; math.Abs(up-0.6) > 0.1 {
		t.Fatalf("rose for %v s, want about rise_duration 0.6", up)
	}
	if down := float64(landed-slap) / tickRate; math.Abs(down-(0.2+0.9)) > 0.1 {
		t.Fatalf("pause and dive took %v s, want about slam_pause + dive_duration 1.1", down)
	}
}

func TestQuickAttackLeapGoesTheWayTheStickIsHeldAndAtTheFoeWithNoStick(t *testing.T) {
	for _, tc := range []struct {
		name   string
		in     Input
		dx, dy float64 // the unit direction the leap should go
	}{
		{"key down: 8-way", Input{DX: 0, DY: 1}, 0, 1},
		{"joystick: any angle", Input{DX: 1, DY: -1, AimX: 1, AimY: -0.5}, 1 / math.Hypot(1, 0.5), -0.5 / math.Hypot(1, 0.5)},
	} {
		g := eev(150)
		g.P[1].X, g.P[1].Y = g.P[0].X+800, g.P[0].Y // the foe is straight ahead, far off
		cb := g.cfg.Eevee.Combo
		press(g, 0, Input{Skill: true})
		if !untilPhase(g, 1) {
			t.Fatalf("%s: no sidestep", tc.name)
		}
		for g.P[0].EvPhase == 1 { // the sidestep, with the stick held
			g.P[0].In = tc.in
			g.Step(dt)
		}
		x0, y0 := g.P[0].X, g.P[0].Y
		for g.P[0].EvPhase == 2 {
			g.P[0].In = tc.in
			g.Step(dt)
		}
		gx, gy := g.P[0].X-x0, g.P[0].Y-y0
		want := cb.LeapDistance[0]
		if math.Abs(gx-tc.dx*want) > 10 || math.Abs(gy-tc.dy*want) > 10 {
			t.Fatalf("%s: the leap went (%.0f, %.0f), want (%.0f, %.0f)", tc.name, gx, gy, tc.dx*want, tc.dy*want)
		}
	}
}

func TestPounceSmashDamageHurtsTheFoeOnTheSlapFromTheAir(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Eevee.Pounce.SmashDamage = 7
	g := duel(cfg, eevee, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+150, g.P[0].Y
	hp := g.P[1].HP
	press(g, 0, Input{Pounce: true})
	steps(g, 200)
	po := g.cfg.Eevee.Pounce
	if got := hp - g.P[1].HP; got != po.SlamDamage+3*po.PillarDamage+7 {
		t.Fatalf("the foe took %d, want slam %d + three pillars %d + smash 7", got, po.SlamDamage, 3*po.PillarDamage)
	}
}

func TestPounceFixesItsPillarsWhenTheChargeBeginsWhateverTheFoeDoesAfter(t *testing.T) {
	g := eev(150)
	po := g.cfg.Eevee.Pounce
	x0, y0 := g.P[0].X, g.P[0].Y
	press(g, 0, Input{Pounce: true})
	g.P[1].Y = y0 + 400 // the foe slips away to the side while Eevee gathers
	n := 0
	for k := 0; k < 120 && n < 3; k++ {
		for _, e := range g.Step(dt) {
			if e.T == "evpillar" {
				n++
				if want := x0 + po.PillarDistance + float64(n-1)*po.PillarSpacing; math.Abs(e.X-want) > 1e-6 || math.Abs(e.Y-y0) > 1e-6 {
					t.Fatalf("pillar %d rose at (%v,%v), want (%v,%v)", n, e.X, e.Y, want, y0)
				}
			}
		}
	}
	if n != 3 {
		t.Fatalf("%d pillars rose", n)
	}
}

// A foe past the ring of its ultimate's gathering is not broken by Pounce or Ram: it takes the damage but is not thrown up.
func TestPounceAndRamDoNotThrowUpAFoeGatheringItsBall(t *testing.T) {
	for _, skill := range []string{"pounce", "ram"} {
		cfg := DefaultConfig()
		cfg.Ash.MegatonPunch.BallDuration = 9
		g := duel(cfg, eevee, ash)
		g.P[1].X, g.P[1].Y = g.P[0].X+150, g.P[0].Y
		g.P[1].MegaT = 8.5
		hp := g.P[1].HP
		in := Input{Pounce: true}
		if skill == "ram" {
			in = Input{Ram: true}
		}
		press(g, 0, in)
		for n := 0; n < 150; n++ {
			g.Step(dt)
			if f := &g.P[1]; f.ArcOn || f.Juggle || f.MegaT == 0 {
				t.Fatalf("%s: tick %d the foe was thrown up or its gathering broken (ArcOn %v Juggle %v MegaT %v)", skill, n, f.ArcOn, f.Juggle, f.MegaT)
			}
		}
		if g.P[1].HP >= hp {
			t.Fatalf("%s: the foe took no damage", skill)
		}
	}
}

func TestEeveeMustAimPounceByHandAtAFoeInTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(eevee, pichu)
	g.P[1].Unseen = true
	g.stepEevee(0, Input{Pounce: true}, 1.0/tickRate)
	if g.P[0].PoCD != 0 {
		t.Fatal("a tap with nobody in sight pounced")
	}
	g.stepEevee(0, Input{Pounce: true, CastY: 1}, 1.0/tickRate)
	if g.P[0].PoCD == 0 || g.P[0].EvDX != 0 || g.P[0].EvDY != 1 {
		t.Fatal("the pillars must rise the dragged way:", g.P[0].EvDX, g.P[0].EvDY)
	}
}

func TestEeveeDoesNotAimAtAFoeInTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(eevee, pichu)
	g.P[1].X, g.P[1].Y = g.P[0].X, g.P[0].Y+300
	g.P[1].Unseen = true
	g.P[0].FX, g.P[0].FY = 1, 0
	if x, y := g.surfDir(0, Input{}); x != 1 || y != 0 {
		t.Fatal("ram with no stick must go the way Eevee faces:", x, y)
	}
	if x, y := g.leapDir(0); x != 1 || y != 0 {
		t.Fatal("leap with no stick must go the way Eevee faces:", x, y)
	}
	g.P[0].In, g.P[0].AimX, g.P[0].AimY = Input{DY: -1}, 0, -1
	g.zapStart(0)
	if g.P[0].EvDY != -1 || g.P[0].EvSY != 0 {
		t.Fatal("the sidestep must go by the stick:", g.P[0].EvDY, g.P[0].EvSX, g.P[0].EvSY)
	}
}
