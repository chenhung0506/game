package main

import "testing"

// ---- skills that hurt by area, line or body also hurt Greninja's clones ----

// cloneOf is a clone of slot 1 (a Greninja) left at (x, y), and its index in g.Balls.
func cloneOf(g *Game, x, y float64) int {
	g.addClone(1, x, y)
	for k := len(g.Balls) - 1; k >= 0; k-- {
		if g.Balls[k].K == ballClone {
			return k
		}
	}
	return -1
}

func TestSurfBreaksAGreninjaCloneItRunsOver(t *testing.T) {
	cfg := DefaultConfig()
	g := gya(cfg, greninja)
	g.P[1].X, g.P[1].Y = 1800, 900 // the body is out of the way
	k := cloneOf(g, 500, 250)      // on the wave's road, 200 ahead of Gyarados
	hp0 := g.Balls[k].HP
	press(g, 0, Input{Skill: true})
	for i := 0; i < int(1.5*tickRate); i++ {
		g.Step(dt)
	}
	for _, b := range g.Balls {
		if b.K == ballClone && b.HP >= hp0 {
			t.Fatalf("the wave left the clone unhurt: hp %d (was %d)", b.HP, hp0)
		}
	}
}

func TestTreeSlamHurtsAGreninjaClone(t *testing.T) {
	cfg := DefaultConfig()
	g := duel(cfg, ash, greninja)
	g.P[1].X, g.P[1].Y = 1800, 900
	g.P[0].X, g.P[0].Y, g.P[0].TreeX, g.P[0].TreeY = 300, 250, 1, 0
	k := cloneOf(g, 300+cfg.Ash.TreeSlam.TrunkLength/2, 250) // on the trunk
	hp0 := g.Balls[k].HP
	g.smashTree(0)
	if g.Balls[k].HP >= hp0 {
		t.Fatalf("the tree left the clone unhurt: hp %d (was %d)", g.Balls[k].HP, hp0)
	}
}

func TestACloneOutOfReachOfASkillIsNotHurt(t *testing.T) {
	cfg := DefaultConfig()
	g := duel(cfg, ash, greninja)
	g.P[1].X, g.P[1].Y = 1800, 900
	g.P[0].X, g.P[0].Y, g.P[0].TreeX, g.P[0].TreeY = 300, 250, 1, 0
	k := cloneOf(g, 300, 250+900) // far to the side
	hp0 := g.Balls[k].HP
	g.smashTree(0)
	if g.Balls[k].HP != hp0 {
		t.Fatalf("a clone far from the tree was hurt: %d -> %d", hp0, g.Balls[k].HP)
	}
}

func TestASkillDoesNotHurtItsOwnSidesClones(t *testing.T) {
	cfg := DefaultConfig()
	g := duel(cfg, greninja, ash) // slot 0 is the Greninja: its clones are on Ash's foes' side, not Ash's
	g.P[1].X, g.P[1].Y, g.P[1].TreeX, g.P[1].TreeY = 900, 250, -1, 0
	g.addClone(0, 900-cfg.Ash.TreeSlam.TrunkLength/2, 250)
	g.P[0].X, g.P[0].Y = 1800, 900
	var k int
	for i, b := range g.Balls {
		if b.K == ballClone {
			k = i
		}
	}
	hp0 := g.Balls[k].HP
	g.smashTree(1) // Ash's tree falls on Greninja's clone: it is the foe's
	if g.Balls[k].HP >= hp0 {
		t.Fatalf("the foe's clone was not hurt: %d", g.Balls[k].HP)
	}
	g2 := duel(cfg, ash, greninja)
	g2.P[0].X, g2.P[0].Y, g2.P[0].TreeX, g2.P[0].TreeY = 300, 250, 1, 0
	g2.P[1].X, g2.P[1].Y = 1800, 900
	g2.addClone(0, 300+cfg.Ash.TreeSlam.TrunkLength/2, 250) // Ash's own clone (slot 0, owner 0): the same side, not hurt
	for i, b := range g2.Balls {
		if b.K == ballClone {
			hp := b.HP
			g2.smashTree(0)
			if g2.Balls[i].HP != hp {
				t.Fatalf("a clone on the skill's own side was hurt: %d -> %d", hp, g2.Balls[i].HP)
			}
		}
	}
}
