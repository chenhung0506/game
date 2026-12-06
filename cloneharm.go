package main

import "math"

// Greninja's clones are balls (ballClone) with HP, not players, so a skill that loops over the foes with g.hit never touches them. hurtClones is the same
// test for them: every clone of owner's foes that `touches` says the skill reaches (given the clone's place and body radius) loses `dmg` HP, as long as
// the skill reaches the ground (a clone stands on it). Call it beside the g.hit of every skill that hurts by area, line or body.
func (g *Game) hurtClones(owner int, reach Reach, dmg int, touches func(x, y, r float64) bool) (hit bool) {
	if dmg <= 0 || reach.MinHeight > 0 || reach.MaxHeight < 0 {
		return false
	}
	for k := range g.Balls {
		b := &g.Balls[k]
		if b.K != ballClone || b.HP <= 0 || g.side(b.Owner) == g.side(owner) {
			continue
		}
		if touches(b.X, b.Y, g.ballRadius(b)) {
			b.HP -= dmg
			hit = true
		}
	}
	return hit
}

// anyReach is a skill that reaches every height (the ones that have no Reach of their own).
var anyReach = Reach{MinHeight: 0, MaxHeight: 1e9}

// circle is the test of a round blast of radius R at (cx, cy).
func circle(cx, cy, R float64) func(x, y, r float64) bool {
	return func(x, y, r float64) bool { return math.Hypot(x-cx, y-cy) <= R+r }
}

// fan is the test of a fan of `length` and `angle` degrees from (cx, cy) along the unit vector (ux, uy).
func fan(cx, cy, ux, uy, length, angle float64) func(x, y, r float64) bool {
	return func(x, y, r float64) bool {
		dx, dy := x-cx, y-cy
		d := math.Hypot(dx, dy)
		return d <= length+r && (d < 1e-9 || (dx*ux+dy*uy)/d >= math.Cos(angle/2*math.Pi/180))
	}
}
