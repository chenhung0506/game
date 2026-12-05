package main

import (
	"math"
	"testing"
)

// ---- Gyarados's Rain Whirlpool (Z) ----

// whirlGame is a Gyarados with a full charge at 300,250 facing +x, and a pikachu foe on the spot where the whirlpool will open's edge.
func whirlGame(foeX, foeY float64) (*Game, WhirlpoolCfg) {
	cfg := DefaultConfig()
	g := gya(cfg, pikachu)
	g.P[0].FX, g.P[0].FY = 1, 0
	g.P[0].Charge = cfg.Gyarados.Ultimate.Max
	g.P[1].X, g.P[1].Y = foeX, foeY
	return g, cfg.Gyarados.Whirlpool
}

func has(ev []Event, t string) bool {
	for _, e := range ev {
		if e.T == t {
			return true
		}
	}
	return false
}

func TestWhirlpoolPressStartsTheRainRootsAndEmptiesTheChargeThenOpensInFront(t *testing.T) {
	g, wp := whirlGame(900, 250)
	ev := press(g, 0, Input{Ult: true})
	if !has(ev, "whirlrain") || g.P[0].Charge != 0 || g.P[0].UltT <= 0 {
		t.Fatalf("press: rain=%v charge=%v ultT=%v", has(ev, "whirlrain"), g.P[0].Charge, g.P[0].UltT)
	}
	x0 := g.P[0].X
	var opened []Event
	for i := 0; i < int((wp.RingDuration+0.3)*tickRate) && len(g.Whirls) == 0; i++ {
		g.P[0].In = Input{DX: 1}
		opened = g.Step(dt)
	}
	if len(g.Whirls) != 1 || !has(opened, "whirl") {
		t.Fatalf("no whirlpool opened after the gathering: %+v", g.Whirls)
	}
	if g.P[0].X != x0 {
		t.Fatalf("Gyarados walked while it gathered: %v -> %v", x0, g.P[0].X)
	}
	if w := g.Whirls[0]; math.Abs(w.X-(x0+wp.Distance)) > 1 || math.Abs(w.Y-250) > 1 {
		t.Fatalf("whirlpool at %v,%v, want %v,250", w.X, w.Y, x0+wp.Distance)
	}
}

func TestWhirlpoolDragsBitesAndThenTheGeyserThrowsUpAndTheFallHurts(t *testing.T) {
	g, wp := whirlGame(300+350+150, 250) // 150 from the middle, inside the radius
	press(g, 0, Input{Ult: true})
	for len(g.Whirls) == 0 {
		g.Step(dt)
	}
	hp0, x0 := g.P[1].HP, g.P[1].X
	for i := 0; i < int(1.0*tickRate); i++ {
		g.Step(dt)
	}
	if g.P[1].X >= x0 {
		t.Fatalf("foe was not dragged toward the middle: %v -> %v", x0, g.P[1].X)
	}
	if g.P[1].HP >= hp0 {
		t.Fatalf("foe was not bitten: %v -> %v", hp0, g.P[1].HP)
	}
	var geyser bool
	var up float64
	for i := 0; i < int((wp.Duration+0.5)*tickRate); i++ {
		if has(g.Step(dt), "geyser") {
			geyser = true
		}
		up = math.Max(up, g.P[1].Z)
	}
	if !geyser || up < wp.LaunchHeight-1 || len(g.Whirls) != 0 {
		t.Fatalf("geyser=%v highest=%v whirls=%d", geyser, up, len(g.Whirls))
	}
	hpAir := g.P[1].HP
	for g.P[1].Juggle {
		g.Step(dt)
	}
	if g.P[1].Z != 0 || hpAir-g.P[1].HP < wp.FallDamage {
		t.Fatalf("the fall did not hurt: z=%v hp %v -> %v (want -%d)", g.P[1].Z, hpAir, g.P[1].HP, wp.FallDamage)
	}
}

func TestWhirlpoolLeavesAFoeOutsideItAlone(t *testing.T) {
	g, wp := whirlGame(300+350+wp0Radius()+200, 250)
	press(g, 0, Input{Ult: true})
	hp0, x0 := g.P[1].HP, g.P[1].X
	for i := 0; i < int((wp.RingDuration+wp.Duration+1)*tickRate); i++ {
		g.Step(dt)
	}
	if g.P[1].HP != hp0 || g.P[1].X != x0 || g.P[1].Z != 0 {
		t.Fatalf("a foe out of reach was touched: hp %v->%v x %v->%v z %v", hp0, g.P[1].HP, x0, g.P[1].X, g.P[1].Z)
	}
}

func wp0Radius() float64 { return DefaultConfig().Gyarados.Whirlpool.Radius }

func TestWhirlpoolGatheringIsBrokenByAStunAndGivesBackChargeNotTheUltimate(t *testing.T) {
	g, _ := whirlGame(900, 250)
	press(g, 0, Input{Ult: true})
	g.stun(&g.P[0], 1)
	for i := 0; i < 5; i++ {
		g.Step(dt)
	}
	if g.P[0].UltT != 0 || len(g.Whirls) != 0 {
		t.Fatalf("a stunned Gyarados went on: ultT=%v whirls=%d", g.P[0].UltT, len(g.Whirls))
	}
}

func TestWhirlpoolNeedsAFullCharge(t *testing.T) {
	g, _ := whirlGame(900, 250)
	g.P[0].Charge = 10
	ev := press(g, 0, Input{Ult: true})
	if has(ev, "whirlrain") || g.P[0].UltT != 0 {
		t.Fatal("started without a full charge")
	}
}

func TestWhirlpoolDragsThePracticeDummyToo(t *testing.T) {
	g, _ := whirlGame(300+350+150, 250)
	g.P[1].Kind = dummy
	press(g, 0, Input{Ult: true})
	for len(g.Whirls) == 0 {
		g.Step(dt)
	}
	x0 := g.P[1].X
	for i := 0; i < tickRate; i++ {
		g.Step(dt)
	}
	if g.P[1].X >= x0 {
		t.Fatalf("the dummy was not dragged: %v -> %v", x0, g.P[1].X)
	}
}

func TestWhirlpoolOpensRightOnTheNearestFoeWhenItIsNear(t *testing.T) {
	g, _ := whirlGame(300, 250+200) // below Gyarados, not in front of it
	press(g, 0, Input{Ult: true})
	for len(g.Whirls) == 0 {
		g.Step(dt)
	}
	if w := g.Whirls[0]; math.Abs(w.X-g.P[1].X) > 1 || math.Abs(w.Y-g.P[1].Y) > 1 {
		t.Fatalf("whirlpool at %v,%v, want on the foe at %v,%v", w.X, w.Y, g.P[1].X, g.P[1].Y)
	}
}

func TestWhirlpoolStopsAtDistanceTowardAFarFoe(t *testing.T) {
	g, wp := whirlGame(300, 250+900) // far below
	press(g, 0, Input{Ult: true})
	for len(g.Whirls) == 0 {
		g.Step(dt)
	}
	if w := g.Whirls[0]; math.Abs(w.X-300) > 1 || math.Abs(w.Y-(250+wp.Distance)) > 1 {
		t.Fatalf("whirlpool at %v,%v, want 300,%v", w.X, w.Y, 250+wp.Distance)
	}
}
