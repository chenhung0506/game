package main

import (
	"math"
	"testing"
)

// bubbles is Magikarp (slot 0, 300,250) against a Snorlax (slot 1, 900,250) with a small, quick beam.
func bubbles() *Game {
	cfg := DefaultConfig()
	bb := &cfg.Magikarp.BubbleBeam
	bb.Quantity, bb.RandomOffsetAngle, bb.Duration = 1, 0, 0.1
	bb.Speed, bb.FlyLength, bb.SlowDuration, bb.RiseHeight = 300, 100, 0.5, 30
	bb.ExplosionRadius, bb.Knockback, bb.Damage = 100, 60, 3
	g := duel(cfg, magikarp, snorlax)
	g.P[1].JumpCD = 99
	return g
}

func bubblesOf(g *Game) []Ball {
	var out []Ball
	for _, b := range g.Balls {
		if b.K == ballBubble {
			out = append(out, b)
		}
	}
	return out
}

func TestBubbleBeamBlowsBubblesThatSlowDownDriftUpAndPopWithAKnockback(t *testing.T) {
	g := bubbles()
	g.P[1].X = 560 // it will be near where the bubble stops (about 300+100+75), inside the pop
	press(g, 0, Input{Fire: true})
	for n := 0; n < 10 && len(bubblesOf(g)) == 0; n++ {
		g.Step(dt)
	}
	if len(bubblesOf(g)) != 1 {
		t.Fatalf("bubbles = %d, want the one the beam blows", len(bubblesOf(g)))
	}
	var rose float64
	var pops []Event
	hp := g.P[1].HP
	for n := 0; n < 90 && len(bubblesOf(g)) > 0; n++ {
		pops = append(pops, filterEv(g.Step(dt), "bubblepop")...)
		for _, b := range bubblesOf(g) {
			rose = math.Max(rose, b.Z)
		}
	}
	if len(bubblesOf(g)) != 0 || len(pops) != 1 {
		t.Fatalf("bubbles left %d, pops %d: want it popped once", len(bubblesOf(g)), len(pops))
	}
	if rose < 10 {
		t.Fatalf("it rose only %v while it slowed down, want a drift up", rose)
	}
	if g.P[1].X <= 560+30 {
		t.Fatalf("foe at x=%v, want it knocked back past 560 by the pop", g.P[1].X)
	}
	if g.P[1].HP != hp {
		t.Fatalf("foe lost %d HP to a bubble that only popped near it", hp-g.P[1].HP)
	}
}

func TestBubbleBeamBubbleThatTouchesTheFoeHurtsItAndPops(t *testing.T) {
	g := bubbles()
	g.P[1].X = 420 // in the path
	hp := g.P[1].HP
	press(g, 0, Input{Fire: true})
	for n := 0; n < 60; n++ {
		g.Step(dt)
	}
	if g.P[1].HP != hp-3 || len(bubblesOf(g)) != 0 {
		t.Fatalf("HP %d -> %d, bubbles %d: want 3 damage and no bubble left", hp, g.P[1].HP, len(bubblesOf(g)))
	}
}

func TestBubbleBeamBubbleShotDownVanishesWithoutPopping(t *testing.T) {
	g := bubbles()
	g.P[1].X = 1500
	press(g, 0, Input{Fire: true})
	for n := 0; n < 10 && len(bubblesOf(g)) == 0; n++ {
		g.Step(dt)
	}
	for i := range g.Balls {
		if g.Balls[i].K == ballBubble {
			g.Balls[i].HP = 0
		}
	}
	for n := 0; n < 3; n++ {
		if len(filterEv(g.Step(dt), "bubblepop")) != 0 {
			t.Fatal("a bubble that was shot down popped")
		}
	}
	if len(bubblesOf(g)) != 0 {
		t.Fatal("a bubble with no HP is still there")
	}
}

func TestBubbleBeamCoolsDownAndIsNotBlownDuringAJump(t *testing.T) {
	g := bubbles()
	press(g, 0, Input{Skill: true}) // up in a jump
	press(g, 0, Input{Fire: true})
	if g.P[0].BubbleT != 0 || g.P[0].BubbleCD != 0 {
		t.Fatal("the beam started during a jump")
	}
	g = bubbles()
	press(g, 0, Input{Fire: true})
	if g.P[0].BubbleCD <= 0 {
		t.Fatal("no cooldown after the beam started")
	}
}

func filterEv(ev []Event, t string) []Event {
	var out []Event
	for _, e := range ev {
		if e.T == t {
			out = append(out, e)
		}
	}
	return out
}
