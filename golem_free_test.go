package main

import "testing"

// A Golem's Rock Tomb and Rockfall can leave the foes they throw up free in the air (free_in_air): they go on with the skill they were casting and can act from there.
// A Golem that is bound or paralyzed while it rolls is held on the spot until that is over.

func tombLanding(cfg Config, foe int) *Game {
	g := gol(cfg, foe)
	p := &g.P[0]
	g.P[1].X, g.P[1].Y = p.X+60, p.Y
	p.RockPh, p.RockT, p.RockDur, p.RockX0, p.RockY0, p.RockZX, p.RockZY = 2, dt/2, 1, p.X, p.Y, p.X+30, p.Y // lands next tick, on the foe
	g.Step(dt)
	return g
}

func TestRockTombThrowsTheFoeUpHelplessByDefaultAndFreeWithFreeInAir(t *testing.T) {
	cfg := DefaultConfig()
	g := tombLanding(cfg, snorlax)
	if !g.P[1].Juggle || !g.P[1].Held || g.P[1].JuggleFree {
		t.Fatalf("juggle %v held %v free %v: by default the foe is thrown up and Held", g.P[1].Juggle, g.P[1].Held, g.P[1].JuggleFree)
	}
	cfg.Golem.RockTomb.FreeInAir = true
	g = tombLanding(cfg, snorlax)
	if !g.P[1].Juggle || g.P[1].Held || !g.P[1].JuggleFree {
		t.Fatalf("juggle %v held %v free %v: with free_in_air it is thrown up and free", g.P[1].Juggle, g.P[1].Held, g.P[1].JuggleFree)
	}
}

// the Rockfall's first landing throws a foe along an arc: Held by default, free with free_in_air, and a foe gathering its ultimate carries on with it
func TestRockfallLandingThrowsTheFoeFreeWithFreeInAirAndItsGatheringGoesOn(t *testing.T) {
	for _, free := range []bool{false, true} {
		cfg, err := LoadConfig("config.json")
		if err != nil {
			t.Fatal(err)
		}
		cfg.Golem.RockFall.FreeInAir = free
		cfg.Pikachu.ThousandVolt.RingDuration, cfg.Pikachu.ThousandVolt.BallDuration = 3, 3
		g := gol(cfg, pikachu)
		g.P[0].Charge, g.P[1].Charge = cfg.Golem.Ultimate.Max, cfg.Pikachu.Ultimate.Max
		g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
		g.P[0].In = Input{Ult: true}
		g.P[1].In = Input{Ult: true}
		g.Step(dt)
		g.P[0].In, g.P[1].In = Input{}, Input{}
		var arc bool
		for n := 0; n < 200 && !arc; n++ {
			g.Step(dt)
			arc = g.P[1].ArcOn
		}
		if !arc {
			t.Fatalf("free %v: the foe was never thrown", free)
		}
		if g.P[1].Held == free || g.P[1].ArcFree != free {
			t.Fatalf("free %v: held %v arcFree %v", free, g.P[1].Held, g.P[1].ArcFree)
		}
		if free && g.P[1].UltT <= 0 {
			t.Fatalf("free: its gathering was cut short (UltT %v)", g.P[1].UltT)
		}
		if !free && g.P[1].UltT != 0 {
			t.Fatalf("held: its gathering should have broken (UltT %v)", g.P[1].UltT)
		}
		for n := 0; n < 400 && g.P[1].ArcOn; n++ {
			g.Step(dt)
		}
		if g.P[1].ArcOn || g.P[1].Z != 0 || g.P[1].ArcFree {
			t.Fatalf("free %v: the flight should be over, arc %v Z %v free %v", free, g.P[1].ArcOn, g.P[1].Z, g.P[1].ArcFree)
		}
	}
}

func TestABoundOrParalyzedGolemIsHeldOnTheSpotWhileItRollsUntilItIsOver(t *testing.T) {
	for _, bound := range []string{"bound", "paralyzed"} {
		cfg := DefaultConfig()
		g := gol(cfg, snorlax)
		g.P[1].X, g.P[1].Y = 1900, 900 // out of the way
		press(g, 0, Input{Skill: true, DX: 1})
		steps(g, 5)
		if g.P[0].GolRollT <= 0 {
			t.Fatalf("%s: it never started to roll", bound)
		}
		x0 := g.P[0].X
		if bound == "bound" {
			g.P[0].BoundT = 0.5
		} else {
			g.P[0].ParalyzeT = 0.5
		}
		g.P[0].In = Input{DX: 1}
		steps(g, 10) // a third of a second
		if g.P[0].X != x0 {
			t.Fatalf("%s: it moved from %v to %v while held", bound, x0, g.P[0].X)
		}
		steps(g, 15) // the hold is over
		if g.P[0].X <= x0 {
			t.Fatalf("%s: it never rolled on after the hold (%v)", bound, g.P[0].X)
		}
	}
}
