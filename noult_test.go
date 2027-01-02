package main

import (
	"math"
	"testing"
)

func TestNoUltimateUsesItsOwnHPAndComesBack(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGameFor(cfg, modeWeb)
	want := func(base int) int { return int(math.Round(float64(base) * cfg.Pichu.HPPercent)) }

	g.setNoUltimate(true)
	g.Reset()
	if got := g.P[0].HP; got != want(cfg.HPNoUltimate) {
		t.Fatalf("HP without ultimates = %d, want %d", got, want(cfg.HPNoUltimate))
	}
	g.setNoUltimate(false)
	g.Reset()
	if got := g.P[0].HP; got != want(cfg.HP) {
		t.Fatalf("HP with ultimates back = %d, want %d", got, want(cfg.HP))
	}
}

func TestNoUltimateLeavesNobodyWithOne(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGameFor(cfg, modeWeb)
	g.setNoUltimate(true)
	for k := 0; k < forms; k++ {
		if _, ok := g.cfg.ultimateOf(k); ok {
			t.Errorf("kind %d still has an ultimate", k)
		}
	}
	for k, need := range ultMax(g.cfg) {
		if need != 0 {
			t.Errorf("the page is told kind %d needs %v charge", k, need)
		}
	}
	for k := 0; k < kinds; k++ {
		g.SetKinds(k, pichu)
		g.P[0].Charge = 1e6 // even a full gauge does nothing
		in := personsInput(k, Input{Ult: true})
		for range 90 {
			g.P[0].In = in
			g.Step(1.0 / tickRate)
		}
		if p := g.P[0]; p.UltT > 0 || p.GmaxT > 0 || p.SleepT > 0 || g.UltUsed[0] {
			t.Errorf("kind %d used an ultimate: ult %v gmax %v sleep %v used %v", k, p.UltT, p.GmaxT, p.SleepT, g.UltUsed[0])
		}
		g.Reset()
	}
}

func TestNoUltimateIsRefusedDuringAMatch(t *testing.T) {
	h := newHub(DefaultConfig())
	r := h.open(modeWeb)
	r.c[0], r.c[1] = &client{send: make(chan []byte, 8)}, &client{send: make(chan []byte, 8)}
	if !r.setNoUltimate(true) || !r.g.cfg.NoUltimate {
		t.Fatal("refused in the lobby")
	}
	r.pick = [2]int{pichu, snorlax}
	if r.setNoUltimate(false) || !r.g.cfg.NoUltimate {
		t.Fatal("changed while a match is on")
	}
}

func TestGrassGroundsUseTheirOwnHP(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGameFor(cfg, modeWeb)
	want := func(base int) int { return int(math.Round(float64(base) * cfg.Pichu.HPPercent)) }

	for _, scene := range []string{sceneGrass, sceneGrass2, sceneGrass3} {
		g.setScene(scene)
		g.setNoUltimate(false)
		g.Reset()
		if got := g.P[0].HP; got != want(cfg.HPGrass) {
			t.Fatalf("%s HP with ultimates = %d, want %d", scene, got, want(cfg.HPGrass))
		}
		g.setNoUltimate(true)
		g.Reset()
		if got := g.P[0].HP; got != want(cfg.HPGrassNoUltimate) {
			t.Fatalf("%s HP without ultimates = %d, want %d", scene, got, want(cfg.HPGrassNoUltimate))
		}
	}
	g.setScene("")
	g.Reset()
	if got := g.P[0].HP; got != want(cfg.HPNoUltimate) {
		t.Fatalf("usual ground HP without ultimates = %d, want %d", got, want(cfg.HPNoUltimate))
	}
	g.setNoUltimate(false)
	g.Reset()
	if got := g.P[0].HP; got != want(cfg.HP) {
		t.Fatalf("usual ground HP with ultimates back = %d, want %d", got, want(cfg.HP))
	}
}
