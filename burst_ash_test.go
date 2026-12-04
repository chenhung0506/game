package main

import "testing"

// ashFoe is an Ash (slot 0) with a Snorlax (slot 1) `gap` in front of it.
func ashFoe(gap float64) *Game {
	g := duel(DefaultConfig(), ash, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+gap, g.P[0].Y
	return g
}

func TestPersonsAshMainButtonIsTheVolley(t *testing.T) {
	in := personsInput(ash, Input{Skill: true, Tree: true})
	if !in.Volley || in.Kick || !in.Skill {
		t.Fatalf("Skill -> Volley, Tree -> Skill expected, got %+v", in)
	}
}

func TestAshBurstPunchComesOutOnTheFoeAndBlastsItWithAshsOwnNumbers(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Ash.BurstPunch.SlideDistance, cfg.Ash.BurstPunch.SlideDuration = 0, 0
	cfg.Ash.BurstPunch.Distance = 300
	cfg.Ash.BurstPunch.Radius, cfg.Ash.BurstPunch.Height = 10, 100 // a thin cylinder on the foe: the explosions cannot miss it
	g := duel(cfg, ash, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+200, g.P[0].Y
	hp := g.P[1].HP
	g.P[0].BurstQ = true // the volley's last punch queues it
	g.Step(dt)
	steps(g, int((cfg.Ash.BurstPunch.ChargeDuration+cfg.Ash.BurstPunch.Duration)*tickRate)+10)
	if g.P[1].HP >= hp {
		t.Fatalf("foe HP %d, was %d: the explosions did not touch it", g.P[1].HP, hp)
	}
	if g.P[0].BpCD <= 0 {
		t.Fatal("no cooldown")
	}
}

func TestAshBurstPunchIsNotUltimateDamage(t *testing.T) {
	g := duel(DefaultConfig(), ash, snorlax)
	g.Bursts = append(g.Bursts, burstCast{Owner: 0, Count: 5, X: g.P[1].X, Y: g.P[1].Y})
	g.stepBursts(dt)
	if g.ultNow {
		t.Fatal("ultNow left on")
	}
	if g.Bursts[0].Ult {
		t.Fatal("Ash's cast marked as ultimate")
	}
}

func TestBurstPunchEndsWithABigExplosionAtTheTopThatHurtsOncePerCast(t *testing.T) {
	cfg := DefaultConfig()
	b := &cfg.Ash.BurstPunch
	b.Radius, b.Height, b.ExplosionDamage, b.Duration = 10, 100, 0, 0
	b.FinaleDamage, b.FinaleRadius = 17, 150
	g := duel(cfg, ash, snorlax)
	g.P[1].X, g.P[1].Y = 500, 400
	hp := g.P[1].HP
	g.Bursts = append(g.Bursts, burstCast{Owner: 0, Count: 3, X: 500, Y: 400})
	var fin int
	for k := 0; k < 10; k++ {
		for _, e := range g.stepBursts(dt) {
			if e.T == "bpfinale" {
				fin++
			}
		}
	}
	if fin != 1 || g.P[1].HP != hp-17 {
		t.Fatalf("%d finales, foe HP %d -> %d, want one and -17", fin, hp, g.P[1].HP)
	}
	g.cfg.Ash.BurstPunch.FinaleRadius = 0 // no radius, no finale
	g.Bursts = append(g.Bursts, burstCast{Owner: 0, Count: 3, X: 500, Y: 400})
	hp = g.P[1].HP
	for k := 0; k < 10; k++ {
		g.stepBursts(dt)
	}
	if g.P[1].HP != hp {
		t.Fatalf("a finale with no radius hurt: %d -> %d", hp, g.P[1].HP)
	}
}
