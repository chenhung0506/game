package main

import (
	"math"
	"testing"
)

func mewDuel() *Game {
	g := duel(DefaultConfig(), mew, snorlax)
	g.P[1].X = g.P[0].X + 250
	return g
}

func mewSteps(g *Game, n int, in Input) []Event {
	var all []Event
	for range n {
		g.P[0].In = in
		all = append(all, g.Step(1.0/tickRate)...)
	}
	return all
}

func ballsOf(g *Game, k int) []Ball {
	var out []Ball
	for _, b := range g.Balls {
		if b.K == k {
			out = append(out, b)
		}
	}
	return out
}

func hasEvent(ev []Event, t string) bool {
	for _, e := range ev {
		if e.T == t {
			return true
		}
	}
	return false
}

func TestMewTeleportGoesTheWayTheStickIsHeld(t *testing.T) {
	g := mewDuel()
	x, y := g.P[0].X, g.P[0].Y
	mewSteps(g, 1, Input{Skill: true, DY: 1})
	want := y + g.cfg.Mew.Teleport.Distance
	walk := g.cfg.Mew.WalkSpeed / tickRate
	if math.Abs(g.P[0].X-x) > 1e-6 || math.Abs(g.P[0].Y-want) > walk+1e-6 {
		t.Fatalf("at %v,%v, want %v,%v", g.P[0].X, g.P[0].Y, x, want)
	}
	if n := len(ballsOf(g, ballShade)); n != 0 {
		t.Fatalf("%d black balls with nobody marked", n)
	}
	at := g.P[0].Y
	mewSteps(g, 5, Input{Skill: true}) // held: no second hop, and it is cooling down anyway
	if g.P[0].Y != at {
		t.Fatalf("moved again while the button was held")
	}
}

func TestMewPhotonGeyserMarksBurstsAndTeleportFollowsTheMark(t *testing.T) {
	g := mewDuel()
	cfg := g.cfg.Mew
	full := g.P[1].HP
	ev := mewSteps(g, 1, Input{Photon: true})
	ev = append(ev, mewSteps(g, 20, Input{})...)
	if !hasEvent(ev, "mwpop") || g.P[1].PsyT <= 0 || g.P[1].PsyT > cfg.Photon.MarkDuration {
		t.Fatalf("no burst or no mark: PsyT=%v", g.P[1].PsyT)
	}
	if want := full - cfg.Photon.Damage - cfg.Photon.ExplosionDamage; g.P[1].HP != want {
		t.Fatalf("HP %d, want %d", g.P[1].HP, want)
	}
	orbs := ballsOf(g, ballOrb)
	if len(orbs) != cfg.Photon.Orbs {
		t.Fatalf("%d orbs, want %d", len(orbs), cfg.Photon.Orbs)
	}
	for _, o := range orbs {
		if o.Phase != orbLying || o.Z != 0 {
			t.Fatalf("orb not on the ground: %+v", o)
		}
	}
	hp := g.P[1].HP
	g.P[1].X, g.P[1].Y = orbs[0].X, orbs[0].Y // standing on one does nothing
	mewSteps(g, 3, Input{})
	if g.P[1].HP != hp {
		t.Fatalf("a lying orb hurt: %d -> %d", hp, g.P[1].HP)
	}

	g.P[1].X, g.P[1].Y = 900, 100
	mewSteps(g, 1, Input{Skill: true, DY: 1})
	if d := math.Hypot(g.P[0].X-900, g.P[0].Y-100); d > g.radius(0)+g.radius(1)+10 {
		t.Fatalf("did not teleport beside the marked foe: %v away", d)
	}
	if n := len(ballsOf(g, ballShade)); n != cfg.Teleport.Balls {
		t.Fatalf("%d black balls, want %d", n, cfg.Teleport.Balls)
	}
	mewSteps(g, 2*tickRate, Input{})
	if g.P[1].HP >= hp {
		t.Fatalf("the black balls did not hurt: %d", g.P[1].HP)
	}
}

func TestMewMarkRunsOut(t *testing.T) {
	g := mewDuel()
	mewSteps(g, 20, Input{Photon: true})
	mewSteps(g, int(g.cfg.Mew.Photon.MarkDuration*tickRate), Input{})
	if g.P[1].PsyT != 0 {
		t.Fatalf("PsyT=%v", g.P[1].PsyT)
	}
	mewSteps(g, 1, Input{Skill: true, DY: 1})
	if n := len(ballsOf(g, ballShade)); n != 0 {
		t.Fatalf("%d black balls after the mark ran out", n)
	}
}

func TestMewZenHeadbuttThrowsAndRecallsTheOrbs(t *testing.T) {
	g := mewDuel()
	cfg := g.cfg.Mew
	full := g.P[1].HP
	ev := mewSteps(g, 1, Input{Headbutt: true})
	for range 3 * tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		if hasEvent(ev, "mwrecall") {
			break
		}
	}
	if !hasEvent(ev, "surfhit") || !hasEvent(ev, "mwkick") || !hasEvent(ev, "mwrecall") {
		t.Fatalf("caught, thrown, recalled: %v %v %v", hasEvent(ev, "surfhit"), hasEvent(ev, "mwkick"), hasEvent(ev, "mwrecall"))
	}
	orbs := ballsOf(g, ballOrb)
	if len(orbs) == 0 {
		t.Fatal("no orbs left behind")
	}
	for _, o := range orbs {
		if o.Phase != orbRecall || o.Prey != 2 {
			t.Fatalf("orb not recalled: %+v", o)
		}
	}
	thrownHP, x := g.P[1].HP, g.P[1].X
	ev = nil
	for range 3 * tickRate {
		ev = append(ev, mewSteps(g, 1, Input{})...)
		if g.P[1].Z != 0 {
			t.Fatalf("the knocked foe went up into the air: z %v", g.P[1].Z)
		}
	}
	if !hasEvent(ev, "mwhit") || g.P[1].HP >= thrownHP-cfg.Headbutt.LandingDamage || g.P[1].HP >= full {
		t.Fatalf("recalled orbs or landing did not hurt: %d -> %d", thrownHP, g.P[1].HP)
	}
	if g.P[1].X <= x || g.P[1].Held || g.P[1].Z != 0 {
		t.Fatalf("not thrown along the charge and landed: x %v -> %v, held %v, z %v", x, g.P[1].X, g.P[1].Held, g.P[1].Z)
	}
}

func TestMewZenHeadbuttMissRecallsNothing(t *testing.T) {
	g := mewDuel()
	g.P[1].Y = g.court.Width - 1 // well off the lane
	g.P[0].Y = 100
	ev := mewSteps(g, 1, Input{Headbutt: true, DX: 1})
	ev = append(ev, mewSteps(g, 2*tickRate, Input{})...)
	if hasEvent(ev, "mwrecall") || len(ballsOf(g, ballOrb)) == 0 {
		t.Fatalf("a miss must leave the orbs lying")
	}
	for _, o := range ballsOf(g, ballOrb) {
		if o.Phase != orbLying {
			t.Fatalf("orb recalled on a miss: %+v", o)
		}
	}
	mewSteps(g, int(g.cfg.Mew.Orb.Duration*tickRate), Input{})
	if n := len(ballsOf(g, ballOrb)); n != 0 {
		t.Fatalf("%d orbs still there after their time", n)
	}
}

func TestMewZenHeadbuttDropsOrbsLeftAndRightOfItsWay(t *testing.T) {
	g := mewDuel()
	g.P[1].Y = g.court.Width - 1 // well off the lane
	y := g.P[0].Y
	mewSteps(g, 1, Input{Headbutt: true, DX: 1})
	mewSteps(g, 2*tickRate, Input{})
	hb := g.cfg.Mew.Headbutt
	orbs := ballsOf(g, ballOrb)
	if want := hb.Orbs; len(orbs) != want {
		t.Fatalf("%d orbs, want %d", len(orbs), want)
	}
	left := 0
	for _, o := range orbs {
		if math.Abs(math.Abs(o.Y-y)-hb.Width/2) > 1e-6 {
			t.Fatalf("orb not to the side of the lane: %v from it", o.Y-y)
		}
		if o.Y < y {
			left++
		}
	}
	if left != len(orbs)/2 && left != (len(orbs)+1)/2 {
		t.Fatalf("%d of %d orbs on one side", left, len(orbs))
	}
}

func TestMewStunnedMidChargeThrowsNobody(t *testing.T) {
	g := mewDuel()
	mewSteps(g, 1, Input{Headbutt: true})
	for range 2 * tickRate {
		mewSteps(g, 1, Input{})
		if g.P[1].SurfBy != 0 {
			break
		}
	}
	g.stun(&g.P[0], 1)
	ev := mewSteps(g, tickRate, Input{})
	if hasEvent(ev, "mwkick") || hasEvent(ev, "mwrecall") || g.P[0].MwRide || g.P[1].SurfBy != 0 || g.P[1].Held {
		t.Fatalf("the charge did not end cleanly: %+v", g.P[1])
	}
}

func TestMewBotMarksThenTeleportsToTheMark(t *testing.T) {
	g := mewDuel()
	b := newBot(mew, 1)
	photon := false
	for range 2 * tickRate {
		in := b.Decide(g, 0)
		photon = photon || in.Photon
		if in.Skill && g.P[1].PsyT > 0 {
			break
		}
		g.P[0].In = in
		g.Step(1.0 / tickRate)
	}
	if !photon || g.P[1].PsyT <= 0 {
		t.Fatalf("photon %v, mark %v", photon, g.P[1].PsyT)
	}
	g.P[0].In = Input{Skill: true}
	g.Step(1.0 / tickRate)
	if len(ballsOf(g, ballShade)) == 0 {
		t.Fatal("no black balls: it did not teleport to the mark")
	}
}
