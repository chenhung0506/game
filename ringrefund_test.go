package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A gathering broken inside ring_duration gives back (1 - ring_interrupt_loss) of the charge and the ultimate is not used up; with a loss of 1 it is all gone for good.

func TestABrokenRingGivesBackAllButTheLossAndTheUltimateCanBeCastAgain(t *testing.T) {
	g := slGame(100, 2, 60)
	g.cfg.Snorlax.Sleep.RingDuration = 0.5
	g.cfg.RingInterruptLoss = 0.2
	gpress(g, Input{Ult: true})
	g.stun(&g.P[0], 1)
	steps(g, 3)
	max := g.cfg.Snorlax.Ultimate.Max
	if g.P[0].UltT != 0 || g.P[0].Charge < max*0.8-1e-6 || g.P[0].Charge >= max || g.UltUsed[0] {
		t.Fatalf("gathering %v, charge %v of %v, used %v: it should keep 80%% and have its ultimate again", g.P[0].UltT, g.P[0].Charge, max, g.UltUsed[0])
	}
	steps(g, 2)
	before := g.P[0].Charge
	steps(g, 1) // time alone fills it again: the used-up flag is gone
	if g.P[0].Charge <= before {
		t.Fatalf("charge %v -> %v: it should fill again after the refund", before, g.P[0].Charge)
	}
}

func TestALossOfOneKeepsTheOldBehaviourNothingBackAndNoSecondUse(t *testing.T) {
	g := slGame(100, 2, 60)
	g.cfg.Snorlax.Sleep.RingDuration = 0.5
	gpress(g, Input{Ult: true})
	g.stun(&g.P[0], 1)
	steps(g, 5)
	if g.P[0].Charge != 0 || !g.UltUsed[0] {
		t.Fatalf("charge %v, used %v: with the default loss nothing comes back", g.P[0].Charge, g.UltUsed[0])
	}
}

func TestOnlyTheRingPartRefundsNotTheBallPartOfThousandVolt(t *testing.T) {
	for _, tc := range []struct {
		name   string
		left   func(*Game) float64 // UltT to set
		refund bool
	}{
		{"ring", func(g *Game) float64 { return g.cfg.Pikachu.ThousandVolt.BallDuration + 0.3 }, true},
		{"ball", func(g *Game) float64 { return g.cfg.Pikachu.ThousandVolt.BallDuration / 2 }, false},
	} {
		cfg := DefaultConfig()
		cfg.RingInterruptLoss = 0.2
		cfg.Pikachu.ThousandVolt.RingDuration, cfg.Pikachu.ThousandVolt.BallDuration = 0.5, 0.5
		g := duel(cfg, pikachu, snorlax)
		g.P[0].UltT = tc.left(g)
		g.UltUsed[0] = true
		g.P[0].Held = true // a catch: unlike a stun it is not shrugged off in the ball part
		steps(g, 1)
		got := g.P[0].Charge > 0
		if got != tc.refund {
			t.Fatalf("%s: charge %v, want a refund %v", tc.name, g.P[0].Charge, tc.refund)
		}
	}
}

func TestTheRingInterruptLossIsChecked(t *testing.T) {
	for _, v := range []float64{-0.1, 1.5} {
		c := DefaultConfig()
		c.RingInterruptLoss = v
		if c.validate() == nil {
			t.Fatalf("ring_interrupt_loss %v was accepted", v)
		}
	}
}

func TestGiantVinesGatherForRingDurationRootedThenSendTheHeadOut(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Chikorita.GiantVines.RingDuration = 0.5
	g := gvGame(cfg, 400)
	gvCast(g)
	if g.P[0].UltT <= 0 || headOf(g) != nil || g.P[0].Charge != 0 {
		t.Fatalf("gathering %v, head %v, charge %v: the press should start the rings, not the head", g.P[0].UltT, headOf(g) != nil, g.P[0].Charge)
	}
	x0 := g.P[0].X
	g.P[0].In = Input{DX: 1}
	steps(g, 5)
	if g.P[0].X != x0 || headOf(g) != nil {
		t.Fatalf("x %v->%v head %v: it is rooted and nothing is out while it gathers", x0, g.P[0].X, headOf(g) != nil)
	}
	g.P[0].In = Input{}
	steps(g, 15)
	if g.P[0].UltT != 0 || headOf(g) == nil {
		t.Fatalf("gathering %v, head %v: the head should go out when the rings are done", g.P[0].UltT, headOf(g) != nil)
	}
}

func TestABrokenGiantVinesGatheringGivesBackItsChargeAndSendsNoHead(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Chikorita.GiantVines.RingDuration = 0.5
	cfg.RingInterruptLoss = 0.2
	g := gvGame(cfg, 400)
	gvCast(g)
	g.stun(&g.P[0], 1)
	steps(g, 20)
	if headOf(g) != nil || g.P[0].UltT != 0 || g.P[0].Charge < cfg.Chikorita.Ultimate.Max*0.8-1e-6 || g.UltUsed[0] {
		t.Fatalf("head %v, gathering %v, charge %v, used %v: it should be broken with 80%% back", headOf(g) != nil, g.P[0].UltT, g.P[0].Charge, g.UltUsed[0])
	}
}

func TestTheOldGatheringKeysAreRenamedToRingDuration(t *testing.T) {
	for _, tc := range []struct{ name, json string }{
		{"charizard", `{"charizard":{"gigantamax":{"charge_duration":1}}}`},
		{"machamp", `{"machamp":{"gigantamax":{"charge_duration":1}}}`},
		{"gengar", `{"gengar":{"gigantamax":{"charge_duration":1}}}`},
		{"sing", `{"jigglypuff":{"sing":{"charge_time":1}}}`},
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		os.WriteFile(path, []byte(tc.json), 0o644)
		if _, err := LoadConfig(path); err == nil {
			t.Fatalf("%s: the old key was accepted", tc.name)
		}
		path = filepath.Join(t.TempDir(), "config.json")
		os.WriteFile(path, []byte(strings.Replace(strings.Replace(tc.json, "charge_duration", "ring_duration", 1), "charge_time", "ring_duration", 1)), 0o644)
		if _, err := LoadConfig(path); err != nil {
			t.Fatalf("%s: ring_duration refused: %v", tc.name, err)
		}
	}
}

func TestAGigantamaxOrSingGatheringBrokenInTheRingGivesBackItsCharge(t *testing.T) {
	for _, k := range []int{machamp, charizard, gengar, jigglypuff} {
		cfg := DefaultConfig()
		cfg.RingInterruptLoss = 0.2
		g := duel(cfg, k, snorlax)
		u, _ := cfg.ultimateOf(k)
		g.P[0].UltT = 0.5
		g.UltUsed[0] = true
		g.stun(&g.P[0], 1)
		steps(g, 2)
		if g.P[0].Charge < u.Max*0.8-1e-6 || g.UltUsed[0] {
			t.Fatalf("kind %d: charge %v used %v: a broken gathering should give 80%% back", k, g.P[0].Charge, g.UltUsed[0])
		}
	}
}
