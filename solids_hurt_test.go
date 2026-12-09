package main

import "testing"

// ---- skills that wear down the fixed things of the court: a pillar, a stone, a rock ----

// solidsGame is a duel with a pillar, a stone of the opponent's and a rock of the court at the same spot (x, 250), far from both bodies' reach.
func solidsGame(cfg Config, a, b int, x float64) *Game {
	g := duel(cfg, a, b)
	g.P[0].X, g.P[0].Y = 500, 250
	g.P[1].X, g.P[1].Y = 900, 700
	g.Balls = append(g.Balls,
		Ball{K: ballPillar, Owner: 1, X: x, Y: 250, HP: 100, Life: 20},
		Ball{K: ballStone, Owner: 1, X: x, Y: 250, HP: 100, Life: 20},
		Ball{K: ballRock, Owner: -1, X: x, Y: 250, HP: 100, Life: 20},
		Ball{K: ballPillar, Owner: 0, X: x, Y: 250, HP: 100, Life: 20}) // its own: left alone
	return g
}

func solidHPs(g *Game) (foe, own int) {
	for _, k := range []int{ballPillar, ballStone, ballRock} {
		for _, b := range ballsOfKind(g, k) {
			if b.Owner == 0 {
				own = b.HP
			} else if foe == 0 || b.HP < foe {
				foe = b.HP
			}
		}
	}
	return
}

func TestAVoltTackleDashWearsSolidsDownOncePerDash(t *testing.T) {
	cfg := DefaultConfig()
	vt := cfg.Pikachu.VoltTackle
	g := solidsGame(cfg, pikachu, snorlax, 540)
	g.P[0].In = Input{DX: 1, Skill: true}
	steps(g, 3) // the dash runs through the spot and goes on
	if foe, own := solidHPs(g); foe != 100-vt.Damage || own != 100 {
		t.Fatalf("solids %d (foe's and court's) / %d (own), want %d / 100", foe, own, 100-vt.Damage)
	}
}

func TestATailWhipWearsSolidsDownInItsFan(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Gyarados.TailWhip.Damage = 9
	g := solidsGame(cfg, gyarados, pikachu, 600)
	g.P[0].TailX, g.P[0].TailY = 1, 0
	g.whip(0)
	if foe, own := solidHPs(g); foe != 91 || own != 100 {
		t.Fatalf("solids %d / %d, want 91 / 100", foe, own)
	}
}

func TestAGiantShurikenBlastAndALightningBoltWearSolidsDown(t *testing.T) {
	cfg := DefaultConfig()
	gs := cfg.Greninja.GiantShuriken
	g := solidsGame(cfg, greninja, pikachu, 600)
	g.giantBlast(&Ball{K: ballGiantStar, Owner: 0, X: 600, Y: 250})
	if foe, own := solidHPs(g); foe != 100-gs.ExplosionDamage || own != 100 {
		t.Fatalf("solids %d / %d after the blast, want %d / 100", foe, own, 100-gs.ExplosionDamage)
	}
}

func TestAFreezeBeamWearsSolidsDownEveryIntervalNotEveryTick(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Vulpix.FreezeBeam.Damage, cfg.Vulpix.FreezeBeam.Interval, cfg.Vulpix.FreezeBeam.Width = 10, 0.5, 40
	g := solidsGame(cfg, vulpix, pikachu, 600)
	g.P[0].FBeamX, g.P[0].FBeamY = 800, 250
	g.beamHits(0)
	g.beamHits(0)
	if foe, _ := solidHPs(g); foe != 90 {
		t.Fatalf("solid HP %d after two ticks, want one hit (90)", foe)
	}
	for i := range g.Balls {
		g.Balls[i].SolidCD = 0
	}
	g.beamHits(0)
	if foe, _ := solidHPs(g); foe != 80 {
		t.Fatalf("solid HP %d after the interval, want 80", foe)
	}
}

func TestACourtRockIsWornDownByASkillOfEitherSide(t *testing.T) {
	g := solidsGame(DefaultConfig(), pikachu, snorlax, 600)
	for slot := 0; slot < 2; slot++ {
		g.hurtClones(slot, anyReach, 5, circle(600, 250, 10))
	}
	for _, b := range ballsOfKind(g, ballRock) {
		if b.HP != 90 {
			t.Fatalf("rock HP %d, want 90", b.HP)
		}
	}
}
