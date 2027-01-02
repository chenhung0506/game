package main

import (
	"math"
	"math/rand/v2"
)

// The "grass" map (the choice screen's ground, as against the usual one): pools in the shape of a cross cut the court into four
// fields of grass, and there is no lava and no rock. A room sets it on its own copy of the config, as it does NoUltimate.

// sceneGrass is the cross; sceneGrass2 has one river level across the screen (fields above and below it), sceneGrass3 one
// upright (fields left and right of it).
const (
	sceneGrass  = "grass"
	sceneGrass2 = "grass2"
	sceneGrass3 = "grass3"
)

func isGrassScene(s string) bool { return s == sceneGrass || s == sceneGrass2 || s == sceneGrass3 }

// riverBetween is whether the one river runs between the two sides' starting places (across the court's length). A phone
// shows the court turned a quarter, so which river that is depends on the view.
func (g *Game) riverBetween() bool {
	upright := sceneGrass3
	if g.mode != modeWeb {
		upright = sceneGrass2
	}
	return g.cfg.Scene == upright
}

// setScene picks the ground from the next round on: one of the grass maps, or anything else for the usual one.
func (g *Game) setScene(scene string) {
	if !isGrassScene(scene) {
		scene = ""
	}
	g.cfg.Scene = scene
	g.cfg.applyHPPercents() // the grass grounds have their own base HP (`hp_grass`, `hp_grass_no_ultimate`)
}

// bans is whether the ground chosen rules a character out: Ash and Machamp do not play on the grass field.
func (g *Game) bans(kind int) bool {
	return isGrassScene(g.cfg.Scene) && (kind == ash || kind == machamp)
}

// botKind is a random character for a computer on this ground.
func (g *Game) botKind() int {
	for {
		if k := botKinds[rand.IntN(len(botKinds))]; !g.bans(k) {
			return k
		}
	}
}

// layGrassField lays the water (the cross, or one river) and the fields of grass it leaves.
func (g *Game) layGrassField() {
	l, w := g.court.Length, g.court.Width
	half := math.Min(g.cfg.Terrain.CrossWidth, math.Min(l, w)/2) / 2
	x0, x1, y0, y1 := l/2-half, l/2+half, w/2-half, w/2+half
	if g.cfg.Scene != sceneGrass {
		if g.riverBetween() {
			g.Terrain = &Terrain{Box: true, Water: []Rect{{x0, 0, x1 - x0, w}}, Grass: []Rect{{0, 0, x0, w}, {x1, 0, l - x1, w}}}
		} else {
			g.Terrain = &Terrain{Box: true, Water: []Rect{{0, y0, l, y1 - y0}}, Grass: []Rect{{0, 0, l, y0}, {0, y1, l, w - y1}}}
		}
		return
	}
	g.Terrain = &Terrain{
		Box:   true,
		Round: math.Max(0, math.Min(g.cfg.Terrain.CrossRound, math.Min(x0, y0))),
		Water: []Rect{{x0, 0, x1 - x0, w}, {0, y0, l, y1 - y0}},
		Grass: []Rect{{0, 0, x0, y0}, {x1, y1, l - x1, w - y1}, {x1, 0, l - x1, y0}, {0, y1, x0, w - y1}},
	}
}

// covers is whether the point is on one of this round's patches: rectangles on the grass map, ellipses otherwise.
func (t *Terrain) covers(r Rect, x, y float64) bool {
	if t.Box {
		return x >= r.X && x <= r.X+r.L && y >= r.Y && y <= r.Y+r.W && !t.cornered(x, y)
	}
	return r.has(x, y)
}

// cornered is whether the point is in one of the corners rounded off the fields where the arms cross: that is water too.
func (t *Terrain) cornered(x, y float64) bool {
	if !t.Box || t.Round <= 0 || len(t.Water) != 2 {
		return false
	}
	v, h := t.Water[0], t.Water[1] // the upright arm and the level one
	// how far into the field the point is from the water's edge, each way
	dx := math.Max(v.X-x, x-(v.X+v.L))
	dy := math.Max(h.Y-y, y-(h.Y+h.W))
	return dx > 0 && dy > 0 && dx < t.Round && dy < t.Round && math.Hypot(t.Round-dx, t.Round-dy) > t.Round
}

// wet is whether the point is in water.
func (t *Terrain) wet(x, y float64) bool {
	if t.cornered(x, y) {
		return true
	}
	for _, r := range t.Water {
		if t.covers(r, x, y) {
			return true
		}
	}
	return false
}
