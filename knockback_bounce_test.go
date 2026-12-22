package main

import (
	"math"
	"testing"
)

func TestKnockbackBouncesOffWall(t *testing.T) {
	g := NewGame(DefaultConfig())
	foe := &g.P[1]
	foe.X, foe.Y = g.court.Length-70, g.court.Width/2
	g.knockBack(foe.X-10, foe.Y, foe, 100, 1, 0)
	want := g.court.Length - 30
	if math.Abs(foe.X-want) > 1e-6 || math.Abs(foe.Y-g.court.Width/2) > 1e-6 {
		t.Fatalf("got (%v,%v), want x=%v", foe.X, foe.Y, want)
	}
}
