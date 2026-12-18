package main

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

// ---- the computer player ----

func hasAct(in Input) bool {
	return in.Skill || in.Beam || in.Thunder || in.Ball || in.Punch || in.Razor || in.Vine || in.Comet || in.Rock || in.Mega || in.Kick || in.Toss || in.GFire || in.SBall || in.Storm || in.Freeze || in.Arrow || in.Twister || in.Ult || in.Roll || in.Jump || in.Tail || in.Volley
}

// firstAct runs the bot for n ticks on a scene that does not change and returns the first decision that presses a
// skill key; if it never does, ok is false and the last decision (the stick) is returned.
func firstAct(b *Bot, g *Game, me, n int) (in Input, ok bool) {
	for i := 0; i < n; i++ {
		if in = b.Decide(g, me); hasAct(in) {
			return in, true
		}
	}
	return in, false
}

// botDuel is Pikachu in slot 0 at (300, 250) against Snorlax in slot 1 at (900, 250), both with skills ready.
func botDuel() *Game { return duel(DefaultConfig(), pikachu, snorlax) }

func TestDir8PicksTheNearestOfEightDirections(t *testing.T) {
	for _, c := range []struct {
		vx, vy float64
		dx, dy int
	}{
		{1, 0, 1, 0}, {1, 1, 1, 1}, {0, 1, 0, 1}, {-1, 1, -1, 1}, {-1, 0, -1, 0},
		{-1, -1, -1, -1}, {0, -1, 0, -1}, {1, -1, 1, -1},
		{10, 3, 1, 0}, {10, 6, 1, 1}, {3, -10, 0, -1}, {0, 0, 0, 0},
	} {
		if dx, dy := dir8(c.vx, c.vy); dx != c.dx || dy != c.dy {
			t.Errorf("dir8(%v,%v) = (%d,%d), want (%d,%d)", c.vx, c.vy, dx, dy, c.dx, c.dy)
		}
	}
}

func TestPikachuDodgesAHyperBeamWithAVoltTackle(t *testing.T) {
	g := botDuel()
	g.P[0].X = 600 // 300 from Snorlax, straight along its beam
	g.P[1].BeamT, g.P[1].BeamX, g.P[1].BeamY = 0.5, -1, 0
	in, ok := firstAct(newBot(pikachu, 1), g, 0, 30)
	if !ok || !in.Skill || in.DX != 0 || in.DY == 0 {
		t.Fatalf("decision = %+v (pressed %v), want a Volt Tackle at right angles to the beam", in, ok)
	}
}

func TestPikachuLeavesTheBeamOnFootWhenTheDashIsSpent(t *testing.T) {
	g := botDuel()
	g.P[0].X, g.P[0].DashCD = 600, 5
	g.P[1].BeamT, g.P[1].BeamX, g.P[1].BeamY = 0.5, -1, 0
	in, ok := firstAct(newBot(pikachu, 1), g, 0, 30)
	if ok || in.DY == 0 {
		t.Fatalf("decision = %+v (pressed %v), want walking out of the beam without a skill", in, ok)
	}
}

func TestPikachuIsNotAfraidOfABeamItIsOutsideOf(t *testing.T) {
	g := botDuel()
	g.P[0].X, g.P[0].Y = 600, 700 // far to the side of a beam that points along the court
	g.P[1].BeamT, g.P[1].BeamX, g.P[1].BeamY = 0.5, -1, 0
	g.P[0].BallCD = 5
	g.P[0].ThunderCD = 5
	if in, ok := firstAct(newBot(pikachu, 1), g, 0, 30); ok && in.Skill {
		t.Fatalf("it dodged a beam that cannot reach it: %+v", in)
	}
}

func TestPikachuRushesWithTheRestOfTheChainAfterADodge(t *testing.T) {
	g := botDuel()
	g.P[0].X = 780 // 120 from Snorlax, on the same row
	g.P[0].VoltLeft, g.P[0].VoltT = 2, 1.5
	in, ok := firstAct(newBot(pikachu, 1), g, 0, 30)
	if !ok || !in.Skill || in.DX != 1 || in.DY != 0 {
		t.Fatalf("decision = %+v (pressed %v), want a Volt Tackle straight at Snorlax", in, ok)
	}
}

func TestPikachuDoesNotDashAtSomethingItCannotReach(t *testing.T) {
	g := botDuel()
	g.P[0].VoltLeft, g.P[0].VoltT = 2, 1.5 // 600 away
	if in, ok := firstAct(newBot(pikachu, 1), g, 0, 30); ok && in.Skill {
		t.Fatalf("dashed from 600 away: %+v", in)
	}
}

func TestPikachuCastsThunderOnAParalyzedOpponent(t *testing.T) {
	g := botDuel()
	g.P[1].ParalyzeT = 1.4
	in, ok := firstAct(newBot(pikachu, 1), g, 0, 30)
	if !ok || !in.Thunder {
		t.Fatalf("decision = %+v (pressed %v), want Thunder", in, ok)
	}
}

func TestPikachuCastsThunderOnAnOpponentRecoveringFromItsBeam(t *testing.T) {
	g := botDuel()
	g.P[1].RechargeT = 2
	if in, ok := firstAct(newBot(pikachu, 1), g, 0, 30); !ok || !in.Thunder {
		t.Fatalf("decision = %+v (pressed %v), want Thunder", in, ok)
	}
}

func TestPikachuHoldsThunderWhileSomethingIsComingAtIt(t *testing.T) {
	g := botDuel()
	g.P[0].X = 600
	g.P[1].SweepT, g.P[1].BeamX, g.P[1].BeamY = 1, -1, 0 // Snorlax is rooted for seconds, but Pikachu is in the fan it is sweeping
	if in, ok := firstAct(newBot(pikachu, 1), g, 0, 30); ok && in.Thunder {
		t.Fatalf("it cast Thunder inside the beam: %+v", in)
	}
}

func TestPikachuThrowsElectroBallsFromAMidRange(t *testing.T) {
	g := botDuel() // 600 apart
	in, ok := firstAct(newBot(pikachu, 1), g, 0, 30)
	if !ok || !in.Ball || in.Skill {
		t.Fatalf("decision = %+v (pressed %v), want an Electro Ball", in, ok)
	}
	if in.AimX < 0.99 {
		t.Fatalf("aim (%v,%v), want straight at Snorlax", in.AimX, in.AimY)
	}
}

func TestPikachuKeepsOutOfIcePunchRange(t *testing.T) {
	g := botDuel()
	g.P[0].BallCD, g.P[0].ThunderCD, g.P[0].DashCD = 5, 5, 5
	g.P[0].X = 600 // 300 from Snorlax: inside a punch (350 + 60)
	in, _ := firstAct(newBot(pikachu, 1), g, 0, 30)
	if in.DX >= 0 {
		t.Fatalf("stick (%d,%d): Pikachu should back away from Snorlax, which is to its right", in.DX, in.DY)
	}
}

func TestPikachuStaysPutWhileItCastsThunder(t *testing.T) {
	g := botDuel()
	g.P[0].ThunderLeft = 2
	if in, ok := firstAct(newBot(pikachu, 1), g, 0, 30); ok || in.DX != 0 || in.DY != 0 {
		t.Fatalf("decision = %+v while rooted", in)
	}
}

func TestPikachuAvoidsWallsWhileCircling(t *testing.T) {
	g := botDuel()
	g.P[0].BallCD, g.P[0].ThunderCD, g.P[0].DashCD = 5, 5, 5
	g.P[0].X, g.P[0].Y = 600, 20 // against the top wall
	g.P[1].X, g.P[1].Y = 900, 20
	for _, strafe := range []float64{1, -1} {
		b := newBot(pikachu, 1)
		b.strafe, b.strafeT = strafe, 99
		in, _ := firstAct(b, g, 0, 8)
		if in.DY < 0 {
			t.Fatalf("strafe %v: stick (%d,%d) pushes into the wall", strafe, in.DX, in.DY)
		}
	}
}

// snorlaxFacing is Snorlax in slot 1 at (900, 250) facing Pikachu at (300, 250).
func snorlaxFacing() *Game { return botDuel() }

func TestSnorlaxJumpsOverAnApproachingBall(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].X = 300
	// 260 away at 400/s: 0.65 s, minus what it takes to notice, is the middle of the jump
	g.Balls = []Ball{{K: ballElectro, Owner: 0, X: 640, Y: 250, DX: 1, HP: 30}}
	in, ok := firstAct(newBot(snorlax, 1), g, 1, 30)
	if !ok || !in.Skill {
		t.Fatalf("decision = %+v (pressed %v), want the Jump", in, ok)
	}
}

func TestSnorlaxDoesNotJumpAtABallThatIsStillFarOrGoingAway(t *testing.T) {
	for name, ball := range map[string]Ball{
		"far":  {K: ballElectro, Owner: 0, X: 100, Y: 250, DX: 1, HP: 30},
		"away": {K: ballElectro, Owner: 0, X: 640, Y: 250, DX: -1, HP: 30},
		"wide": {K: ballElectro, Owner: 0, X: 640, Y: 100, DX: 1, HP: 30},
		"own":  {K: ballElectro, Owner: 1, X: 640, Y: 250, DX: 1, HP: 30},
	} {
		g := snorlaxFacing()
		g.P[0].PunchCD = 0
		g.Balls = []Ball{ball}
		b := newBot(snorlax, 1)
		b.rng = newBot(snorlax, 1).rng
		// stay out of the way of its other moves: nothing else can press the jump from 600 away except the
		// 25% engage, which is for 170..330 only
		if in, ok := firstAct(b, g, 1, 30); ok && in.Skill {
			t.Errorf("%s: it jumped: %+v", name, in)
		}
	}
}

func TestSnorlaxDoesNotJumpWhenTheBallIsAlreadyOnTopOfIt(t *testing.T) {
	g := snorlaxFacing()
	g.Balls = []Ball{{K: ballElectro, Owner: 0, X: 840, Y: 250, DX: 1, HP: 30}} // 60 away: 0.15 s, the jump would be too late
	in, ok := firstAct(newBot(snorlax, 1), g, 1, 30)
	if ok && in.Skill {
		t.Fatalf("jumped when it could no longer get above the ball: %+v", in)
	}
}

func TestSnorlaxStepsAsideWhenItCannotJump(t *testing.T) {
	g := snorlaxFacing()
	g.P[1].JumpCD = 3
	g.Balls = []Ball{{K: ballElectro, Owner: 0, X: 640, Y: 250, DX: 1, HP: 30}}
	in, ok := firstAct(newBot(snorlax, 1), g, 1, 30)
	if ok || in.DY == 0 {
		t.Fatalf("decision = %+v (pressed %v), want a step out of the ball's path", in, ok)
	}
}

func TestSnorlaxSteersItsJumpAtTheOpponent(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].X, g.P[0].Y = 600, 400
	b := newBot(snorlax, 1)
	g.P[1].Z, g.P[1].VZ = 50, 100 // in the air
	in, _ := firstAct(b, g, 1, 8)
	if in.DX >= 0 || in.DY <= 0 {
		t.Fatalf("stick (%d,%d): the jump should head toward Pikachu, up and to the left", in.DX, in.DY)
	}
}

func TestSnorlaxPunchesRightAfterLanding(t *testing.T) {
	for seed := uint64(1); seed <= 40; seed++ { // not left to chance: every seed does it
		g := snorlaxFacing()
		g.P[0].X = 700 // 200 away
		b := newBot(snorlax, seed)
		g.P[1].Z, g.P[1].VZ = 50, -100
		for i := 0; i < 2*botEvery; i++ { // in the air: no skill keys
			if in := b.Decide(g, 1); hasAct(in) {
				t.Fatalf("pressed %+v in the air", in)
			}
		}
		g.P[1].Z, g.P[1].VZ = 0, 0 // down
		var in Input
		for i := 0; i < botEvery; i++ { // exactly one decision
			in = b.Decide(g, 1)
		}
		if !in.Punch || in.AimX > -0.99 {
			t.Fatalf("seed %d: decision = %+v, want an Ice Punch aimed at Pikachu", seed, in)
		}
	}
}

func TestSnorlaxPunchesOnlyInRange(t *testing.T) {
	g := snorlaxFacing() // 600 away
	b := newBot(snorlax, 1)
	b.comboT = 5
	if in, ok := firstAct(b, g, 1, 30); ok && in.Punch {
		t.Fatalf("punched from 600 away: %+v", in)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestSnorlaxBeamsAFrozenOpponentWhateverTheDistance(t *testing.T) {
	// Snorlax at 900; walking 100 a second it needs (d-150)/100 s to be point-blank, the opponent is frozen for 1.4
	for _, c := range []struct {
		name string
		d    float64
		beam bool    // the beam now (else it walks up)
		cold float64 // how long the opponent stays frozen (0 = 1.4)
	}{
		{"point-blank", 100, true, 0},
		{"it can walk there in time", 220, false, 0},
		{"it cannot walk there in time", 300, true, 0},
		{"far, but in reach of the beam", 500, true, 0},
		{"out of reach of the beam", 800, false, 0},
		{"almost thawed: still the beam, the punch landed", 100, true, 0.3},
	} {
		g := snorlaxFacing()
		g.cfg.Snorlax.WalkSpeed, g.cfg.Snorlax.HyperBeam.Length = 100, 650
		g.P[0].X, g.P[0].FrozenT = 900-c.d, max(c.cold, 1.4*float64(b2i(c.cold == 0)))
		g.P[1].PunchCD = 5
		in, ok := firstAct(newBot(snorlax, 1), g, 1, 30)
		if c.beam && (!ok || !in.Beam) {
			t.Errorf("%s: decision = %+v (pressed %v), want the Hyper Beam", c.name, in, ok)
		}
		if !c.beam && (ok || in.DX >= 0) {
			t.Errorf("%s: decision = %+v (pressed %v), want walking up to it", c.name, in, ok)
		}
	}
}

func TestSnorlaxDoesNotRootItselfWithABeamWhileParalyzed(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].X = 800 // right next to it
	g.P[1].ParalyzeT = 1.5
	if in, ok := firstAct(newBot(snorlax, 1), g, 1, 30); ok || in.DX != 0 || in.DY != 0 {
		t.Fatalf("decision = %+v (pressed %v): paralyzed, the beam would only leave it rooted for seconds more", in, ok)
	}
}

func TestAPikachuThatIsOnlyStandingThereIsNoThreatToSnorlax(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].X = 800 // close, with its dash ready
	b := newBot(snorlax, 1)
	for i := 0; i < botReact+1; i++ {
		b.observe(g, 1)
	}
	if th := b.look(g, 1).th; th.kind != thNone {
		t.Fatalf("threat %+v", th)
	}
	g.P[0].VoltLeft = 2 // in the middle of a chain it is
	b.observe(g, 1)
	for i := 0; i < botReact; i++ {
		b.observe(g, 1)
	}
	if th := b.look(g, 1).th; th.kind != thRush {
		t.Fatalf("threat %+v, want a rush", th)
	}
	g.P[0].FrozenT = 1 // but not when it is frozen
	for i := 0; i <= botReact; i++ {
		b.observe(g, 1)
	}
	if th := b.look(g, 1).th; th.kind != thNone {
		t.Fatalf("a frozen Pikachu is a threat: %+v", th)
	}
}

func TestSnorlaxLeadsTheIcePunchAtAMovingOpponent(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].X, g.P[0].Y = 700, 150 // 200 to the left; it walks to larger y, 5 px a tick
	b := newBot(snorlax, 1)
	for i := 0; i < 60; i++ {
		g.P[0].Y += 5
		in := b.Decide(g, 1)
		if !in.Punch {
			continue
		}
		seen := b.hist[0].foe // what the aim was made from
		directX, directY := unit(seen.X-g.P[1].X, seen.Y-g.P[1].Y)
		if in.AimX >= 0 || in.AimY < directY+0.05 {
			t.Fatalf("aim (%.2f,%.2f), straight at where Pikachu was seen is (%.2f,%.2f): it does not lead", in.AimX, in.AimY, directX, directY)
		}
		return
	}
	t.Fatal("it never punched")
}

func TestSnorlaxWalksUpToAFarOpponent(t *testing.T) {
	g := snorlaxFacing()
	in, _ := firstAct(newBot(snorlax, 1), g, 1, 8)
	if in.DX >= 0 {
		t.Fatalf("stick (%d,%d), want walking toward Pikachu on the left", in.DX, in.DY)
	}
}

func TestSnorlaxWalksOutOfAThunderShadow(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].ThunderLeft, g.P[0].ThunderIn = 3, 0.5
	g.P[0].ShadowX, g.P[0].ShadowY = 900, 200 // right on top of it
	in, ok := firstAct(newBot(snorlax, 1), g, 1, 30)
	if ok || in.DY <= 0 {
		t.Fatalf("decision = %+v (pressed %v), want a step away from the shadow (down: it is above)", in, ok)
	}
}

func TestSnorlaxJumpsWhenPikachuDashes(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].X = 800 // 100 away
	g.P[0].DashT, g.P[0].VoltLeft = 0.1, 2
	g.P[0].BallCD = 5
	in, ok := firstAct(newBot(snorlax, 1), g, 1, 30)
	if !ok || !in.Skill {
		t.Fatalf("decision = %+v (pressed %v), want a jump over the dash", in, ok)
	}
}

// ---- what makes it beatable ----

func TestSkillKeysArePressedForOneTickAndTheStickIsHeld(t *testing.T) {
	g := botDuel()
	b := newBot(pikachu, 1)
	pressed, held := 0, 0
	var stick [2]int
	for i := 0; i < 8*botEvery; i++ {
		in := b.Decide(g, 0)
		if hasAct(in) {
			pressed++
			if i%botEvery != botEvery-1 {
				t.Fatalf("a key was pressed on tick %d, which is not a decision tick", i)
			}
			g.P[0].BallCD = 0 // keep asking for the ball
			continue
		}
		if i >= botEvery && i%botEvery != botEvery-1 {
			if held == 0 {
				stick = [2]int{in.DX, in.DY}
			} else if stick != [2]int{in.DX, in.DY} {
				t.Fatalf("the stick changed between decisions: %v -> (%d,%d)", stick, in.DX, in.DY)
			}
			held++
		}
	}
	if pressed == 0 || pressed > 8 {
		t.Fatalf("pressed %d times in 8 decisions", pressed)
	}
}

func TestTheBotNoticesAThreatOnlyAfterItsReactionTime(t *testing.T) {
	g := snorlaxFacing()
	b := newBot(snorlax, 1)
	for i := 0; i < botReact+botEvery; i++ { // nothing to see
		b.Decide(g, 1)
	}
	g.Balls = []Ball{{K: ballElectro, Owner: 0, X: 640, Y: 250, DX: 1, HP: 30}}
	for i := 1; i <= botReact+2*botEvery; i++ {
		if in := b.Decide(g, 1); in.Skill {
			if i < botReact {
				t.Fatalf("it jumped %d ticks after the ball appeared, before it could have seen it", i)
			}
			return
		}
	}
	t.Fatal("it never reacted")
}

func TestOnlyTheCharactersWithABotCanBePlayedByTheComputer(t *testing.T) {
	for k := 0; k < kinds; k++ {
		if got, want := botCanPlay(k), k == pikachu || k == snorlax || k == chikorita || k == ash || k == machamp || k == charizard || k == vulpix || k == gengar || k == rowlet || k == jigglypuff || k == greninja || k == magikarp || k == golem || k == eevee; got != want {
			t.Errorf("botCanPlay(%d) = %v, want %v", k, got, want)
		}
	}
}

// ---- whole fights ----

// fight plays two bots to a finish (or the time limit) and says who won (-1 for neither) and how long it took.
func fight(cfg Config, seed uint64, a, b int, limit float64) (winner int, secs float64, g *Game) {
	g = duel(cfg, a, b)
	g.P[0].X, g.P[1].X = 700, 1300 // closer to the middle of the court than duel puts them
	g.Reset()
	bots := [2]*Bot{newBot(a, seed), newBot(b, seed+1000)}
	for t := 0.0; t < limit; t += dt {
		for i, bt := range bots {
			g.P[i].In = bt.Decide(g, i)
		}
		g.Step(dt)
		if w := g.Winner(); w >= 0 {
			return w, t, g
		}
	}
	return -1, limit, g
}

func TestBotsFightToAFinishWithoutGettingStuck(t *testing.T) {
	cfg, err := LoadConfig("config.json") // the numbers the game really runs with
	if err != nil {
		t.Fatal(err)
	}
	pairs := [][2]int{{pikachu, snorlax}, {snorlax, pikachu}, {pikachu, pikachu}, {snorlax, snorlax},
		{chikorita, snorlax}, {snorlax, chikorita}, {chikorita, pikachu}, {ash, pikachu}, {pikachu, ash}, {ash, snorlax}, {ash, chikorita}, {chikorita, ash}, {ash, ash}, {chikorita, chikorita},
		{charizard, pikachu}, {pikachu, charizard}, {charizard, snorlax}, {snorlax, charizard}, {charizard, chikorita}, {ash, charizard}, {charizard, charizard},
		{gengar, pikachu}, {pikachu, gengar}, {gengar, snorlax}, {snorlax, gengar}, {gengar, chikorita}, {gengar, ash}, {gengar, charizard}, {gengar, gengar},
		{chikorita, rowlet}, {rowlet, pikachu}, {pikachu, rowlet}, {rowlet, snorlax}, {snorlax, rowlet}, {rowlet, chikorita}, {rowlet, ash}, {ash, rowlet}, {rowlet, charizard}, {rowlet, gengar}, {rowlet, rowlet},
		{jigglypuff, pikachu}, {pikachu, jigglypuff}, {jigglypuff, snorlax}, {snorlax, jigglypuff}, {jigglypuff, gengar}, {rowlet, jigglypuff}, {jigglypuff, jigglypuff},
		{greninja, pikachu}, {pikachu, greninja}, {greninja, snorlax}, {snorlax, greninja}, {greninja, ash}, {greninja, gengar}, {greninja, greninja},
		{golem, pikachu}, {pikachu, golem}, {golem, snorlax}, {golem, charizard}, {golem, gengar}, {golem, rowlet}, {golem, golem},
		{eevee, pikachu}, {pikachu, eevee}, {eevee, snorlax}, {snorlax, eevee}, {eevee, gengar}, {eevee, rowlet}, {eevee, eevee}}
	for _, pr := range pairs {
		t.Run(NAMEOF[pr[0]]+"_vs_"+NAMEOF[pr[1]], func(t *testing.T) { // every pairing runs on its own: the games share nothing but the read-only config
			t.Parallel()
			wins, timeouts, total := [2]int{}, 0, 0.0
			const n = 10
			for seed := uint64(1); seed <= n; seed++ {
				w, secs, _ := fight(cfg, seed, pr[0], pr[1], 600)
				if w < 0 {
					timeouts++
					continue
				}
				wins[w]++
				total += secs
			}
			t.Logf("%s vs %s: wins %v, %d timeouts, %.0f s per finished fight", NAMEOF[pr[0]], NAMEOF[pr[1]], wins, timeouts, total/float64(n-timeouts+1))
			if timeouts > n/10 {
				t.Errorf("%v: %d of %d fights were still going after 600 s", pr, timeouts, n)
			}
		})
	}
}

var NAMEOF = [...]string{"Pikachu", "Snorlax", "Charizard", "Chikorita", "Vulpix", "Rowlet", "Magikarp", "Ash", "Machamp", "Gengar", "Jigglypuff", "Greninja", "Golem", "Eevee"}

// ---- in a room ----

// botRoom is a room with one person (slot idx) in it and no sockets.
func botRoom(idx int) *room {
	r := &room{g: NewGame(DefaultConfig()), winner: -1, pick: [2]int{-1, -1}}
	r.c[idx] = &client{send: make(chan []byte, 8)}
	r.running = true // the tests call step themselves
	return r
}

func TestAComputerOpponentStartsTheMatchAsSoonAsThePersonPicks(t *testing.T) {
	r := botRoom(0)
	if !r.setBot(0, snorlax) {
		t.Fatal("the computer was refused")
	}
	if r.pick[1] != snorlax || !r.present(1) || r.playing() {
		t.Fatalf("picks %v present %v playing %v", r.pick, r.present(1), r.playing())
	}
	if !r.choose(0, pikachu) || !r.playing() {
		t.Fatal("the match did not start when the person picked")
	}
	if r.g.P[0].Kind != pikachu || r.g.P[1].Kind != snorlax {
		t.Fatalf("kinds %d %d", r.g.P[0].Kind, r.g.P[1].Kind)
	}
}

func TestTheComputerPlaysItsSlot(t *testing.T) {
	r := botRoom(0)
	r.setBot(0, pikachu)
	r.choose(0, snorlax)
	x0 := r.g.P[1].X
	now := time.Now()
	for i := 0; i < 60; i++ {
		r.step(now)
	}
	if r.g.P[1].X == x0 && r.g.P[1].Y == r.g.court.Width/2 && len(r.g.Balls) == 0 {
		t.Fatal("the computer did nothing in two seconds")
	}
}

func TestTheComputerCanTakeEitherSlot(t *testing.T) {
	r := botRoom(1)
	if !r.setBot(1, pikachu) || r.bot[0] == nil || r.pick[0] != pikachu {
		t.Fatalf("bot %v pick %v", r.bot, r.pick)
	}
}

func TestTheComputerIsRefusedWhereItCannotPlay(t *testing.T) {
	r := botRoom(0)
	if r.setBot(0, gyarados) || r.bot[1] != nil { // a form, not a pick: the computer plays it only as a Magikarp that evolved
		t.Fatal("a character it cannot play was accepted")
	}
	r.c[1] = &client{send: make(chan []byte, 8)}
	if r.setBot(0, pikachu) {
		t.Fatal("it took the place of a person")
	}
	r.c[1] = nil
	r.setTeam(true)
	if r.setBot(0, pikachu) {
		t.Fatal("it joined a team match")
	}
	r.setTeam(false)
	r.setBot(0, pikachu)
	if r.setTeam(true) || r.team {
		t.Fatal("a team match was started with a computer in the room")
	}
	r.choose(0, snorlax)
	if r.setBot(0, snorlax) || r.setBot(0, -1) {
		t.Fatal("the computer was changed in the middle of a match")
	}
}

func TestTheComputerKeepsItsCharacterWhenEveryoneChoosesAgain(t *testing.T) {
	r := botRoom(0)
	r.setBot(0, snorlax)
	r.choose(0, pikachu)
	r.g.P[1].HP = 0
	r.step(time.Now()) // a result
	if !r.repick() {
		t.Fatal("repick refused")
	}
	if r.pick != [2]int{-1, snorlax} || r.playing() {
		t.Fatalf("picks %v playing %v", r.pick, r.playing())
	}
	r.setSize(3)
	if r.pick[1] != snorlax {
		t.Fatalf("a change of team size took the computer's pick: %v", r.pick)
	}
	r.choose(0, snorlax)
	if !r.playing() || r.g.P[0].HP <= 0 || r.g.P[1].HP <= 0 {
		t.Fatal("the next match did not start fresh")
	}
}

func TestTheComputerCanBeSentAway(t *testing.T) {
	r := botRoom(0)
	r.setBot(0, snorlax)
	if !r.setBot(0, -1) || r.present(1) || r.pick[1] != -1 {
		t.Fatalf("bot %v pick %v", r.bot, r.pick)
	}
}

func TestAPersonJoiningTakesTheComputersPlace(t *testing.T) {
	h := newHub(DefaultConfig())
	c0 := &client{send: make(chan []byte, 8)}
	r, idx, ok := h.join(modeWeb, c0)
	if !ok || idx != 0 {
		t.Fatal("first join failed")
	}
	r.mu.Lock()
	r.setBot(0, snorlax)
	r.choose(0, pikachu)
	r.mu.Unlock()
	c1 := &client{send: make(chan []byte, 8)}
	r2, idx2, ok := h.join(modeWeb, c1)
	if !ok || r2 != r || idx2 != 1 {
		t.Fatalf("second person: room same %v slot %d ok %v", r2 == r, idx2, ok)
	}
	if r.bot[1] != nil || r.pick[1] != -1 || r.playing() {
		t.Fatalf("the computer stayed: bot %v pick %v playing %v", r.bot, r.pick, r.playing())
	}
	if r3, idx3, ok := h.join(modeWeb, &client{send: make(chan []byte, 8)}); !ok || r3 == r || idx3 != 0 {
		t.Fatalf("a third person: ok %v, same room %v, slot %d: it should open a room of its own", ok, r3 == r, idx3)
	}
}

func TestTheRoomIsGoneWhenTheOnlyPersonLeaves(t *testing.T) {
	h := newHub(DefaultConfig())
	r, idx, _ := h.join(modeWeb, &client{send: make(chan []byte, 8)})
	r.mu.Lock()
	r.setBot(idx, snorlax)
	r.choose(idx, pikachu)
	r.mu.Unlock()
	h.leave(r, idx)
	if len(h.rooms) != 0 {
		t.Fatal("a room with only a computer in it stayed")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.playing() {
		t.Fatal("the match would carry on with nobody in the room")
	}
}

func TestTheLobbyTellsWhoTheComputerIs(t *testing.T) {
	r := botRoom(0)
	r.setBot(0, snorlax)
	r.broadcastLobby()
	var m struct {
		Here  [2]bool `json:"here"`
		Bot   [2]int  `json:"bot"`
		Picks [2]int  `json:"picks"`
	}
	if err := json.Unmarshal(<-r.c[0].send, &m); err != nil {
		t.Fatal(err)
	}
	if m.Here != [2]bool{true, true} || m.Bot != [2]int{-1, snorlax} || m.Picks != [2]int{-1, snorlax} {
		t.Fatalf("lobby %+v", m)
	}
}

// ---- keeping out of the way of arrows, tornados and ice storms ----

func liveConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Terrain.Lava.Count, cfg.Terrain.Water.Count, cfg.Terrain.Rock.Count = 0, 0, 0
	cfg.Terrain.Mix = nil // scripted scenes reason about bare ground; the random court has its own tests
	return cfg
}

// survive plays the bot in slot me for secs against a scene that otherwise sits still, and says how much HP it lost.
func survive(g *Game, b *Bot, me int, secs float64) int {
	hp := g.P[me].HP
	for t := 0.0; t < secs; t += dt {
		g.P[me].In = b.Decide(g, me)
		g.Step(dt)
	}
	return hp - g.P[me].HP
}

func TestTheBotFindsTheGapInAVolleyOfArrows(t *testing.T) {
	cfg := liveConfig(t)
	for _, kind := range []int{pikachu, snorlax} {
		for _, spent := range []bool{false, true} { // with the dash / the jump ready, and with it spent: then it has to walk
			lost := 0
			for seed := uint64(1); seed <= 10; seed++ {
				g := duel(cfg, kind, rowlet)
				g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 700, 450, 1100, 450
				g.P[1].ArrowT = dt // the volley leaves on the next tick, fanned around where the bot stands
				if spent {
					g.P[0].DashCD, g.P[0].JumpCD = 99, 99
				}
				lost += survive(g, newBot(kind, seed), 0, 3)
			}
			if lost > 0 {
				t.Errorf("%s (skill spent %v) lost %d HP over 10 volleys of arrows", NAMEOF[kind], spent, lost)
			}
		}
	}
}

func TestSafeDirLeavesTheCourseOfEveryArrowInAVolley(t *testing.T) {
	cfg := liveConfig(t)
	cfg.Pikachu.Radius = 12 // pinned: at the live radius the volley's gap is narrower than the body
	g := duel(cfg, pikachu, rowlet)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 700, 450, 1100, 450
	g.P[1].ArrowT = dt
	g.Step(dt) // the volley leaves, fanned around where Pikachu stands
	b := newBot(pikachu, 1)
	for i := 0; i <= botReact; i++ {
		b.observe(g, 0)
	}
	c := b.look(g, 0)
	ar := cfg.Rowlet.Arrows
	// touches reports whether walking (ux, uy) for botHorizon seconds meets one of the arrows, flying straight.
	touches := func(ux, uy float64) bool {
		speed := cfg.walkSpeedOf(pikachu)
		for tt := 0.0; tt <= botHorizon; tt += 0.005 {
			x, y := g.P[0].X+ux*speed*tt, g.P[0].Y+uy*speed*tt
			for _, bl := range g.Balls {
				if bl.K == ballArrow && math.Hypot(x-(bl.X+bl.DX*ar.Speed*tt), y-(bl.Y+bl.DY*ar.Speed*tt)) <= ar.Radius+cfg.Pikachu.Radius {
					return true
				}
			}
		}
		return false
	}
	if !touches(0, 0) {
		t.Fatal("the scene does not threaten a Pikachu that stands still")
	}
	if ux, uy := c.safeDir(c.hazards()); touches(ux, uy) {
		t.Fatalf("safeDir chose (%.2f,%.2f), which runs into an arrow", ux, uy)
	}
}

// A bot that walks faster than the tornado gets away from it altogether. One that is slower (Snorlax, against a tornado at 150) cannot
// outrun it, so there the test is that it still walks away and so holds out far longer than a body that stands still would.
func TestTheBotWalksAwayFromATornado(t *testing.T) {
	cfg := liveConfig(t)
	tn := cfg.Rowlet.Tornado
	const standStillCaughtAt = 1.0 // a body that does not move is taken by the tornado well before this (about 0.7 s)
	for _, kind := range []int{pikachu, snorlax} {
		faster := cfg.walkSpeedOf(kind) >= tn.Speed
		for seed := uint64(1); seed <= 10; seed++ {
			g := duel(cfg, kind, rowlet)
			g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 700, 450, 1500, 450
			g.Balls = []Ball{{K: ballTornado, Owner: 1, HP: tn.HP, Left: tn.Distance, Life: tn.Duration, X: 900, Y: 450}}
			b := newBot(kind, seed)
			caught, hp0 := -1.0, g.P[0].HP
			for tt := 0.0; tt < 8; tt += dt {
				g.P[0].In = b.Decide(g, 0)
				g.Step(dt)
				if g.P[0].Held && caught < 0 {
					caught = tt
				}
			}
			switch {
			case faster && (caught >= 0 || g.P[0].HP < hp0):
				t.Fatalf("%s seed %d: caught at %.2fs, lost %d HP (it is faster than the tornado, so it should get away)", NAMEOF[kind], seed, caught, hp0-g.P[0].HP)
			case !faster && caught >= 0 && caught < 3*standStillCaughtAt:
				t.Fatalf("%s seed %d: caught at %.2fs, no later than a body standing still would be: it did not walk away", NAMEOF[kind], seed, caught)
			}
		}
	}
}

func TestSnorlaxWalksOutOfAnIceStorm(t *testing.T) {
	cfg := liveConfig(t)
	is := cfg.Vulpix.IceStorm
	// the storm starts this far from Snorlax: just outside its edge, then right on top of it. Standing still
	// would take every strike (is.Strikes of them); Snorlax is faster than the storm, so it gets away.
	for _, c := range []struct {
		d    float64
		hits int // the most strikes it may take
	}{{250, 0}, {100, 4}} {
		g := duel(cfg, snorlax, vulpix)
		g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 800, 450, 1400, 450
		g.P[1].StormLeft, g.P[1].StormIn, g.P[1].StormX, g.P[1].StormY = is.Strikes, is.Interval, 800+c.d, 450
		lost := survive(g, newBot(snorlax, 1), 0, float64(is.Strikes)*is.Interval+1)
		if lost > c.hits*is.Damage {
			t.Errorf("storm %v away: lost %d HP, want at most %d strikes (%d)", c.d, lost, c.hits, c.hits*is.Damage)
		}
	}
}

func TestTheBotDoesNotRootItselfWhileArrowsAreBeingAimed(t *testing.T) {
	cfg := liveConfig(t)
	for _, kind := range []int{pikachu, snorlax} {
		g := duel(cfg, kind, rowlet)
		g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 800, 450, 1100, 450 // 300 apart: in range of the punch, and of the ball once Pikachu may throw
		g.P[1].ArrowT = 1
		b := newBot(kind, 1)
		b.comboT = 5
		if in, ok := firstAct(b, g, 0, 30); ok && (in.Ball || in.Thunder || in.Punch || in.Beam) {
			t.Errorf("%s pressed %+v while the volley was being aimed", NAMEOF[kind], in)
		}
	}
}

// ---- matchmaking: nobody picks a room ----

func person() *client { return &client{send: make(chan []byte, 8)} }

func TestWhoeverIsAloneGetsTheNextPlayerAndThenTheRoomIsFull(t *testing.T) {
	h := newHub(DefaultConfig())
	a, ai, _ := h.join(modeWeb, person())
	b, bi, _ := h.join(modeWeb, person())
	c, ci, _ := h.join(modeWeb, person())
	d, di, _ := h.join(modeWeb, person())
	e, ei, _ := h.join(modeWeb, person())
	if a != b || ai != 0 || bi != 1 {
		t.Fatalf("the second player should join the first's room as slot 1 (same room %v, slots %d %d)", a == b, ai, bi)
	}
	if c == a || ci != 0 || d != c || di != 1 {
		t.Fatalf("the third opens a room, the fourth joins it (c same as a %v, slots %d %d, d same as c %v)", c == a, ci, di, d == c)
	}
	if e == a || e == c || ei != 0 || len(h.rooms) != 3 {
		t.Fatalf("the fifth opens a third room (%d rooms, slot %d)", len(h.rooms), ei)
	}
}

func TestTheLongestWaitingRoomIsFilledFirstAndOwnViewBreaksTies(t *testing.T) {
	h := newHub(DefaultConfig())
	a, ai, _ := h.join(modeMobile, person())
	_, _, _ = h.join(modeWeb, person()) // pairs with a
	c, ci, _ := h.join(modeWeb, person())
	_, _, _ = h.join(modeMobile, person()) // pairs with c
	h.leave(a, ai)
	h.leave(c, ci) // both rooms have one person left: a's opened from a phone, c's from the web, a's the older
	if a.mode != modeMobile || c.mode != modeWeb || a.n >= c.n {
		t.Fatalf("the scene is not what the test needs: %v %v %d %d", a.mode, c.mode, a.n, c.n)
	}
	if r, _, _ := h.join(modeWeb, person()); r != c {
		t.Fatal("a player on the web should be put in the room opened from the web, although the other waited longer")
	}
	if r, _, _ := h.join(modeWeb, person()); r != a {
		t.Fatal("the next one has no room of its own view to pick, so it goes to the one that is left")
	}
}

func TestOfTwoWaitingRoomsTheOlderIsFilledFirst(t *testing.T) {
	h := newHub(DefaultConfig())
	a, ai, _ := h.join(modeWeb, person())
	h.join(modeWeb, person())
	c, ci, _ := h.join(modeWeb, person())
	h.join(modeWeb, person())
	h.leave(a, ai)
	h.leave(c, ci)
	for i, want := range []*room{a, c} {
		if r, _, _ := h.join(modeWeb, person()); r != want {
			t.Fatalf("newcomer %d went to the wrong room (the older one first)", i)
		}
	}
}

func TestMatchingEndsTheGameAgainstTheComputer(t *testing.T) {
	h := newHub(DefaultConfig())
	r, idx, _ := h.join(modeWeb, person())
	r.mu.Lock()
	r.setBot(idx, snorlax)
	r.choose(idx, pikachu)
	if !r.playing() || r.bot[1-idx] == nil {
		t.Fatal("the match against the computer did not start")
	}
	r.mu.Unlock()
	r2, _, _ := h.join(modeWeb, person())
	r.mu.Lock()
	defer r.mu.Unlock()
	if r2 != r || r.bot[0] != nil || r.bot[1] != nil || r.playing() {
		t.Fatalf("the newcomer should take the computer's place and send both to the lobby (bot %v, playing %v)", r.bot, r.playing())
	}
	if r.setBot(idx, snorlax) {
		t.Fatal("the computer was allowed back with two people in the room")
	}
}

func TestARoomWithOnlyTheComputerLeftIsGoneSoNobodyIsMatchedWithIt(t *testing.T) {
	h := newHub(DefaultConfig())
	r, idx, _ := h.join(modeWeb, person())
	r.mu.Lock()
	r.setBot(idx, snorlax)
	r.mu.Unlock()
	h.leave(r, idx)
	if r2, _, _ := h.join(modeWeb, person()); r2 == r {
		t.Fatal("a newcomer was put in a room nobody is in")
	}
}

// ---- the bots meet Gyarados ----

func TestBotsTreatGyaradosBeamLikeSnorlaxsAndAStunnedOpponentAsRooted(t *testing.T) {
	g := botDuel() // Pikachu (slot 0) against the foe in slot 1
	g.P[1].Kind = gyarados
	g.P[0].X = 600
	g.P[1].BeamT, g.P[1].BeamX, g.P[1].BeamY = 0.5, -1, 0
	b := newBot(pikachu, 1)
	for i := 0; i <= botReact; i++ {
		b.observe(g, 0)
	}
	if th := b.look(g, 0).th; th.kind != thBeam {
		t.Fatalf("threat %+v, want the beam of a Gyarados to be dodged like a Snorlax's", th)
	}

	g = botDuel()
	g.P[1].StunT = 1
	b = newBot(pikachu, 1)
	for i := 0; i <= botReact; i++ {
		b.observe(g, 0)
	}
	if rf := b.look(g, 0).rootedFor(); rf < 0.99 {
		t.Fatalf("rootedFor = %v, a stunned opponent cannot walk for a second", rf)
	}
}

func TestBotsJudgeAGyaradosBeamByItsOwnLength(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Gyarados.HyperBeam.Length = 100 // Snorlax's is 450
	g := duel(cfg, pikachu, magikarp)
	g.P[1].Kind = gyarados
	g.P[0].X, g.P[1].X = 600, 900 // 300 apart, along the beam
	g.P[1].BeamT, g.P[1].BeamX, g.P[1].BeamY = 0.5, -1, 0
	b := newBot(pikachu, 1)
	for i := 0; i <= botReact; i++ {
		b.observe(g, 0)
	}
	if th := b.look(g, 0).th; th.kind == thBeam {
		t.Fatalf("threat %+v: a beam 100 long does not reach 300 away", th)
	}
}

func TestBotsStepOutOfAWarnedTailWhipFan(t *testing.T) {
	cfg := DefaultConfig()
	g := duel(cfg, pikachu, magikarp)
	g.P[1].Kind = gyarados
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 700, 450, 600, 450 // 100 away, in a fan along (1,0)
	g.P[1].TailT, g.P[1].TailX, g.P[1].TailY = 0.4, 1, 0
	b := newBot(pikachu, 1)
	for i := 0; i <= botReact; i++ {
		b.observe(g, 0)
	}
	if th := b.look(g, 0).th; th.kind != thPunch || th.eta > 0.4+1e-9 || th.ax <= 0 {
		t.Fatalf("threat %+v, want the fan of a winding-up whip, with away (+x) the way out", th)
	}
	g.P[0].Y = 450 + 250 // far to the side of the fan: nothing to fear
	b = newBot(pikachu, 1)
	for i := 0; i <= botReact; i++ {
		b.observe(g, 0)
	}
	if th := b.look(g, 0).th; th.kind == thPunch {
		t.Fatalf("threat %+v for a bot standing well outside the fan", th)
	}
}

// ---- a tree coming down ----

// treeFall is the bot (slot 0, `kind`) against an Ash in slot 1 at (1300, 450) that has its tree up and facing the bot's side of the
// court, held up (a moment more, then the swing).
func treeFall(cfg Config, kind int) *Game {
	g := duel(cfg, kind, ash)
	g.P[1].X, g.P[1].Y = 1300, 450
	g.P[1].TreePhase, g.P[1].TreeT, g.P[1].TreeX, g.P[1].TreeY = treeSmash, 0.6, -1, 0
	return g
}

func TestTheBotLeavesTheCanopyAsWellAsTheTrunkOfATree(t *testing.T) {
	cfg := DefaultConfig()
	ts := cfg.Ash.TreeSlam
	for name, off := range map[string]float64{"trunk": ts.TrunkLength * 0.4, "canopy": ts.TrunkLength + ts.LeafRadius*0.8} {
		for _, kind := range []int{pikachu, snorlax, chikorita, ash} {
			for seed := uint64(1); seed <= 5; seed++ {
				g := treeFall(cfg, kind)
				g.P[0].X, g.P[0].Y = 1300-off, 450
				if !treeHits(1300, 450, -1, 0, g.P[0].X, g.P[0].Y, g.radius(0), ts.TrunkLength, ts.TrunkWidth, ts.LeafRadius, ts.LeafAngle) {
					t.Fatalf("%s: the scene is not under the tree", name)
				}
				b := newBot(kind, seed)
				for i := 0; i < 8; i++ { // let it see the scene
					b.observe(g, 0)
				}
				if th := b.look(g, 0).th; th.kind != thTree {
					t.Fatalf("%s %s: threat %+v, want the tree", name, NAMEOF[kind], th)
				}
				if lost := survive(g, b, 0, 1); lost > 0 {
					t.Fatalf("%s %s seed %d: lost %d HP standing in the %s of the tree", name, NAMEOF[kind], seed, lost, name)
				}
			}
		}
	}
}

func TestTheBotIgnoresATreeThatWillNotTouchIt(t *testing.T) {
	cfg := DefaultConfig()
	g := treeFall(cfg, pikachu)
	g.P[0].X, g.P[0].Y = 1300-cfg.Ash.TreeSlam.TrunkLength*0.4, 450+cfg.Ash.TreeSlam.TrunkWidth+120 // beside the trunk, clear of it
	b := newBot(pikachu, 1)
	for i := 0; i < 8; i++ {
		b.observe(g, 0)
	}
	if th := b.look(g, 0).th; th.kind == thTree {
		t.Fatalf("threat %+v: it is clear of the tree", th)
	}
}

// ---- Chikorita ----

func chikoritaDuel() *Game {
	g := duel(DefaultConfig(), chikorita, pikachu)
	g.P[0].X, g.P[1].X = 900, 1100
	return g
}

func TestChikoritaCatchesACloseOpponentInTheVines(t *testing.T) {
	g := chikoritaDuel()
	g.P[1].X = 1020 // 120 away: inside the vines' length
	g.P[0].LeafCD, g.P[0].RazorCD = 99, 99
	if in, ok := firstAct(newBot(chikorita, 1), g, 0, 60); !ok || !in.Vine {
		t.Fatalf("decision = %+v (pressed %v), want the Vine Whip", in, ok)
	}
}

func TestChikoritaScattersLeavesFromAMiddleDistance(t *testing.T) {
	g := chikoritaDuel()
	g.P[1].X = 1300 // 400 away: too far for the vines
	g.P[0].LeafCD = 99
	if in, ok := firstAct(newBot(chikorita, 1), g, 0, 60); !ok || !in.Razor {
		t.Fatalf("decision = %+v (pressed %v), want the Razor Leaf", in, ok)
	}
}

func TestChikoritaHopsAtAnOpponentWithTheLeafSlash(t *testing.T) {
	g := chikoritaDuel()
	g.P[1].X = 1200 // 300 away: a hop reaches it
	g.P[0].RazorCD, g.P[0].VineCD = 99, 99
	in, ok := firstAct(newBot(chikorita, 1), g, 0, 200)
	if !ok || !in.Skill || in.DX <= 0 {
		t.Fatalf("decision = %+v (pressed %v), want a hop toward the opponent", in, ok)
	}
}

func TestChikoritaDoesNotRootItselfWithTheVinesWhileLeavesComeAtIt(t *testing.T) {
	g := chikoritaDuel()
	cfg := g.cfg
	g.P[0].LeafCD, g.P[0].RazorCD = 99, 99
	g.Balls = []Ball{{K: ballElectro, Owner: 1, X: 1000, Y: 250, DX: -1, HP: cfg.Pikachu.ElectroBall.HP}}
	g.P[1].BallCD = 99
	b := newBot(chikorita, 1)
	for i := 0; i < 8; i++ {
		b.observe(g, 0)
	}
	for i := 0; i < 40; i++ {
		if in := b.Decide(g, 0); in.Vine {
			t.Fatal("it started the vines with a ball on its way")
		}
	}
}

// ---- Ash ----

func ashDuel() *Game {
	g := duel(DefaultConfig(), ash, snorlax)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 900, 500, 1000, 500
	g.P[1].JumpCD = 99 // the dummy does nothing
	return g
}

func TestAshThrowsAVolleyAtAnOpponentInReachAndKeepsClosingInWhileItGoes(t *testing.T) {
	g := ashDuel()
	g.P[1].X = g.P[0].X + 120
	g.P[0].RockCD, g.P[0].TreeCD, g.P[0].KickCD = 99, 99, 99
	in, ok := firstAct(newBot(ash, 1), g, 0, 300)
	if !ok || !in.Volley {
		t.Fatalf("decision = %+v (pressed %v), want the volley on an opponent in reach", in, ok)
	}
	g.P[0].CvLeft = 3
	b := newBot(ash, 1)
	for n := 0; n < 20; n++ {
		if in := b.Decide(g, 0); in.Volley || in.DX < 0 || (n > 8 && in.DX <= 0) {
			t.Fatalf("decision = %+v mid-volley, want the stick on the opponent and no new press", in)
		}
	}
}

func TestAshBotKeepsStillWhileItsSkillsMoveIt(t *testing.T) {
	g := ashDuel()
	g.P[0].CometT = 0.5
	in := newBot(ash, 1)
	for i := 0; i < 8; i++ {
		in.observe(g, 0)
	}
	if got := in.ash(in.look(g, 0)); got.DX != 0 || got.DY != 0 || hasAct(got) {
		t.Fatalf("decision = %+v while the flurry runs", got)
	}
}

// ---- Charizard ----

func charizardDuel() *Game {
	g := duel(DefaultConfig(), charizard, snorlax)
	g.P[0].X, g.P[1].X = 700, 950
	g.P[1].JumpCD = 99
	return g
}

func TestCharizardTossesAnOpponentWithinTheRunsReach(t *testing.T) {
	g := charizardDuel()
	g.P[0].BreathCD, g.P[0].FlyCD = 99, 99
	in, ok := firstAct(newBot(charizard, 1), g, 0, 200)
	if !hasToss(in) || !ok {
		t.Fatalf("decision = %+v (pressed %v), want the Seismic Toss", in, ok)
	}
	if in.AimX <= 0 {
		t.Fatalf("aim %v,%v: it should be at the opponent (+x)", in.AimX, in.AimY)
	}
}

func hasToss(in Input) bool { return in.Toss }

func TestCharizardDoesNotTossAnOpponentOutOfTheRunsReach(t *testing.T) {
	g := charizardDuel()
	g.P[1].X = 700 + g.cfg.Charizard.SeismicToss.Length + 300
	g.P[0].BreathCD, g.P[0].FlyCD = 99, 99
	b := newBot(charizard, 1)
	for i := 0; i < 80; i++ {
		if in := b.Decide(g, 0); in.Toss {
			t.Fatal("it tossed at an opponent the run cannot reach")
		}
	}
}

func TestCharizardBreathesFireFromADistanceAndKeepsWalking(t *testing.T) {
	g := charizardDuel()
	g.P[1].X = 700 + 400
	g.P[0].TossCD, g.P[0].FlyCD = 99, 99
	b := newBot(charizard, 1)
	for i := 0; i < 200; i++ {
		if in := b.Decide(g, 0); in.Fire {
			if in.DX == 0 && in.DY == 0 {
				t.Fatalf("decision %+v: it should walk while it breathes", in)
			}
			return
		}
	}
	t.Fatal("it never breathed fire at an opponent 400 away")
}

func TestTheBotWalksOutOfBurningGround(t *testing.T) {
	cfg := DefaultConfig()
	ts := cfg.Charizard.SeismicToss
	for _, kind := range []int{pikachu, snorlax, chikorita, charizard} {
		g := duel(cfg, kind, charizard)
		g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 800, 450, 1600, 450
		g.Fires = []FireZone{{Owner: 1, X: 800, Y: 450, R: ts.FireRadius, Left: 6}}
		b := newBot(kind, 1)
		for i := 0; i < 8; i++ {
			b.observe(g, 0)
		}
		if th := b.look(g, 0).th; th.kind != thFire {
			t.Fatalf("%s: threat %+v, want burning ground", NAMEOF[kind], th)
		}
		hp := g.P[0].HP
		survive(g, b, 0, 4)
		if math.Hypot(g.P[0].X-800, g.P[0].Y-450) <= ts.FireRadius {
			t.Fatalf("%s is still standing in the fire", NAMEOF[kind])
		}
		if lost := hp - g.P[0].HP; lost > 3*ts.FireDamage {
			t.Fatalf("%s took %d from the fire, want it to step out within a burn or two", NAMEOF[kind], lost)
		}
	}
}

// ---- Gengar ----

func gengarDuel() *Game {
	g := duel(DefaultConfig(), gengar, snorlax)
	g.P[0].X, g.P[1].X = 700, 1000
	g.P[1].JumpCD = 99
	return g
}

func TestGengarLobsAShadowBallAtWhereAMovingOpponentWillBe(t *testing.T) {
	g := gengarDuel()
	g.P[0].GFireCD, g.P[0].SneakCD = 99, 99
	b := newBot(gengar, 1)
	in, ok := firstAct(b, g, 0, 200)
	if !ok || !in.SBall {
		t.Fatalf("decision %+v (pressed %v), want a Shadow Ball", in, ok)
	}
	if in.CastX <= 0 || math.Hypot(in.CastX, in.CastY) > 1+1e-9 {
		t.Fatalf("cast %v,%v: want towards the opponent (+x) and at most as long as 1", in.CastX, in.CastY)
	}
}

func TestGengarLetsOutGhostFireOnAnOpponentWithinTheRing(t *testing.T) {
	g := gengarDuel()
	g.P[1].X = 700 + 150
	g.P[0].SBallCD, g.P[0].SneakCD = 99, 99
	if in, ok := firstAct(newBot(gengar, 1), g, 0, 200); !ok || !in.GFire {
		t.Fatalf("decision %+v (pressed %v), want Ghost Fire", in, ok)
	}
}

func TestGengarGoesUnderTheGroundFromABallAboutToHitIt(t *testing.T) {
	g := duel(DefaultConfig(), gengar, pikachu)
	g.P[0].X, g.P[1].X = 700, 1300
	g.P[0].GFireCD, g.P[0].SBallCD = 99, 99
	g.Balls = []Ball{{K: ballElectro, Owner: 1, X: 850, Y: 250, DX: -1, HP: g.cfg.Pikachu.ElectroBall.HP}}
	b := newBot(gengar, 1)
	for i := 0; i < 8; i++ {
		if in := b.Decide(g, 0); in.Skill {
			return
		}
	}
	t.Fatal("it did not slip under the ground from a ball a few steps away")
}

func TestGengarUnderTheGroundWalksAtTheOpponentAndUsesNoSkillOutOfFireRange(t *testing.T) {
	g := gengarDuel()
	g.P[0].SneakT = 2
	g.P[0].Z = g.cfg.Gengar.ShadowSneak.Height
	b := newBot(gengar, 1)
	for i := 0; i < 40; i++ {
		in := b.Decide(g, 0)
		if hasAct(in) {
			t.Fatalf("decision %+v under the ground, want only the stick", in)
		}
		if i > 8 && in.DX <= 0 {
			t.Fatalf("stick %+v, want it walking at the opponent (+x)", in)
		}
	}
}

func TestGengarUnderTheGroundLetsOutGhostFireAtOnceOnAnOpponentWithinTheRingButNotOnCooldown(t *testing.T) {
	for _, cd := range []float64{0, 99} {
		g := gengarDuel()
		g.P[1].X = 700 + 150
		g.P[0].SneakT, g.P[0].GFireCD = 2, cd
		g.P[0].Z = g.cfg.Gengar.ShadowSneak.Height
		b := newBot(gengar, 1)
		in, ok := firstAct(b, g, 0, 8) // no dice: at its first decision once it is ready
		if ok != (cd == 0) || in.GFire != ok {
			t.Fatalf("cooldown %v: decision %+v (pressed %v), want Ghost Fire only when ready", cd, in, ok)
		}
		if in.Skill || in.SBall || in.Ult {
			t.Fatalf("decision %+v under the ground, want nothing but Ghost Fire", in)
		}
	}
}

// A Vulpix bot that casts the Freeze Beam steers its end onto the opponent, which stops it, takes its hits and is frozen.
func TestVulpixBotFreezesTheOpponentWithTheBeamEvenWhenItMovesAcrossIt(t *testing.T) {
	cfg := liveConfig(t)
	fb := cfg.Vulpix.FreezeBeam
	frozen := 0
	for _, side := range []float64{0, 120, -120} { // the opponent straight ahead, and off to either side of the beam's first aim
		g := duel(cfg, vulpix, snorlax)
		g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 600, 450, 1000, 450+side
		b := newBot(vulpix, 3)
		b.comboT = 5
		for k := 0; k < int(fb.ControlDuration*tickRate)+60 && g.P[1].FrozenT == 0; k++ {
			g.P[0].In = b.Decide(g, 0)
			if g.P[0].FBeamT == 0 && g.P[0].FBeamCD == 0 { // make the cast certain: the dice are not what is tested
				g.P[0].In = Input{Freeze: true, AimX: 1, AimY: 0}
			}
			g.Step(dt)
		}
		if g.P[1].FrozenT > 0 {
			frozen++
		} else {
			t.Errorf("opponent %v off the line: not frozen, HP %d of %d", side, g.P[1].HP, g.maxHP(1))
		}
	}
	if frozen != 3 {
		t.Fatalf("frozen in %d of 3 scenes", frozen)
	}
}

// The stick moves the beam's end toward the opponent from where the end is, not from where Vulpix stands, in the exact direction;
// once the end is on the opponent the stick rests.
func TestVulpixBotSteersTheBeamsEndNotItsBody(t *testing.T) {
	cfg := liveConfig(t)
	g := duel(cfg, vulpix, snorlax)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 600, 450, 700, 450
	g.P[0].FBeamT, g.P[0].FBeamX, g.P[0].FBeamY = 3, 700, 150 // the end is far above the opponent; Vulpix faces it straight on
	b := newBot(vulpix, 1)
	in := b.Decide(g, 0)
	if in.DX != 0 || in.DY != 1 || in.AimY < 0.9 {
		t.Fatalf("stick (%d,%d) aim (%v,%v), want down: the end must come down onto the opponent", in.DX, in.DY, in.AimX, in.AimY)
	}
	g.P[0].FBeamX, g.P[0].FBeamY = 700, 450
	if in = b.Decide(g, 0); in.DX != 0 || in.DY != 0 {
		t.Fatalf("stick (%d,%d), want it at rest while the end is on the opponent", in.DX, in.DY)
	}
}

// An opponent that strafes across the beam is led: the end goes where it will be, so the beam keeps hitting until it freezes.
func TestVulpixBotKeepsTheBeamOnAnOpponentThatStrafes(t *testing.T) {
	cfg := liveConfig(t)
	fb := cfg.Vulpix.FreezeBeam
	for _, speed := range []float64{150, 250} {
		g := duel(cfg, vulpix, snorlax)
		g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 500, 450, 900, 300
		b := newBot(vulpix, 5)
		dir := 1.0
		for k := 0; k < int(fb.ControlDuration*tickRate) && g.P[1].FrozenT == 0; k++ {
			g.P[0].In = b.Decide(g, 0)
			if g.P[0].FBeamT == 0 && g.P[0].FBeamCD == 0 {
				g.P[0].In = Input{Freeze: true, AimX: 1}
			}
			if g.P[1].Y > 600 || g.P[1].Y < 300 {
				dir = -dir
			}
			g.P[1].Y += dir * speed * dt // walks across the beam without stopping
			g.Step(dt)
		}
		if g.P[1].FrozenT == 0 {
			t.Errorf("a foe strafing at %v/s was not frozen: HP %d of %d", speed, g.P[1].HP, g.maxHP(1))
		}
	}
}

func TestGengarBecomesGigantamaxWhenChargedAndTheOpponentIsInReach(t *testing.T) {
	g := gengarDuel()
	g.P[0].Charge = g.cfg.Gengar.Ultimate.Max
	if in, ok := firstAct(newBot(gengar, 1), g, 0, 200); !ok || !in.Ult {
		t.Fatalf("decision %+v (pressed %v), want the ultimate", in, ok)
	}
	g.P[0].Charge = 0
	if in, ok := firstAct(newBot(gengar, 1), g, 0, 200); ok && in.Ult {
		t.Fatal("it used the ultimate without the charge")
	}
}
func TestTheGigantamaxGengarLicksADistantFoeAndNeverSneaksWithTheMainButton(t *testing.T) {
	g := gengarDuel()
	g.P[0].GmaxT = 50
	g.P[1].X = g.P[0].X + 300
	g.P[0].GFireCD, g.P[0].DevourCD = 99, 99
	in, ok := firstAct(newBot(gengar, 1), g, 0, 200)
	if !ok || !in.Skill || in.SBall || in.Ult {
		t.Fatalf("decision %+v (pressed %v), want the Lick on the main button", in, ok)
	}
	g.P[0].LickCD = 99
	g.P[0].SneakCD = 0
	b := newBot(gengar, 1)
	for n := 0; n < 100; n++ {
		if in := b.Decide(g, 0); in.Skill && g.P[0].LickCD > 0 {
			t.Fatal("with the Lick cooling down it pressed the main button as if it would sneak")
		}
	}
}
func TestTheGigantamaxGengarDevoursAFoeInsideThePullButOutsideTheSilence(t *testing.T) {
	g := gengarDuel()
	g.P[0].GmaxT = 50
	g.P[0].LickCD, g.P[0].GFireCD = 99, 99
	g.P[1].X = g.P[0].X + (g.cfg.Gengar.Gigantamax.Devour.GravityRadius+g.cfg.Gengar.Gigantamax.Devour.SilenceRadius)/2
	if in, ok := firstAct(newBot(gengar, 1), g, 0, 300); !ok || !in.SBall {
		t.Fatalf("decision %+v (pressed %v), want the Devour", in, ok)
	}
}

func TestSnorlaxSleepsWhenHurtChargedAndNothingIsNear(t *testing.T) {
	g := duel(DefaultConfig(), snorlax, pikachu)
	g.P[1].X = g.P[0].X + 700
	g.P[0].HP = g.maxHP(0) / 3
	g.P[0].Charge = g.cfg.Snorlax.Ultimate.Max
	if in, ok := firstAct(newBot(snorlax, 1), g, 0, 200); !ok || !in.Ult {
		t.Fatalf("decision %+v (pressed %v), want Sleep", in, ok)
	}
	g.P[0].HP = g.maxHP(0)
	if in, ok := firstAct(newBot(snorlax, 1), g, 0, 200); ok && in.Ult {
		t.Fatal("it slept at full health")
	}
	g.P[0].HP = g.maxHP(0) / 3
	g.P[1].X = g.P[0].X + 150
	if in, ok := firstAct(newBot(snorlax, 1), g, 0, 200); ok && in.Ult {
		t.Fatal("it slept with the opponent right on top of it")
	}
}

func TestSnorlaxBeamsAFreeOpponentInTheBeamsLengthWithoutWaitingForAPunch(t *testing.T) {
	g := snorlaxFacing()
	g.P[0].X = 900 - 400 // inside the beam, outside the punch
	g.P[1].PunchCD = 5   // and the punch is cooling down
	if in, ok := firstAct(newBot(snorlax, 1), g, 1, 30); !ok || !in.Beam {
		t.Fatalf("decision = %+v (pressed %v), want the Hyper Beam", in, ok)
	}
}

func TestGmaxMachampSlidesTowardTheFoeIntoItsBurstPunch(t *testing.T) {
	cfg := DefaultConfig()
	bp := &cfg.Machamp.Gigantamax.BurstPunch
	bp.SlideDistance, bp.SlideDuration = 250, 0.25
	for _, dx := range []float64{-300, 300} { // the foe on either side: the stick must point at it so the slide closes in
		g := duel(cfg, machamp, snorlax)
		g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 1000, 500, 1000+dx, 500
		g.P[0].GmaxT, g.P[0].LpCD = 10, 99 // the Lightning Punch is spent
		g.P[1].JumpCD = 99
		in, ok := firstAct(newBot(machamp, 1), g, 0, 300)
		if !ok || !in.Skill || float64(in.DX)*dx <= 0 {
			t.Fatalf("foe at %+v: decision = %+v (pressed %v), want the Burst Punch with the stick toward the foe", dx, in, ok)
		}
	}
}

func TestGmaxMachampPinsTheFoeWithTheLightningPunchBeforeTheBurstPunch(t *testing.T) {
	cfg := DefaultConfig()
	bp := &cfg.Machamp.Gigantamax.BurstPunch
	bp.SlideDistance, bp.SlideDuration, bp.ChargeDuration = 250, 0.25, 0.5
	cfg.Machamp.Gigantamax.LightningPunch.Distance = 350
	g := duel(cfg, machamp, snorlax)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 1000, 500, 1400, 500 // out of the Lightning Punch's reach, in the Burst Punch's
	g.P[0].GmaxT = 10
	g.P[1].JumpCD = 99
	if in, ok := firstAct(newBot(machamp, 1), g, 0, 300); ok && in.Skill {
		t.Fatalf("decision = %+v: the Burst Punch should wait while the Lightning Punch is ready and the foe is free", in)
	}
	g.P[1].ParalyzeT = 2 // the lightning has pinned it
	if in, ok := firstAct(newBot(machamp, 1), g, 0, 300); !ok || !in.Skill {
		t.Fatalf("decision = %+v (pressed %v), want the Burst Punch on a pinned foe", in, ok)
	}
}

func TestEeveeBotTurnsGigantamaxWhenChargedAndHugsStarsOrSandsAfter(t *testing.T) {
	g := duel(DefaultConfig(), eevee, pikachu)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 800, 500, 1300, 500
	g.P[0].Charge = g.cfg.Eevee.Ultimate.Max
	b := newBot(eevee, 1)
	var in Input
	for k := 0; k < botEvery*4 && !in.Ult; k++ {
		in = b.Decide(g, 0)
	}
	if !in.Ult {
		t.Fatal("a charged Eevee bot with the foe in reach did not press its ultimate")
	}
	g.P[0].GmaxT = 10
	used := Input{}
	for k := 0; k < 300; k++ {
		d := b.Decide(g, 0)
		used.Skill, used.Ram, used.Pounce = used.Skill || d.Skill, used.Ram || d.Ram, used.Pounce || d.Pounce
	}
	if !used.Skill && !used.Ram && !used.Pounce {
		t.Fatal("a Gigantamax Eevee bot never used the hug, the sand or the stars")
	}
}
