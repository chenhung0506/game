package main

import (
	"math"
	"math/rand/v2"
)

// The "grass" map (the choice screen's ground, as against the usual one): pools in the shape of a cross cut the court into four
// fields of grass, and there is no lava and no rock. A room sets it on its own copy of the config, as it does NoUltimate.

const sceneGrass = "grass"

// setScene picks the ground from the next round on: sceneGrass, or anything else for the usual one.
func (g *Game) setScene(scene string) {
	if scene != sceneGrass {
		scene = ""
	}
	g.cfg.Scene = scene
}

// bans is whether the ground chosen rules a character out: Ash and Machamp do not play on the grass field.
func (g *Game) bans(kind int) bool {
	return g.cfg.Scene == sceneGrass && (kind == ash || kind == machamp)
}

// botKind is a random character for a computer on this ground.
func (g *Game) botKind() int {
	for {
		if k := botKinds[rand.IntN(len(botKinds))]; !g.bans(k) {
			return k
		}
	}
}

// layGrassField lays the cross of water and the four fields of grass between its arms.
func (g *Game) layGrassField() {
	l, w := g.court.Length, g.court.Width
	half := math.Min(g.cfg.Terrain.CrossWidth, math.Min(l, w)/2) / 2
	x0, x1, y0, y1 := l/2-half, l/2+half, w/2-half, w/2+half
	g.Terrain = &Terrain{
		Box:   true,
		Water: []Rect{{x0, 0, x1 - x0, w}, {0, y0, l, y1 - y0}},
		Grass: []Rect{{0, 0, x0, y0}, {x1, y1, l - x1, w - y1}, {x1, 0, l - x1, y0}, {0, y1, x0, w - y1}},
	}
}

// covers is whether the point is on one of this round's patches: rectangles on the grass map, ellipses otherwise.
func (t *Terrain) covers(r Rect, x, y float64) bool {
	if t.Box {
		return x >= r.X && x <= r.X+r.L && y >= r.Y && y <= r.Y+r.W
	}
	return r.has(x, y)
}

// wet is whether the point is in water.
func (t *Terrain) wet(x, y float64) bool {
	for _, r := range t.Water {
		if t.covers(r, x, y) {
			return true
		}
	}
	return false
}
