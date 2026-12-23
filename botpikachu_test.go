package main

import "testing"

// pikaBotFight runs a Pikachu bot against a foe that stands still, dist away, and reports the most cuts the air chain made and the HP the foe lost.
func pikaBotFight(t *testing.T, dist float64, ticks int) (ground, air, spins, lost int) {
	t.Helper()
	g := duel(DefaultConfig(), pikachu, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+dist, g.P[0].Y
	g.P[0].HP, g.P[1].HP = 100000, 100000
	b := newBot(pikachu, 1)
	for range ticks {
		g.P[0].In = b.Decide(g, 0)
		for _, e := range g.Step(dtBot) {
			switch {
			case e.T == "ptail" && e.Z > 0:
				air++
			case e.T == "ptail":
				ground++
			case e.T == "pspin":
				spins++
			}
		}
	}
	return ground, air, spins, 100000 - g.P[1].HP
}

func TestPikachuBotChainsCutsIntoTheAirAndSpins(t *testing.T) {
	ground, air, spins, lost := pikaBotFight(t, 400, 30*30)
	if ground == 0 || air == 0 || spins == 0 || lost == 0 {
		t.Fatalf("ground cuts %d, air cuts %d, spins %d, foe lost %d: want all of them used", ground, air, spins, lost)
	}
	t.Logf("in 30 s: ground %d, air %d, spins %d, foe lost %d", ground, air, spins, lost)
}

func TestPikachuBotWaitsToComeDownThenSpinsAfterTheAirCuts(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	g := duel(cfg, pikachu, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
	g.P[0].HP, g.P[1].HP = 100000, 100000
	g.P[0].Z, g.P[0].PkAir = cfg.Pikachu.Jump.Height, true // at the top of a jump: too high for the tail
	b := newBot(pikachu, 1)
	var cuts, hits, spins int
	first := -1.0
	for range 6 * tickRate {
		g.P[0].In = b.Decide(g, 0)
		for _, e := range g.Step(dtBot) {
			switch {
			case e.T == "ptail" && e.Z > 0:
				if first < 0 {
					first = e.Z
				}
				cuts++
			case e.T == "ptailhit" && g.P[0].TcAir:
				hits++
			case e.T == "pspin" && cuts == 5:
				spins++
			}
		}
		if spins > 0 {
			break
		}
	}
	if top := -cfg.Pikachu.Combo.Air.MinHeight; first > top || cuts != 5 || hits < 4 || spins != 1 {
		t.Fatalf("first cut at height %.0f (tail reaches the floor up to %.0f), %d air cuts, %d hits, spins after them %d", first, top, cuts, hits, spins)
	}
}
