package main

import "testing"

// volley presses the main button and runs until the volley is over (and the cooldown with it, when `cool`).
func volley(g *Game, in Input) {
	in.Volley = true
	press(g, 0, in)
	for n := 0; n < 600 && (g.P[0].CvT > 0 || g.P[0].CvLeft > 0); n++ {
		g.Step(dt)
	}
}

func countPunches(events []Event, n *int) {
	for _, e := range events {
		if e.T == "cvpunch" {
			*n++
		}
	}
}

func TestVolleyThrowsAsManyPunchesAsVolleysHaveHitBeforeIt(t *testing.T) {
	g := ashFoe(60)
	v := g.cfg.Ash.CometPunchV2
	for level := 0; level < len(v.Punches)-1; level++ {
		g.P[0].CvCD = 0
		g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
		g.P[1].StunT = 0
		hp := g.P[1].HP
		n := 0
		g.P[0].In = Input{Volley: true}
		for k := 0; k < 600 && (k == 0 || g.P[0].CvT > 0 || g.P[0].CvLeft > 0); k++ {
			countPunches(g.Step(dt), &n)
		}
		if n != v.Punches[level] {
			t.Fatalf("level %d: %d punches, want %d", level, n, v.Punches[level])
		}
		if g.P[1].HP >= hp || g.P[0].CvLevel != level+1 {
			t.Fatalf("level %d: foe HP %d (was %d), count now %d", level, g.P[1].HP, hp, g.P[0].CvLevel)
		}
		g.P[0].In = Input{}
		g.Step(dt)
	}
}

func TestVolleyThatHitsNoOneDoesNotCountAndNothingResetsTheCountButTheBurstPunch(t *testing.T) {
	g := ashFoe(900)
	g.P[0].CvLevel = 2
	volley(g, Input{})
	if g.P[0].CvLevel != 2 || g.P[0].CvCD <= 0 {
		t.Fatalf("count %d cooldown %v after a volley in the air", g.P[0].CvLevel, g.P[0].CvCD)
	}
	g.P[0].In = Input{}
	steps(g, 30*60) // a long time
	if g.P[0].CvLevel != 2 {
		t.Fatalf("count %d: it faded", g.P[0].CvLevel)
	}
}

func TestLastVolleyIsFollowedByTheBurstPunchWhichResetsTheCount(t *testing.T) {
	g := ashFoe(60)
	v := g.cfg.Ash.CometPunchV2
	g.P[0].CvLevel = len(v.Punches) - 1
	volley(g, Input{})
	steps(g, 2)
	if g.P[0].BpT <= 0 && g.P[0].BpS <= 0 && len(g.Bursts) == 0 {
		t.Fatal("the Burst Punch did not start after the last volley")
	}
	if g.P[0].CvLevel != 0 || g.P[0].BurstQ {
		t.Fatalf("count %d, queued %v", g.P[0].CvLevel, g.P[0].BurstQ)
	}
}

func TestVolleySlidesAlongTheStickNotTowardsTheFoe(t *testing.T) {
	g := ashFoe(400)
	y0 := g.P[0].Y
	g.P[0].In = Input{Volley: true, DY: 1} // the stick is held all through the volley
	for k := 0; k < 600 && (k == 0 || g.P[0].CvT > 0 || g.P[0].CvLeft > 0); k++ {
		g.Step(dt)
	}
	if g.P[0].Y-y0 < 0.5*g.cfg.Ash.CometPunchV2.StepDistance {
		t.Fatalf("slid %v along the stick", g.P[0].Y-y0)
	}
	if g.P[0].X > 300+1 {
		t.Fatalf("it went towards the foe: x %v", g.P[0].X)
	}
}

func TestVolleyCannotBeUsedAgainUntilItsCooldownIsOver(t *testing.T) {
	g := ashFoe(60)
	volley(g, Input{})
	g.P[0].In = Input{}
	g.Step(dt)
	press(g, 0, Input{Volley: true})
	if g.P[0].CvT > 0 {
		t.Fatal("a second volley started during the cooldown")
	}
}

func TestTreeSlamAndHighJumpKickThatLandGiveAPointTowardsTheNextVolleyLevel(t *testing.T) {
	cfg := DefaultConfig()
	g := duel(cfg, ash, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
	g.P[0].TreeX, g.P[0].TreeY = 1, 0
	g.smashTree(0)
	if g.P[0].CvLevel != 1 {
		t.Fatalf("level %d after the tree landed, want 1", g.P[0].CvLevel)
	}
	g.P[1].X, g.P[1].Y = g.P[0].X+1500, g.P[0].Y
	g.smashTree(0)
	if g.P[0].CvLevel != 1 {
		t.Fatalf("level %d after a tree that missed, want 1", g.P[0].CvLevel)
	}
	g = duel(cfg, ash, snorlax)
	g.P[1].X, g.P[1].Y = g.P[0].X+300, g.P[0].Y
	press(g, 0, Input{Kick: true})
	for n := 0; n < 300 && (g.P[0].KickPhase != kickNone || n < 2); n++ {
		g.Step(dt)
	}
	if g.P[0].CvLevel != 1 {
		t.Fatalf("level %d after the kick landed, want 1", g.P[0].CvLevel)
	}
	g.P[0].CvLevel = len(cfg.Ash.CometPunchV2.Punches) - 1
	g.volleyPoint(&g.P[0])
	if g.P[0].CvLevel != len(cfg.Ash.CometPunchV2.Punches)-1 {
		t.Fatalf("level went past the last one: %d", g.P[0].CvLevel)
	}
}
