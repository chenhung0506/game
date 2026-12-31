package main

import "testing"

func thunderDuel() *Game {
	g := grassDuel()                                            // slot 0 in the grass, slot 1 outside
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 800, 200, 200, 200 // Pichu (slot 0) outside, its foe in the grass
	g.P[0].Kind = pichu
	g.hideInGrass()
	return g
}

func TestThunderCannotLockOntoAHiddenFoe(t *testing.T) {
	g := thunderDuel()
	g.P[0].In = Input{Thunder: true}
	g.Step(1.0 / tickRate)
	if g.P[0].ThunderLeft != 0 || g.P[0].ThunderCD != 0 {
		t.Fatalf("a tap cast it at a hidden foe: %d bolts, cooldown %v", g.P[0].ThunderLeft, g.P[0].ThunderCD)
	}
}

func TestThunderDraggedOntoASpotStaysThere(t *testing.T) {
	g := thunderDuel()
	g.P[0].In = Input{Thunder: true, CastX: -0.5}
	g.Step(1.0 / tickRate)
	want := 800 - 0.5*g.cfg.Pichu.Thunder.AimRange
	for range 20 {
		g.P[0].In = Input{}
		g.Step(1.0 / tickRate)
	}
	if p := g.P[0]; p.ThunderCD == 0 || p.ShadowX != want || p.ShadowY != 200 {
		t.Fatalf("shadow at %v,%v (cooldown %v), want %v,200", p.ShadowX, p.ShadowY, p.ThunderCD, want)
	}
}

func TestThunderStopsFollowingAFoeThatHides(t *testing.T) {
	g := thunderDuel()
	g.P[1].X = 400 // out of the grass, in sight
	g.hideInGrass()
	g.P[0].In = Input{Thunder: true}
	g.Step(1.0 / tickRate)
	if g.P[0].ShadowX != 400 {
		t.Fatalf("a tap lands on a foe in sight, shadow at %v", g.P[0].ShadowX)
	}
	g.P[0].In = Input{}
	g.P[1].X = 200
	g.Step(1.0 / tickRate) // the grass hides it at the end of this tick
	x := g.P[0].ShadowX
	g.Step(1.0 / tickRate)
	if g.P[0].ShadowX != x {
		t.Fatalf("the shadow followed a hidden foe: %v -> %v", x, g.P[0].ShadowX)
	}
}
