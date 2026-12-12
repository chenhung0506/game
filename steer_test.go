package main

import (
	"math"
	"testing"
)

// On a phone the Freeze Beam's end and the Rock Tomb's ring are steered by dragging the skill's own button (Input.SteerX/SteerY), not the left stick.
func TestFreezeBeamEndFollowsTheSteerDirection(t *testing.T) {
	cfg := vulpixConfig()
	g := vg(cfg)
	g.P[0].In = Input{Freeze: true}
	g.Step(dt)
	x0, y0 := g.P[0].FBeamX, g.P[0].FBeamY
	g.P[0].In = Input{Freeze: true, SteerX: 0, SteerY: 1}
	steps(g, 5)
	if g.P[0].FBeamY <= y0 || math.Abs(g.P[0].FBeamX-x0) > 1e-6 {
		t.Fatalf("beam end moved %v,%v -> %v,%v, want straight along +y", x0, y0, g.P[0].FBeamX, g.P[0].FBeamY)
	}
}

func TestRockTombRingFollowsTheSteerDirectionAndLetGoJumps(t *testing.T) {
	cfg := DefaultConfig()
	rt := cfg.Golem.RockTomb
	g := gol(cfg, snorlax)
	g.P[0].X, g.P[0].Y = 1000, 500
	g.P[0].In = Input{Rock: true, SteerX: 1}
	steps(g, 10)
	p := g.P[0]
	if want := 1000 + 10*rt.AimSpeed*dt; p.RockPh != 1 || math.Abs(p.RockZX-want) > 1e-6 {
		t.Fatalf("phase %d ring x %v, want %v", p.RockPh, p.RockZX, want)
	}
	g.P[0].In = Input{}
	g.Step(dt)
	if g.P[0].RockPh == 1 {
		t.Fatal("letting the button go did not send the Golem to the ring")
	}
}

// On a phone (Input.Pad) the left stick has no say over the ring, and letting the button go casts even if it was never dragged.
func TestRockTombOnAPhoneIgnoresTheLeftStickAndReleaseCasts(t *testing.T) {
	g := gol(DefaultConfig(), snorlax)
	g.P[0].X, g.P[0].Y = 1000, 500
	g.P[0].In = Input{Rock: true, Pad: true, DX: 1, AimX: 1}
	steps(g, 10)
	p := g.P[0]
	if p.RockPh != 1 || p.RockZX != 1000 {
		t.Fatalf("phase %d ring x %v: the left stick must not move the ring or end the aiming", p.RockPh, p.RockZX)
	}
	g.P[0].In = Input{DX: 1, AimX: 1} // the button is let go while the left stick is still pushed
	g.Step(dt)
	if g.P[0].RockPh == 1 {
		t.Fatal("letting the button go did not cast while the left stick was pushed")
	}
}
