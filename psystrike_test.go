package main

import (
	"math"
	"testing"
)

// psystrikeDuel is Mew (slot 0) with a full charge 400 from a Snorlax (slot 1).
func psystrikeDuel(t *testing.T) *Game {
	t.Helper()
	g := duel(DefaultConfig(), mew, snorlax)
	g.P[0].X, g.P[0].Y = 600, 500
	g.P[1].X, g.P[1].Y = 1000, 500
	g.P[0].Charge = g.cfg.Mew.Ultimate.Max
	return g
}

func stepFor(g *Game, seconds float64) { mewSteps(g, int(seconds*tickRate+0.5), Input{}) }

func TestOrbArcsBendByTheirAngleAndComeToTheFoe(t *testing.T) {
	for _, deg := range []float64{10, 60, 180, 240, 300} {
		for _, turn := range []float64{1, -1} {
			o := arcTo(100, 100, 400, 250, deg*math.Pi/180, turn)
			if x, y, _, _ := o.at(o.length()); math.Hypot(x-400, y-250) > 1e-6 {
				t.Fatalf("%v degrees, side %v: ends at (%v, %v)", deg, turn, x, y)
			}
			// the middle of the arc bulges to the side turn says
			if x, y, _, _ := o.at(o.length() / 2); turn*((x-100)*150-(y-100)*300) <= 0 {
				t.Fatalf("%v degrees, side %v: bulges the wrong way, (%v, %v)", deg, turn, x, y)
			}
		}
	}
}

func TestOrbPathIsHalfACircleThenTheTangent(t *testing.T) {
	o := orbPath{X0: 0, Y0: 0, CX: 100, CY: 0, Turn: 1, Angle: math.Pi}
	for _, c := range []struct{ s, x, y float64 }{
		{0, 0, 0}, {50 * math.Pi, 100, -100}, {100 * math.Pi, 200, 0}, {100*math.Pi + 30, 200, 30},
	} {
		if x, y, _, _ := o.at(c.s); math.Hypot(x-c.x, y-c.y) > 1e-6 {
			t.Fatalf("at %v: got (%v, %v), want (%v, %v)", c.s, x, y, c.x, c.y)
		}
	}
}

func TestPsystrikeThrowsItsOrbsAndTheMissesLieDown(t *testing.T) {
	g := psystrikeDuel(t)
	ps := g.cfg.Mew.Psystrike
	mewSteps(g, 1, Input{Ult: true})
	if g.P[0].Charge >= 1 || g.P[0].UltT <= 0 {
		t.Fatalf("no gathering: charge %v, uct %v", g.P[0].Charge, g.P[0].UltT)
	}
	g.P[1].X, g.P[1].Y = 1000, 500
	g.P[1].Z = 1000 // out of every orb's height band
	for n := 0; n < int((ps.RingDuration+ps.Duration)*30)+2; n++ {
		g.P[1].Z = 1000
		mewSteps(g, 1, Input{})
	}
	if g.P[0].PsStormT != 0 || g.P[0].PsShot != ps.Count {
		t.Fatalf("still holding: %v, shot %d of %d", g.P[0].PsStormT, g.P[0].PsShot, ps.Count)
	}
	for n := 0; n < 3*tickRate; n++ {
		g.P[1].Z = 1000
		mewSteps(g, 1, Input{})
	}
	pink, black := 0, 0
	for _, b := range g.Balls {
		if b.K != ballOrb || b.Phase != orbLying {
			t.Fatalf("ball %d still in phase %d", b.K, b.Phase)
		}
		if b.Black {
			black++
		} else {
			pink++
		}
	}
	if pink != ps.Count/2 || black != ps.Count/2 {
		t.Fatalf("pink %d, black %d", pink, black)
	}
}

func TestPsystrikeOrbsHurtTheFoeWithTheOrbsDamage(t *testing.T) {
	g := psystrikeDuel(t)
	g.cfg.Mew.Psystrike.Count = 1
	hp := g.P[1].HP
	mewSteps(g, 1, Input{Ult: true})
	stepFor(g, 4)
	if got := hp - g.P[1].HP; got != g.cfg.Mew.Orb.Damage {
		t.Fatalf("damage %d, want %d", got, g.cfg.Mew.Orb.Damage)
	}
}

func TestPsystrikeChannelLetsMewWalkAndOnlyTheRingCanBeBroken(t *testing.T) {
	g := psystrikeDuel(t)
	mewSteps(g, 1, Input{Ult: true})
	g.P[0].In = Input{}
	g.cfg.RingInterruptLoss = 0.2
	g.stun(&g.P[0], 0.2)
	mewSteps(g, 1, Input{})
	if g.P[0].UltT != 0 || g.P[0].Charge <= 0 {
		t.Fatalf("a stun in the ring should break it and give charge back: %v %v", g.P[0].UltT, g.P[0].Charge)
	}

	g = psystrikeDuel(t)
	mewSteps(g, 1, Input{Ult: true})
	stepFor(g, g.cfg.Mew.Psystrike.RingDuration+0.1)
	x := g.P[0].X
	mewSteps(g, 1, Input{DX: -1, Skill: true, Photon: true, Headbutt: true})
	if moved := x - g.P[0].X; moved <= 0 || moved > g.cfg.Mew.WalkSpeed/tickRate+1e-6 {
		t.Fatalf("Mew should walk, not teleport, while it channels: moved %v", moved)
	}
	if g.P[0].PhCD != 0 || g.P[0].ZenPhase != 0 {
		t.Fatal("a skill started during the channel")
	}
	if p := g.P[0]; p.ChanT <= 0 || p.ChanD < p.ChanT {
		t.Fatalf("no channel bar: %v of %v", p.ChanT, p.ChanD)
	}
	if g.stun(&g.P[0], 1) || g.P[0].PsStormT <= 0 {
		t.Fatal("the ball is up: no stun")
	}
}
