package main

import "math"

// Greninja's clones are balls (ballClone) with HP, not players, and so are the pillars, stones and rocks that stand in the court (solid), so a skill that loops
// over the foes with g.hit never touches them. hurtClones is the same test for them: every clone and every solid of owner's foes (a rock of the court is
// everybody's foe) that `touches` says the skill reaches (given its place and body radius) loses `dmg` HP, as long as the skill reaches the ground (they
// stand on it). Call it beside the g.hit of every skill that hurts by area, line or body. hurtSolids is the same for the solids alone.
func (g *Game) hurtClones(owner int, reach Reach, dmg int, touches func(x, y, r float64) bool) (hit bool) {
	return g.hurtBalls(owner, reach, dmg, touches, true)
}

// hurtSolids wears down the pillars, stones and rocks of the foes (and of the court) that the skill touches, and says whether it touched one.
func (g *Game) hurtSolids(owner int, reach Reach, dmg int, touches func(x, y, r float64) bool) (hit bool) {
	return g.hurtBalls(owner, reach, dmg, touches, false)
}

func (g *Game) hurtBalls(owner int, reach Reach, dmg int, touches func(x, y, r float64) bool, clones bool) (hit bool) {
	if dmg <= 0 || reach.MinHeight > 0 || reach.MaxHeight < 0 {
		return false
	}
	for k := range g.Balls {
		b := &g.Balls[k]
		if b.HP <= 0 || !(solid(b.K) || (clones && b.K == ballClone)) || g.side(b.Owner) == g.side(owner) {
			continue
		}
		if touches(b.X, b.Y, g.ballRadius(b)) {
			b.HP -= dmg
			hit = true
		}
	}
	if clones && !g.inShards { // the shards of the foes' Golem are shot down by what reaches the ground
		for k := range g.Shards {
			if f := &g.Shards[k]; f.HP > 0 && g.side(f.Owner) != g.side(owner) && touches(f.X, f.Y, f.R) {
				f.HP -= dmg
				hit = true
			}
		}
	}
	return hit
}

// hurtSolidsOnce is hurtSolids for a skill that goes on touching what it touched (a body dashing, a tongue reaching out): each solid loses `dmg` once per
// attack, `id` being the attack's number from g.newAttack().
func (g *Game) hurtSolidsOnce(owner, id int, reach Reach, dmg int, touches func(x, y, r float64) bool) {
	if dmg <= 0 || reach.MinHeight > 0 || reach.MaxHeight < 0 {
		return
	}
	for k := range g.Balls {
		b := &g.Balls[k]
		if b.HP <= 0 || !solid(b.K) || b.LastAtk == id || g.side(b.Owner) == g.side(owner) {
			continue
		}
		if touches(b.X, b.Y, g.ballRadius(b)) {
			b.HP -= dmg
			b.LastAtk = id
		}
	}
}

// newAttack numbers an attack that hurts solids once (hurtSolidsOnce); the numbers are the game's, so two players' attacks never share one.
func (g *Game) newAttack() int {
	g.atkSeq++
	return g.atkSeq
}

// hurtSolidsEvery is hurtSolids for a skill that goes on hurting while it stays on them (a beam): a solid is hurt again only `every` seconds after it was (SolidCD).
func (g *Game) hurtSolidsEvery(owner int, reach Reach, dmg int, every float64, touches func(x, y, r float64) bool) {
	if dmg <= 0 || reach.MinHeight > 0 || reach.MaxHeight < 0 {
		return
	}
	for k := range g.Balls {
		b := &g.Balls[k]
		if b.HP <= 0 || !solid(b.K) || b.SolidCD > 1e-9 || g.side(b.Owner) == g.side(owner) {
			continue
		}
		if touches(b.X, b.Y, g.ballRadius(b)) {
			b.HP -= dmg
			b.SolidCD = every
		}
	}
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
