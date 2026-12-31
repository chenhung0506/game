package main

import (
	"math"
	"testing"
)

func gnClones(g *Game, owner int) int { return g.clonesOf(owner) }

func gnGame() *Game {
	g := duel(DefaultConfig(), greninja, pichu)
	g.P[0].FX, g.P[0].FY = 1, 0
	return g
}

// An X Slash leaves a clone where it began; one that cuts a foe leaves a second where it stopped.
func TestXSlashLeavesACloneAndAnotherWhenItCuts(t *testing.T) {
	g := gnGame()
	g.P[1].X = 480 // inside the 320 run (0.xx s)
	g.P[0].In = Input{Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30)
	if gnClones(g, 0) != 3 {
		t.Fatalf("%d clones after a slash that cut, want 3 (start, the cut, the end)", gnClones(g, 0))
	}
	if g.P[1].HP != g.cfg.maxHPOf(pichu)-g.cfg.Greninja.XSlash.Damage {
		t.Fatalf("foe HP %d, want it cut once", g.P[1].HP)
	}

	if got := g.P[0].X - 300; got < g.cfg.Greninja.XSlash.Distance-1 {
		t.Fatalf("Greninja stopped after %v: the slash passes through the foe", got)
	}
}

func TestXSlashBindsWhatItCuts(t *testing.T) {
	g := gnGame()
	g.P[1].X = 480
	g.P[0].In = Input{Skill: true}
	for n := 0; n < 20 && g.P[1].HP == g.cfg.maxHPOf(pichu); n++ {
		g.Step(dt)
		g.P[0].In = Input{}
	}
	if g.P[1].BoundT <= 0 || !g.P[1].BoundWater || g.P[1].StunT > 0 {
		t.Fatal("the foe it cut was not bound (or was stunned)")
	}
}

func TestXSlashThatMissesLeavesOnlyTheFirstClone(t *testing.T) {
	g := gnGame()
	g.P[1].X, g.P[1].Y = 900, 900
	g.P[0].In = Input{Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30)
	if gnClones(g, 0) != 1 || g.P[1].HP != g.cfg.maxHPOf(pichu) {
		t.Fatalf("%d clones, foe HP %d: want one clone and no damage", gnClones(g, 0), g.P[1].HP)
	}
	if got := g.P[0].X - 300; got < g.cfg.Greninja.XSlash.Distance-1 || got > g.cfg.Greninja.XSlash.Distance+1 {
		t.Fatalf("slashed %v, want %v", got, g.cfg.Greninja.XSlash.Distance)
	}
}

// A clone stands still, goes when its time is up, and goes when it is shot down.
func TestCloneLastsItsDurationAndHasHP(t *testing.T) {
	g := gnGame()
	g.cfg.Greninja.Clone.Duration = 1
	g.addClone(0, 100, 100)
	steps(g, 15)
	if gnClones(g, 0) != 1 {
		t.Fatal("the clone went early")
	}
	steps(g, 20)
	if gnClones(g, 0) != 0 {
		t.Fatal("the clone stayed past its duration")
	}
	g.addClone(0, 100, 100)
	for i := range g.Balls {
		g.Balls[i].HP = 0
	}
	g.Step(dt)
	if gnClones(g, 0) != 0 {
		t.Fatal("a clone with no HP stayed")
	}
}

func TestCloneLimitDropsTheOldest(t *testing.T) {
	g := gnGame()
	g.cfg.Greninja.Clone.Max = 2
	g.addClone(0, 10, 10)
	g.addClone(0, 20, 20)
	g.addClone(0, 30, 30)
	if gnClones(g, 0) != 2 || g.Balls[0].X != 20 {
		t.Fatalf("%d clones, first at %v: want the oldest gone", gnClones(g, 0), g.Balls[0].X)
	}
}

// Substitute: N clones within radius, the body lands within radius too.
func TestSubstituteSpawnsCloneAndMovesTheBody(t *testing.T) {
	g := gnGame()
	g.P[0].In = Input{Clone: true}
	g.Step(dt)
	sp := g.cfg.Greninja.Split
	if gnClones(g, 0) != sp.Count {
		t.Fatalf("%d clones, want %d", gnClones(g, 0), sp.Count)
	}
	for _, b := range g.Balls {
		if d := math.Hypot(b.X-300, b.Y-250); d > sp.Radius+1e-6 {
			t.Fatalf("a clone appeared %v away, radius %v", d, sp.Radius)
		}
	}
	if d := math.Hypot(g.P[0].X-300, g.P[0].Y-250); d > sp.Radius+1e-6 || d == 0 {
		t.Fatalf("the body moved %v, want within %v", d, sp.Radius)
	}
	if g.P[0].GrSplitCD == 0 {
		t.Fatal("no cooldown")
	}
}

// Water Shuriken: the body and every clone throw Count of them at the foe.
func TestWaterShurikenIsThrownByBodyAndEveryClone(t *testing.T) {
	g := gnGame()
	g.addClone(0, 300, 400)
	g.addClone(0, 300, 100)
	g.P[0].In = Input{Star: true}
	g.Step(dt)
	n := 0
	for _, b := range g.Balls {
		if b.K == ballWater && b.Owner == 0 {
			n++
		}
	}
	if want := 3 * g.cfg.Greninja.Shuriken.Count; n != want {
		t.Fatalf("%d shurikens, want %d", n, want)
	}
	steps(g, 60)
	if g.P[1].HP >= g.cfg.maxHPOf(pichu) {
		t.Fatal("no shuriken reached the foe")
	}
}

// The ultimate needs a full charge, throws a giant one from the body and each clone, and a blast hurts once per cast but pushes every time.
func TestGiantShurikenNeedsChargeThrowsFromClonesAndEveryOneBlasts(t *testing.T) {
	g := gnGame()
	g.addClone(0, 300, 400)
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	for _, b := range g.Balls {
		if b.K == ballGiantStar {
			t.Fatal("thrown with no charge")
		}
	}
	g.P[0].Charge = g.cfg.Greninja.Ultimate.Max
	g.Step(dt)
	g.P[0].In = Input{}
	if g.P[0].UltT <= 0 {
		t.Fatal("no gathering began")
	}
	steps(g, int((g.cfg.Greninja.GiantShuriken.RingDuration+g.cfg.Greninja.GiantShuriken.ChargeDuration)*tickRate)+2)
	n := 0
	for _, b := range g.Balls {
		if b.K == ballGiantStar {
			n++
		}
	}
	if n != 2 || g.P[0].Charge != 0 {
		t.Fatalf("%d giant shurikens, charge %v: want 2 and the charge spent", n, g.P[0].Charge)
	}
	g.P[0].In = Input{}
	steps(g, 90)
	gs := g.cfg.Greninja.GiantShuriken
	if lost := g.cfg.maxHPOf(pichu) - g.P[1].HP; lost != gs.ExplosionDamage+gs.CloneExplosionDamage { // the body's and the clone's shuriken each hurt
		t.Fatalf("foe lost %d, want %d: every giant shuriken hurts", lost, gs.ExplosionDamage+gs.CloneExplosionDamage)
	}
	if !g.P[1].Juggle && g.P[1].Z <= 0 {
		t.Fatalf("foe Z %v: not thrown up", g.P[1].Z)
	}
	g.relaunch(&g.P[1], gs.LaunchHeight, gs.LaunchDuration)
	steps(g, 60)
	if g.P[1].Z > gs.LaunchHeight+1e-6 {
		t.Fatalf("foe Z %v: the height stacked past %v", g.P[1].Z, gs.LaunchHeight)
	}
}

func TestGreninjaConfigLoads(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	cfg.Greninja.Clone.HP = 0
	if err := cfg.validate(); err == nil {
		t.Fatal("clone hp 0 was accepted")
	}
}

// Every clone already out slashes at the foe nearest to it too, and cuts it.
func TestClonesSlashWithTheBody(t *testing.T) {
	g := gnGame()
	g.cfg.Greninja.XSlash.CloneDamage = 7 // not the body's number
	g.P[0].X, g.P[0].Y = 300, 900         // the body's own slash goes off to the side and misses
	g.P[0].FX, g.P[0].FY = -1, 0
	g.addClone(0, 700, 250) // 200 from the foe at 900,250
	g.P[0].In = Input{Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30)
	if g.P[1].HP != g.cfg.maxHPOf(pichu)-7 {
		t.Fatalf("foe HP %d, want one cut from the clone (7)", g.P[1].HP)
	}
	for _, b := range g.Balls {
		if b.K == ballClone && b.Left != 0 {
			t.Fatal("a clone is still running")
		}
	}
	if g.P[1].BoundT > 0 || g.P[1].StunT > 0 {
		t.Fatal("a clone's cut bound the foe")
	}
}

// The ring part of the gathering can be broken (the charge goes); the charge part cannot.
func TestGiantShurikenGatheringRingBreaksChargeDoesNot(t *testing.T) {
	gs := DefaultConfig().Greninja.GiantShuriken
	for _, c := range []struct {
		name  string
		after float64 // seconds into the gathering when the stun comes
		holds bool
	}{{"ring", gs.RingDuration / 2, false}, {"charge", gs.RingDuration + gs.ChargeDuration/2, true}} {
		g := gnGame()
		g.P[0].Charge = g.cfg.Greninja.Ultimate.Max
		g.P[0].In = Input{Ult: true}
		g.Step(dt)
		g.P[0].In = Input{}
		steps(g, int(c.after*tickRate))
		g.stun(&g.P[0], 1)
		g.Step(dt)
		if got := g.P[0].UltT > 0; got != c.holds {
			t.Fatalf("%s: gathering after a stun = %v, want %v", c.name, got, c.holds)
		}
	}
}

// A shuriken a clone threw does the clone's damage, the body's does the body's.
func TestCloneShurikenAndGiantDoTheirOwnDamage(t *testing.T) {
	for _, c := range []struct{ name string }{{"shuriken"}, {"giant"}} {
		g := gnGame()
		sh, gs := &g.cfg.Greninja.Shuriken, &g.cfg.Greninja.GiantShuriken
		sh.Count, sh.Damage, sh.CloneDamage = 1, 0, 9 // the body's own do nothing, so what lands is the clone's
		gs.ExplosionDamage, gs.CloneExplosionDamage = 0, 17
		g.P[0].X, g.P[0].Y = 300, 900
		g.addClone(0, 300, 250)
		g.P[0].Charge = g.cfg.Greninja.Ultimate.Max
		if c.name == "shuriken" {
			g.P[0].In = Input{Star: true}
		} else {
			gs.RingDuration, gs.ChargeDuration = 0, 0
			g.P[0].In = Input{Ult: true}
		}
		g.Step(dt)
		g.P[0].In = Input{}
		steps(g, 90)
		want := 9
		if c.name == "giant" {
			want = 17
		}
		if got := g.cfg.maxHPOf(pichu) - g.P[1].HP; got != want {
			t.Fatalf("%s: foe lost %d, want %d (the clone's number)", c.name, got, want)
		}
	}
}

func TestGiantShurikenClashDamageIsTheClonesOwn(t *testing.T) {
	g := gnGame()
	gs := &g.cfg.Greninja.GiantShuriken
	gs.ContactDamage, gs.CloneContactDamage = 3, 8
	if got := g.ballDamage(&Ball{K: ballGiantStar, Clone: true}); got != 8 {
		t.Fatalf("a clone's giant shuriken clashes for %d, want 8", got)
	}
	if got := g.ballDamage(&Ball{K: ballGiantStar}); got != 3 {
		t.Fatalf("the body's clashes for %d, want 3", got)
	}
}

// A giant shuriken's blast holds every foe it hits in water; one out of reach is left alone.
func TestGiantBlastBindsWhatItHits(t *testing.T) {
	g := gnGame()
	g.cfg.Greninja.GiantShuriken.Bind = 1.5
	b := &Ball{K: ballGiantStar, Owner: 0, X: g.P[1].X, Y: g.P[1].Y}
	g.giantBlast(b)
	if p := g.P[1]; p.BoundT < 1.4 || !p.BoundWater || p.StunT > 0 {
		t.Fatalf("hit foe: BoundT %v water %v stun %v, want a water bind and no stun", p.BoundT, p.BoundWater, p.StunT)
	}
	g.P[1].BoundT, g.P[1].BoundWater = 0, false
	b.X += g.cfg.Greninja.GiantShuriken.ExplosionRadius + 500
	g.giantBlast(b)
	if g.P[1].BoundT > 0 {
		t.Fatal("a foe outside the blast was bound")
	}
}

func TestCloneSlashDoesNotGoAtAFoeInTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(greninja, pichu)
	g.P[1].X, g.P[1].Y = g.P[0].X, g.P[0].Y+300
	g.P[1].Unseen = true
	g.addClone(0, g.P[0].X, g.P[0].Y)
	g.stepGreninja(0, Input{Skill: true, DY: -1}, 1.0/tickRate)
	if b := g.Balls[0]; b.DX != 0 || b.DY != -1 {
		t.Fatal("the clone must dash the stick's way:", b.DX, b.DY)
	}
}

func TestGiantShurikenGoesToTheDraggedSpot(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(greninja, pichu)
	g.P[1].X, g.P[1].Y = g.P[0].X+600, g.P[0].Y
	g.P[1].Unseen = true
	u := g.cfg.Greninja.Ultimate
	g.P[0].Charge = u.Max
	g.stepGreninjaUltimate(0, Input{Ult: true}, u, 1.0/tickRate)
	if g.P[0].Charge != u.Max {
		t.Fatal("a tap with nobody in sight spent the charge")
	}
	g.addClone(0, g.P[0].X+100, g.P[0].Y)
	g.stepGreninjaUltimate(0, Input{Ult: true, CastY: 0.5}, u, 1.0/tickRate)
	wx, wy := g.P[0].X, g.P[0].Y+0.5*g.cfg.Greninja.GiantShuriken.AimRange
	g.throwGiants(0)
	for _, b := range g.Balls {
		if b.K == ballGiantStar && (math.Abs(b.X+b.DX*b.Left-wx) > 1e-6 || math.Abs(b.Y+b.DY*b.Left-g.clampY(wy)) > 1e-6) {
			t.Fatal("not headed for the spot:", b.X, b.Y, b.DX, b.DY, b.Left)
		}
	}
}
