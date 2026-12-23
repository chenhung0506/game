package main

import (
	"math"
	"testing"
)

func airTicks(g *Game, slot int) (n int, top float64) {
	for range 600 {
		g.Step(dt)
		z := g.P[slot].Z
		if z <= 0 && n > 0 {
			return n, top
		}
		if z > 0 {
			n, top = n+1, math.Max(top, z)
		}
	}
	return n, top
}

func TestGravityScaleSlowsJumpsAndFallsButNotTheirHeight(t *testing.T) {
	for name, start := range map[string]func(g *Game){
		"snorlax": func(g *Game) { g.P[1].In.Skill = true },
		"thrown":  func(g *Game) { g.launch(&g.P[1], 100, 0.2) },
	} {
		run := func(scale float64) (int, float64) {
			cfg := DefaultConfig()
			cfg.GravityScale = scale
			g := duel(cfg, pichu, snorlax)
			start(g)
			return airTicks(g, 1)
		}
		n1, top1 := run(1)
		n2, top2 := run(0.25)
		if n2 <= n1 || math.Abs(top1-top2) > 3 {
			t.Fatalf("%s: %d ticks up to %v at 1, %d ticks up to %v at 0.25", name, n1, top1, n2, top2)
		}
	}
}

func TestGravityScaleLeavesJigglypuffAlone(t *testing.T) {
	run := func(scale float64) (n int) {
		cfg := DefaultConfig()
		cfg.GravityScale = scale
		g := duel(cfg, jigglypuff, snorlax)
		g.P[0].In.Jump = true
		n, _ = airTicks(g, 0)
		return n
	}
	if a, b := run(1), run(0.25); a != b || a == 0 {
		t.Fatalf("Jigglypuff's jump took %d ticks at 1 and %d at 0.25", a, b)
	}
}
