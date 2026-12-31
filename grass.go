package main

// Grass (terrain.grass) hides whoever stands in it: a foe's page is not told where that character is at all, so nothing on
// the page or in its messages can show it. A foe in the same patch sees it only within `sight_distance`, and so does the owner's own side, and a
// skill used from the grass shows its user to everyone for `reveal_duration` seconds.

// grassAt is the patch of grass the point is in, or -1.
func (g *Game) grassAt(x, y float64) int {
	if g.Terrain != nil {
		for k, r := range g.Terrain.Grass {
			if g.Terrain.covers(r, x, y) {
				return k
			}
		}
	}
	return -1
}

// usesSkill is whether any skill key is down: every key of Input that is not a direction.
func usesSkill(in Input) bool {
	in.DX, in.DY, in.AimX, in.AimY, in.CastX, in.CastY, in.SteerX, in.SteerY, in.Pad = 0, 0, 0, 0, 0, 0, 0, 0, Input{}.Pad
	return in != Input{}
}

// hideInGrass marks who stands in grass (at ground level) and who of them no foe can see, and remembers where each
// character was last seen.
func (g *Game) hideInGrass() {
	for i := range g.P {
		p := &g.P[i]
		k := -1
		if p.HP > 0 && p.Kind != dummy && !p.Held && groundReach.hits(p) {
			k = g.grassAt(p.X, p.Y)
		}
		p.Grass, p.Unseen = k >= 0, k >= 0
		for _, j := range g.foes(i) {
			if f := &g.P[j]; p.Unseen && f.HP > 0 && g.grassAt(f.X, f.Y) == k && dist(p, f) <= g.cfg.Terrain.Grass.SightDistance {
				p.Unseen = false
			}
		}
		if p.RevealT > 1e-9 {
			p.RevealT -= 1.0 / tickRate
			p.Unseen = false
		}
		if !p.Unseen {
			p.SeenX, p.SeenY = p.X, p.Y
		}
	}
}

// viewFor is the characters as `side` (0 or 1) knows them, and whether that differs from the truth: a foe hidden in grass
// is only its kind, its HP and the place it was last seen.
func (g *Game) viewFor(side int) ([]Player, bool) {
	var out []Player
	for i := range g.P {
		p := &g.P[i]
		if !p.Unseen || g.side(i) == side {
			continue
		}
		if out == nil {
			out = append(out, g.P...)
		}
		out[i] = Player{Kind: p.Kind, HP: p.HP, GmaxT: p.GmaxT, X: p.SeenX, Y: p.SeenY, SeenX: p.SeenX, SeenY: p.SeenY, Gone: true}
	}
	if out == nil {
		return g.P, false
	}
	return out, true
}
