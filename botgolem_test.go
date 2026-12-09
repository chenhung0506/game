package main

import "testing"

// Against a foe that stands still the Golem bot plays its combo: the Rock Tomb lands on the foe and shuts it in, the Rock Slide comes down
// on it, and the Roll goes at it.
func TestTheGolemBotShutsAFoeInThenSlidesAndRolls(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	g := duel(cfg, golem, snorlax)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 900, 500, 1400, 500
	g.P[0].Charge, g.P[1].Charge = 0, 0
	b := newBot(golem, 5)
	var tomb, slide, roll bool
	hp := g.P[1].HP
	for k := 0; k < 30*25; k++ {
		g.P[0].In = b.Decide(g, 0)
		g.P[1].In = Input{}
		g.Step(dt)
		tomb = tomb || g.P[0].RockPh == 2
		slide = slide || len(g.Rocks) > 0
		roll = roll || g.P[0].GolRollT > 0
	}
	if !tomb || !slide || !roll {
		t.Fatalf("tomb %v, slide %v, roll %v: it should have used all three", tomb, slide, roll)
	}
	if g.P[1].HP >= hp-60 {
		t.Fatalf("the foe lost only %d in 25 s", hp-g.P[1].HP)
	}
}
