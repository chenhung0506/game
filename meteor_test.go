package main

import "testing"

// showerGame is a Gigantamax Charizard facing a Snorlax d ahead of it.
func showerGame(cfg Config, d float64) *Game {
	cfg.Charizard.Ultimate = Ultimate{Max: 100}
	g := czGm(cfg, d)
	gpress(g, Input{Ult: true})
	g.P[0].In = Input{}
	for n := 0; n < 5*tickRate && !g.P[0].gigantamax(); n++ {
		g.Step(dt)
	}
	return g
}

func TestMeteorShowerCarriesTheFoeItHitsToTheFarEndOfTheLane(t *testing.T) {
	cfg := DefaultConfig()
	ms := cfg.Charizard.Gigantamax.MeteorShower
	g := showerGame(cfg, 250)
	x0, y, hp := g.P[0].X, g.P[1].Y, g.P[1].HP
	gpress(g, Input{Toss: true})
	g.P[0].In = Input{}
	if g.P[0].MetT <= 0 || g.P[0].TossPhase != tossNone {
		t.Fatalf("wind-up %v, toss phase %d: want the Meteor Shower in place of the toss", g.P[0].MetT, g.P[0].TossPhase)
	}
	last, carried := g.P[1].X, false
	for n := 0; n < 6*tickRate; n++ {
		g.Step(dt)
		if g.P[1].MetBy != 0 {
			carried = true
			if !g.P[1].Held || g.P[1].X < last {
				t.Fatalf("carried foe held=%v went from x=%v to %v: want held and only forward", g.P[1].Held, last, g.P[1].X)
			}
			last = g.P[1].X
		}
	}
	if !carried || g.P[1].Held || len(g.Showers) != 0 {
		t.Fatalf("carried=%v held=%v showers=%d: want caught, then let go when it is over", carried, g.P[1].Held, len(g.Showers))
	}
	if want := x0 + ms.Distance; g.P[1].X < want-1 || g.P[1].X > want+1 || g.P[1].Y != y {
		t.Fatalf("foe ends at (%v, %v), want the far end of the lane (%v, %v)", g.P[1].X, g.P[1].Y, want, y)
	}
	if hits := (hp - g.P[1].HP) / ms.Damage; hits < 8 {
		t.Fatalf("%d meteors hit, want it battered all the way along", hits)
	}
}

func TestMeteorShowerMissesBesideTheLaneAndIsLostToAStun(t *testing.T) {
	cfg := DefaultConfig()
	g := showerGame(cfg, 250)
	hp := g.P[1].HP
	gpress(g, Input{Toss: true, DX: -1}) // held away from the foe: it still aims at the foe
	g.P[0].In = Input{}
	if g.P[0].MetX != 1 || g.P[0].MetY != 0 {
		t.Fatalf("aim (%v, %v), want at the foe whatever is held", g.P[0].MetX, g.P[0].MetY)
	}
	g.P[1].Y += 400 // then it steps out of the lane during the wind-up
	steps(g, 5*tickRate)
	if g.P[1].HP != hp {
		t.Fatalf("hp %d -> %d beside the lane, want untouched", hp, g.P[1].HP)
	}
	g = showerGame(cfg, 250)
	gpress(g, Input{Toss: true})
	g.P[0].In = Input{}
	g.stun(&g.P[0], 1)
	steps(g, 3*tickRate)
	if g.P[0].MetT != 0 || len(g.Showers) != 0 || g.P[1].HP != g.maxHP(1) {
		t.Fatalf("wind-up %v showers %d: a stun during the wind-up should lose it", g.P[0].MetT, len(g.Showers))
	}
}
