package main

import (
	"math"
	"testing"
)

// gmaxEev is a Gigantamax Eevee (slot 0, at 300,250) with a Snorlax `gap` in front of it.
func gmaxEev(gap float64) *Game {
	g := eev(gap)
	g.P[0].GmaxT = 100
	return g
}

func TestEeveeUltimateMakesItGigantamaxAndBigger(t *testing.T) {
	g := eev(400)
	gm := g.cfg.Eevee.Gigantamax
	if gm.Radius <= g.cfg.Eevee.Radius {
		t.Fatalf("gigantamax.radius %v should be bigger than Eevee's %v", gm.Radius, g.cfg.Eevee.Radius)
	}
	g.P[0].Charge = g.cfg.Eevee.Ultimate.Max
	gpress(g, Input{Ult: true})
	for n := 0; n < int(gm.RingDuration/dt)+10 && !g.P[0].gigantamax(); n++ {
		g.Step(dt)
	}
	if !g.P[0].gigantamax() || g.radius(0) != gm.Radius {
		t.Fatalf("Eevee did not become Gigantamax: GmaxT %v radius %v", g.P[0].GmaxT, g.radius(0))
	}
}

func TestHugDrawsFoeIntoTheChestAndRunsPastTheWall(t *testing.T) {
	g := gmaxEev(150)
	em := g.cfg.Eevee.Gigantamax.Embrace
	g.P[0].X, g.P[1].X = 300, 450
	press(g, 0, Input{Skill: true, DX: -1}) // run left, away from the foe, into the wall
	for n := 0; n < 40; n++ {
		g.Step(dt)
	}
	if g.P[0].X > 1 { // at the wall by now
		t.Fatalf("Eevee should have run to the wall, X = %v", g.P[0].X)
	}
	if !g.P[0].surfing() {
		t.Fatalf("the hug stopped at the wall, with %v of %v left", g.P[0].SurfLeft, em.Distance)
	}
	ticks := 0
	for g.P[0].surfing() && ticks < 600 {
		g.Step(dt)
		ticks++
	}
	if want := em.Distance / em.Speed; float64(ticks)*dt < want*0.3 {
		t.Fatalf("the hug ended too soon after the wall (%d ticks)", ticks)
	}
}

func TestHugCarriesTheFoeInsideItsFur(t *testing.T) {
	g := gmaxEev(120)
	press(g, 0, Input{Skill: true, DX: 1})
	hp := g.P[1].HP
	for n := 0; n < 60 && g.P[1].SurfBy == 0; n++ {
		g.Step(dt)
	}
	if g.P[1].SurfBy != 1 || g.P[1].HP >= hp {
		t.Fatalf("the foe was not caught and hurt: SurfBy %d HP %d/%d", g.P[1].SurfBy, g.P[1].HP, hp)
	}
	g.Step(dt)
	if d := math.Hypot(g.P[1].X-g.P[0].X, g.P[1].Y-g.P[0].Y); d > g.radius(0)*0.5 {
		t.Fatalf("the foe is %v from Eevee's middle, not in its chest", d)
	}
}

func TestSwiftStarsFallFromEeveesSideOfTheFoeAndHurtIt(t *testing.T) {
	g := gmaxEev(400) // Eevee on the left of the foe
	st := g.cfg.Eevee.Gigantamax.Stars
	press(g, 0, Input{Pounce: true})
	g.Step(dt)
	if len(g.Icicles) == 0 || !g.Icicles[0].St || g.Icicles[0].DX >= 0 {
		t.Fatalf("a star should be coming from the left: %+v", g.Icicles)
	}
	g.P[0].X, g.P[1].X = 1700, 1300 // now Eevee is on the right: the next stars come from the right
	hp, seen, right := g.P[1].HP, 0, false
	for n := 0; n < int((float64(st.Count)*st.Interval+st.FallDuration+1)/dt); n++ {
		for _, e := range g.Step(dt) {
			if e.T == "evstar" {
				seen++
			}
		}
		for _, ic := range g.Icicles {
			if ic.St && ic.DX > 0 {
				right = true
			}
		}
	}
	if seen != st.Count || !right {
		t.Fatalf("%d of %d stars landed, right-side star seen: %v", seen, st.Count, right)
	}
	if g.P[1].HP >= hp {
		t.Fatalf("the stars hurt no one")
	}
}

func TestSandAttackFansOutBehindEeveeTowardTheFoeAndKnocksItBackOncePerFan(t *testing.T) {
	g := gmaxEev(300)
	sd := g.cfg.Eevee.Gigantamax.Sand
	x0, hp := g.P[1].X, g.P[1].HP
	fans := evCount(press(g, 0, Input{Ram: true}), "evsand")
	if g.P[0].SandT <= 0 || len(g.Sands) != sd.Count {
		t.Fatalf("sand not started: SandT %v, %d fans", g.P[0].SandT, len(g.Sands))
	}
	for n := 0; n < int((float64(sd.Count)*sd.Interval+(sd.Length+sd.Width)/sd.Speed+1)/dt); n++ {
		g.P[1].ParalyzeT = 0
		for _, e := range g.Step(dt) {
			if e.T == "evsand" {
				fans++
			}
		}
	}
	if fans != sd.Count {
		t.Fatalf("%d of %d fans left", fans, sd.Count)
	}
	if want := hp - sd.Count*sd.Damage; g.P[1].HP > want {
		t.Fatalf("HP %d, want at most %d (one hit per fan)", g.P[1].HP, want)
	}
	if g.P[1].X <= x0 || len(g.Sands) != 0 || g.P[0].SandCD <= 0 {
		t.Fatalf("foe X %v (was %v) not knocked back, %d fans left, cd %v", g.P[1].X, x0, len(g.Sands), g.P[0].SandCD)
	}
}

func TestSwiftStarsRootEeveeWhileCallingAndKnockTheFoeAwayFromTheLanding(t *testing.T) {
	g := gmaxEev(400)
	st := g.cfg.Eevee.Gigantamax.Stars
	press(g, 0, Input{Pounce: true})
	x0 := g.P[0].X
	g.P[0].In = Input{DX: 1}
	g.Step(dt)
	if g.P[0].X != x0 {
		t.Fatalf("Eevee walked from %v to %v while calling stars", x0, g.P[0].X)
	}
	g.P[0].In = Input{}
	for n := 0; n < int((float64(st.Count)*st.Interval+0.1)/dt); n++ {
		g.Step(dt)
	}
	g.P[0].In = Input{DX: 1}
	g.Step(dt)
	if g.P[0].X == x0 {
		t.Fatalf("Eevee is still rooted after the stars were called")
	}
	g.P[0].In = Input{}
	g.P[1].X, g.P[1].Y = 1500, 600 // a foe near where a star lands, but not at its middle
	g.Icicles = []icicle{{Owner: 0, X: 1450, Y: 600, T: dt, St: true, DX: -1}}
	g.Step(dt)
	if g.P[1].X < 1500+st.Knockback-1 {
		t.Fatalf("the foe was pushed to %v, wanted at least %v", g.P[1].X, 1500+st.Knockback)
	}
}

func TestHugWrapsTheFoeInFurAndSlowsItAfterItIsLetGo(t *testing.T) {
	g := gmaxEev(120)
	em := g.cfg.Eevee.Gigantamax.Embrace
	press(g, 0, Input{Skill: true, DX: 1})
	for n := 0; n < 200 && !(g.P[1].FurT > 0); n++ {
		g.Step(dt)
	}
	if g.P[1].FurT <= 0 || g.P[1].SlowK != em.FurSlow {
		t.Fatalf("FurT %v SlowK %v: the foe should be furred and slowed", g.P[1].FurT, g.P[1].SlowK)
	}
	for n := 0; n < 600 && g.P[0].surfing(); n++ {
		g.Step(dt)
	}
	g.Step(dt)
	if g.P[1].FurT < em.FurDuration-0.2 || g.P[1].SlowT < em.FurDuration-0.2 {
		t.Fatalf("after the release fur %v slow %v, wanted about %v", g.P[1].FurT, g.P[1].SlowT, em.FurDuration)
	}
}

func TestChannelingDurationFreesEeveeBeforeTheStarsAndSandAreDone(t *testing.T) {
	for _, skill := range []string{"stars", "sand"} {
		g := gmaxEev(300)
		eg := &g.cfg.Eevee.Gigantamax
		eg.Stars.Count, eg.Stars.Interval, eg.Stars.ChannelingDuration = 5, 1, 1
		eg.Sand.Count, eg.Sand.Interval, eg.Sand.ChannelingDuration = 5, 1, 1
		in := Input{Pounce: true}
		timer := func() float64 { return g.P[0].StarT }
		if skill == "sand" {
			in, timer = Input{Ram: true}, func() float64 { return g.P[0].SandT }
		}
		press(g, 0, in)
		if got := g.P[0].ChanD; got < 0.9 || got > 1.05 || timer() <= 0 {
			t.Fatalf("%s: channel bar %v of %v, want the 1s channeling_duration", skill, g.P[0].ChanT, got)
		}
		g.P[0].In = Input{DX: 1}
		x := g.P[0].X
		steps(g, secs(0.5))
		if g.P[0].X != x {
			t.Fatalf("%s: walked inside channeling_duration", skill)
		}
		steps(g, secs(0.7))
		if timer() != 0 || g.P[0].ChanT != 0 {
			t.Fatalf("%s: still channeling at 1.2s", skill)
		}
		x = g.P[0].X
		steps(g, 3)
		if g.P[0].X == x {
			t.Fatalf("%s: still rooted after channeling_duration", skill)
		}
		if len(g.Stars)+len(g.Sands) == 0 {
			t.Fatalf("%s: the cast should still be going on after Eevee is free", skill)
		}
	}
}

func TestChannelingDurationZeroKeepsTheOldRootTimeAndNegativeIsRefused(t *testing.T) {
	g := gmaxEev(300)
	st := g.cfg.Eevee.Gigantamax.Stars
	press(g, 0, Input{Pounce: true})
	if want := float64(st.Count) * st.Interval; st.ChannelingDuration != 0 || want <= 0 || g.P[0].ChanD < want-0.1 {
		t.Fatalf("channel %v, want count x interval %v", g.P[0].ChanD, want)
	}
	for _, f := range []func(*Config){
		func(c *Config) { c.Eevee.Gigantamax.Stars.ChannelingDuration = -1 },
		func(c *Config) { c.Eevee.Gigantamax.Sand.ChannelingDuration = -1 },
	} {
		c := DefaultConfig()
		f(&c)
		if c.validate() == nil {
			t.Fatal("a negative channeling_duration should be refused")
		}
	}
}

func TestHugSilencesTheFoeForItsOwnTimeApartFromTheSlow(t *testing.T) {
	g := gmaxEev(120)
	g.cfg.Eevee.Gigantamax.Embrace.FurDuration = 5
	g.cfg.Eevee.Gigantamax.Embrace.SilenceDuration = 2
	press(g, 0, Input{Skill: true, DX: 1})
	for n := 0; n < 200 && !(g.P[1].FurT > 0); n++ {
		g.Step(dt)
	}
	for n := 0; n < 600 && g.P[0].surfing(); n++ {
		g.Step(dt)
	}
	g.Step(dt)
	if s := g.P[1].SilentT; s < 1.8 || s > 2.01 || g.P[1].SlowT < 4.8 {
		t.Fatalf("after the release silence %v (want about 2) slow %v (want about 5)", s, g.P[1].SlowT)
	}
}
