package main

import "testing"

// ashFoe is an Ash (slot 0) with a Snorlax (slot 1) `gap` in front of it.
func ashFoe(gap float64) *Game {
	g := duel(DefaultConfig(), ash, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+gap, g.P[0].Y
	return g
}

func punch(g *Game, n int) {
	press(g, 0, Input{CPunch: true})
	steps(g, int(g.cfg.Ash.ComboPunch.Duration[n]*tickRate)+2)
}

func TestComboPunchHitsFourTimesWithTheConfiguredDamage(t *testing.T) {
	g := ashFoe(60)
	cp := g.cfg.Ash.ComboPunch
	hp, want := g.P[1].HP, 0
	for n := 0; n < comboPunchBlows; n++ {
		g.P[1].StunT = 0
		g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
		punch(g, n)
		want += cp.Damage[n]
		if g.P[1].HP != hp-want {
			t.Fatalf("after blow %d foe HP %d, want %d", n+1, g.P[1].HP, hp-want)
		}
	}
	if g.P[0].CbChain || g.P[0].CbCD <= 0 {
		t.Fatalf("after the fourth blow: chain %v, cooldown %v", g.P[0].CbChain, g.P[0].CbCD)
	}
}

func TestComboPunchSendsAHitEventAndMissesAFoeOutOfReach(t *testing.T) {
	g := ashFoe(60)
	g.P[0].CbX, g.P[0].CbY = 1, 0
	var got bool
	for _, e := range g.comboPunchStrike(0) {
		got = got || (e.T == "cphit" && e.K == 0)
	}
	if !got {
		t.Fatal("no cphit event for a foe in the fan")
	}
	g = ashFoe(900)
	g.P[0].CbX, g.P[0].CbY = 1, 0
	hp := g.P[1].HP
	if ev := g.comboPunchStrike(0); len(ev) != 0 || g.P[1].HP != hp {
		t.Fatalf("a foe out of reach was hit: %v, HP %d -> %d", ev, hp, g.P[1].HP)
	}
}

func TestComboPunchChainEndsWhenItsWindowRunsOutAndIsRootedWhileSwinging(t *testing.T) {
	g := ashFoe(60)
	press(g, 0, Input{CPunch: true})
	if g.P[0].CbT <= 0 {
		t.Fatal("a swing should be on")
	}
	x := g.P[0].X
	g.P[0].In = Input{DX: -1}
	g.Step(dt)
	if g.P[0].X < x-1e-9 && g.P[0].CbT > 0 {
		t.Fatalf("walked while swinging: %v -> %v", x, g.P[0].X)
	}
	g.P[0].In = Input{}
	steps(g, int((g.cfg.Ash.ComboPunch.Duration[0]+g.cfg.Ash.ComboPunch.UseWindow)*tickRate)+4)
	if g.P[0].CbChain || g.P[0].CbCD <= 0 {
		t.Fatalf("chain %v cooldown %v after the window", g.P[0].CbChain, g.P[0].CbCD)
	}
}

func TestComboPunchStunCutsTheChainShortWithACooldown(t *testing.T) {
	g := ashFoe(60)
	press(g, 0, Input{CPunch: true})
	g.stun(&g.P[0], 1)
	g.Step(dt)
	if g.P[0].CbT != 0 || g.P[0].CbChain || g.P[0].CbCD <= 0 {
		t.Fatalf("after a stun: swing %v chain %v cooldown %v", g.P[0].CbT, g.P[0].CbChain, g.P[0].CbCD)
	}
}

func TestPersonsAshMainButtonIsTheVolley(t *testing.T) {
	in := personsInput(ash, Input{Skill: true, Tree: true})
	if !in.Volley || in.CPunch || in.Kick || !in.Skill {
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

func TestComboPunchHitsStackTheNextBurstPunchAndAreSpentOnIt(t *testing.T) {
	cfg := DefaultConfig()
	bp, cp := cfg.Ash.BurstPunch, cfg.Ash.ComboPunch
	if bp.ChargeDuration != 2 || bp.Count != 50 {
		t.Fatalf("defaults: charge %v count %d, want 2 and 50", bp.ChargeDuration, bp.Count)
	}
	g := ashFoe(60)
	for n := 0; n < 2; n++ { // two blows that hit
		g.P[1].StunT = 0
		g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
		punch(g, n)
	}
	if g.P[0].CbHits != 2 {
		t.Fatalf("stack %d after two hits, want 2", g.P[0].CbHits)
	}
	g.takeBurstBonus(&g.P[0])
	if want := bp.ChargeDuration - 2*cp.BurstChargeReduction; g.P[0].BpCharge < want-1e-9 || g.P[0].BpCharge > want+1e-9 {
		t.Fatalf("charge %v, want %v", g.P[0].BpCharge, want)
	}
	if g.P[0].BpCount != bp.Count+2*cp.BurstCountBonus || g.P[0].CbHits != 0 {
		t.Fatalf("count %d (want %d), stack left %d", g.P[0].BpCount, bp.Count+2*cp.BurstCountBonus, g.P[0].CbHits)
	}
}

func TestComboPunchThatMissesDoesNotStackAndTheStackFadesWithoutHits(t *testing.T) {
	g := ashFoe(900)
	punch(g, 0)
	if g.P[0].CbHits != 0 {
		t.Fatalf("a blow in the air stacked %d", g.P[0].CbHits)
	}
	g = ashFoe(60)
	punch(g, 0)
	if g.P[0].CbHits != 1 {
		t.Fatalf("stack %d, want 1", g.P[0].CbHits)
	}
	g.P[1].X = 5000 // out of reach: no more hits
	steps(g, int(g.cfg.Ash.ComboPunch.BurstResetTime*tickRate)+3)
	if g.P[0].CbHits != 0 {
		t.Fatalf("stack %d after %vs without a hit, want 0", g.P[0].CbHits, g.cfg.Ash.ComboPunch.BurstResetTime)
	}
}

func TestBurstPunchChargeNeverGoesBelowZeroAndCountIsCapped(t *testing.T) {
	g := ashFoe(60)
	g.P[0].CbHits = 100
	g.takeBurstBonus(&g.P[0])
	if g.P[0].BpCharge != 0 || g.P[0].BpCount != maxBursts {
		t.Fatalf("charge %v count %d, want 0 and %d", g.P[0].BpCharge, g.P[0].BpCount, maxBursts)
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
