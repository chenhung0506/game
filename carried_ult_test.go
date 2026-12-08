package main

import "testing"

// carryWith makes slot 0 hold slot 1 the way `by` does: in a Surf wave, or in a Seismic Toss.
func carryWith(t *testing.T, by string, victim int) *Game {
	t.Helper()
	cfg := DefaultConfig()
	cfg.RingInterruptLoss = 0.2
	cfg.Pikachu.ThousandVolt.RingDuration, cfg.Pikachu.ThousandVolt.BallDuration = 1, 1
	var g *Game
	switch by {
	case "wave":
		g = duel(cfg, gyarados, victim)
		g.P[0].SurfLeft, g.P[0].SurfX = 900, 1
		g.P[1].Held, g.P[1].SurfBy = true, 1
	case "toss":
		g = duel(cfg, charizard, victim)
		g.P[0].TossPhase, g.P[0].TossFoe = tossRise, 2
		g.P[1].Held = true
	}
	g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
	return g
}

func TestAWaveOrATossInTheRingRefundsLikeAnyOtherBreak(t *testing.T) {
	for _, by := range []string{"wave", "toss"} {
		g := carryWith(t, by, pikachu)
		g.P[1].UltT = 1.5 // inside the ring (the ball is the last second)
		g.UltUsed[1] = true
		g.Step(dt)
		if g.P[1].UltT != 0 || g.P[1].Charge < 79 || g.UltUsed[1] {
			t.Fatalf("%s: UltT %v charge %v used %v, want the gathering broken, the 80%% refund and the ultimate not used up", by, g.P[1].UltT, g.P[1].Charge, g.UltUsed[1])
		}
	}
}

func TestAWaveOrATossAfterTheRingDoesNotStopTheUltimate(t *testing.T) {
	for _, by := range []string{"wave", "toss"} {
		g := carryWith(t, by, pikachu)
		g.P[1].UltT = 0.5 // in the ball
		g.UltUsed[1] = true
		g.Step(dt)
		if g.P[1].UltT <= 0 || g.P[1].UltT >= 0.5 {
			t.Fatalf("%s: UltT %v, want it still counting down from 0.5", by, g.P[1].UltT)
		}
		bolts := false
		for n := 0; n < 40 && !bolts; n++ {
			g.Step(dt)
			bolts = g.voltBoltsOut(1)
		}
		if !bolts {
			t.Fatalf("%s: the bolts never came out", by)
		}
	}
}

func TestAnotherCatchStillBreaksAnUltimateInTheBall(t *testing.T) {
	g := duel(DefaultConfig(), pikachu, pikachu)
	g.P[0].UltT = 0.5
	g.P[0].Held = true // not a wave, not a toss
	g.Step(dt)
	if g.P[0].UltT != 0 {
		t.Fatalf("UltT %v: a tornado's catch should still cut it short", g.P[0].UltT)
	}
}

// A launch (Giant Shuriken, Rain Whirlpool, Brave Bird...) that throws up a body gathering its ultimate in the ring costs the same share as a stun.
func TestALaunchInTheRingRefundsLikeAnyOtherBreak(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RingInterruptLoss = 0.2
	cfg.Pikachu.ThousandVolt.RingDuration, cfg.Pikachu.ThousandVolt.BallDuration = 1, 1
	g := duel(cfg, pikachu, pikachu)
	g.P[1].UltT = 1.5
	g.UltUsed[1] = true
	g.launch(&g.P[1], 200, 1)
	g.Step(dt)
	if g.P[1].UltT != 0 || g.P[1].Charge < 79 || g.UltUsed[1] {
		t.Fatalf("UltT %v charge %v used %v, want the 80%% refund", g.P[1].UltT, g.P[1].Charge, g.UltUsed[1])
	}
}
