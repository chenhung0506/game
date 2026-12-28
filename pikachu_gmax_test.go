package main

import (
	"math"
	"testing"
)

// tick runs one step with slot 0 holding in.
func tick(g *Game, in Input) []Event {
	g.P[0].In = in
	return g.Step(dt)
}

// gmaxPika is a Gigantamax Pikachu, the change already made, with the foe far away.
func gmaxPika(t *testing.T) *Game {
	t.Helper()
	g := duel(DefaultConfig(), pikachu, snorlax)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 200, 200, 1800, 800
	g.P[0].Charge = g.cfg.Pikachu.Ultimate.Max
	tick(g, Input{Ult: true})
	for range 100 {
		tick(g, Input{})
	}
	if !g.P[0].gigantamax() {
		t.Fatal("not Gigantamax")
	}
	return g
}

func TestGigantamaxPikachuGrowsAndShrinksBack(t *testing.T) {
	g := gmaxPika(t)
	gm := g.cfg.Pikachu.Gigantamax
	if g.P[0].HP != gm.MaxHP || g.radius(0) != gm.Radius {
		t.Fatalf("HP %d radius %v", g.P[0].HP, g.radius(0))
	}
	for range int(gm.Duration*tickRate) + 5 {
		tick(g, Input{})
	}
	if g.P[0].gigantamax() || g.P[0].HP != g.cfg.Pikachu.MaxHP {
		t.Fatalf("did not change back: HP %d", g.P[0].HP)
	}
}

func TestGigantamaxDashBouncesOffWalls(t *testing.T) {
	g := gmaxPika(t)
	tick(g, Input{Skill: true, DX: -1})
	x := g.P[0].X
	bounced := false
	for range 30 {
		tick(g, Input{}) // nothing held: it goes on the way it was going
		bounced = bounced || g.P[0].X > x
		x = g.P[0].X
	}
	if !bounced || g.P[0].GolRollX != 1 || g.P[0].Y != 200 {
		t.Fatalf("no bounce off the wall: x %v y %v dir %v", g.P[0].X, g.P[0].Y, g.P[0].GolRollX)
	}
}

func TestGigantamaxDashTurnsTowardsTheStickNoFasterThanTurnRate(t *testing.T) {
	g := gmaxPika(t)
	tick(g, Input{Skill: true, DX: 1})
	tick(g, Input{DY: 1})
	step := g.cfg.Pikachu.Gigantamax.Dash.TurnRate * dt
	if a := math.Atan2(g.P[0].GolRollY, g.P[0].GolRollX); math.Abs(a-step) > 1e-9 {
		t.Fatalf("turned %v in a tick, want %v", a, step)
	}
	for range 20 {
		tick(g, Input{DY: 1})
	}
	if math.Abs(g.P[0].GolRollY-1) > 1e-9 {
		t.Fatalf("not heading down: %v %v", g.P[0].GolRollX, g.P[0].GolRollY)
	}
}

func TestGigantamaxDashHurtsTheFoe(t *testing.T) {
	g := gmaxPika(t)
	g.P[1].X, g.P[1].Y = 400, 200
	hp := g.P[1].HP
	tick(g, Input{Skill: true, DX: 1})
	for range 20 {
		tick(g, Input{})
	}
	if g.P[1].HP != hp-g.cfg.Pikachu.Gigantamax.Dash.Damage {
		t.Fatalf("foe HP %d, was %d", g.P[1].HP, hp)
	}
}

func TestGigantamaxJumpBouncesFiveTimesWithNoShards(t *testing.T) {
	g := gmaxPika(t)
	g.P[1].X, g.P[1].Y = 260, 200
	hp := g.P[1].HP
	tick(g, Input{Jump: true})
	lands, high := 0, 0.0
	for range 200 {
		for _, e := range tick(g, Input{}) {
			if e.T == "slam" {
				lands++
			}
		}
		high = math.Max(high, g.P[0].Z)
		if len(g.Shards) != 0 {
			t.Fatal("a shard")
		}
	}
	if lands != rockFallBounces || high < 300 || g.P[0].Z != 0 || g.P[1].HP >= hp {
		t.Fatalf("lands %d high %v z %v foe %d/%d", lands, high, g.P[0].Z, g.P[1].HP, hp)
	}
}

func TestGigantamaxSpinIsGroundOnly(t *testing.T) {
	g := gmaxPika(t)
	g.P[0].Z, g.P[0].PkAir = 100, true
	tick(g, Input{Spin: true})
	if g.P[0].spinning() {
		t.Fatal("spun in the air")
	}
	for range 60 {
		tick(g, Input{})
	}
	tick(g, Input{Spin: true})
	if !g.P[0].spinning() || g.P[0].SpinAir {
		t.Fatal("no ground spin")
	}
}

func TestChangingBackInTheAirFalls(t *testing.T) {
	g := gmaxPika(t)
	tick(g, Input{Jump: true})
	for range 30 {
		tick(g, Input{})
	}
	g.P[0].GmaxT = 0.001
	tick(g, Input{})
	for range 90 {
		tick(g, Input{})
	}
	if g.P[0].Z != 0 || g.P[0].FallN != 0 || g.P[0].gigantamax() {
		t.Fatalf("z %v bounce %d", g.P[0].Z, g.P[0].FallN)
	}
}

func TestStunBreaksTheGatheringOfTheJumpButNotTheBounces(t *testing.T) {
	g := gmaxPika(t)
	tick(g, Input{Jump: true})
	if g.stun(&g.P[0], 0.2); g.P[0].StunT == 0 {
		t.Fatal("the gathering can be stunned")
	}
	tick(g, Input{})
	if g.P[0].PkWindT != 0 || g.P[0].FallN != 0 {
		t.Fatal("the gathering goes on")
	}
	for range 400 {
		tick(g, Input{})
	}
	g.P[0].GmaxT = 10
	tick(g, Input{Jump: true})
	for range 30 {
		tick(g, Input{})
	}
	if g.P[0].FallN == 0 || g.stun(&g.P[0], 1) {
		t.Fatal("the bounces cannot be stunned")
	}
}

func TestPikachuBotTurnsGigantamaxFromAfarAndRollsAtTheFoe(t *testing.T) {
	g := duel(DefaultConfig(), pikachu, snorlax)
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 200, 200, 1600, 800
	g.P[0].Charge = g.cfg.Pikachu.Ultimate.Max
	b := newBot(pikachu, 1)
	rolled := false
	for range 200 {
		g.P[0].In = b.Decide(g, 0)
		g.Step(dt)
		rolled = rolled || g.P[0].GolRollT > 0
	}
	if !g.P[0].gigantamax() || !rolled {
		t.Fatalf("gigantamax %v, rolled %v", g.P[0].gigantamax(), rolled)
	}
}
