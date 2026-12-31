package main

import "math"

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

// hovering is Mew or Rowlet at the height they always float at (or below): grass hides them like someone on the ground.
func (g *Game) hovering(p *Player) bool {
	var high float64
	switch p.Kind {
	case mew:
		high = g.cfg.Mew.FlyHigh
	case rowlet:
		high = g.cfg.Rowlet.FlyHigh
	default:
		return false
	}
	return p.Z >= 0 && p.Z <= high+1e-6
}

// showTheHit shows whoever lost HP to an attack this tick (hp0: everyone's HP as it began) for hit_reveal_duration. hpAdj
// takes out what no foe did: a change of form, the ground.
func (g *Game) showTheHit(hp0 [maxSlots]int) {
	for i := range g.P {
		if p := &g.P[i]; hp0[i]+g.hpAdj[i] > p.HP {
			p.RevealT = math.Max(p.RevealT, g.cfg.Terrain.Grass.HitRevealDuration)
		}
	}
}

// hideInGrass marks who stands in grass (at ground level) and who of them no foe can see, and remembers where each
// character was last seen.
func (g *Game) hideInGrass() {
	for i := range g.P {
		p := &g.P[i]
		k := -1
		if p.HP > 0 && !p.Held && (groundReach.hits(p) || g.hovering(p)) {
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

// nearestSeenFoe is the closest standing foe of slot i that is not hidden in grass, or nil.
func (g *Game) nearestSeenFoe(i int) *Player {
	var best *Player
	for _, j := range g.foes(i) {
		if f := &g.P[j]; f.HP > 0 && !f.Unseen && (best == nil || dist(&g.P[i], f) < dist(&g.P[i], best)) {
			best = f
		}
	}
	return best
}

// manualAim is whether slot i plays under the room's 禁用自動攻擊 box: a person (never the computer), and never
// Ash or Machamp, who are not part of the option. While it is on, an aimed skill has to be dragged out by hand
// (handAim, spotCast, thunderAim: a tap casts nothing, and the page says 『請指定攻擊位置』 instead), a skill that
// then hunts keeps hunting from where the drag put it, and a plain-press blow goes along the walking stick's last
// direction (seenOrStick, eeveeAim) instead of at the foe. Skills the option does not name keep aiming themselves.
func (g *Game) manualAim(i int) bool {
	return g.cfg.ManualAim && !g.bot[i] && g.P[i].Kind != ash && g.P[i].Kind != machamp
}

// handAim is seenAim for a skill 禁用自動攻擊 covers: with the box on, only a direction dragged out by hand counts,
// so a tap casts nothing. With the box off it is seenAim exactly.
func (g *Game) handAim(i int, in Input) (dx, dy float64, ok bool) {
	if g.manualAim(i) && !dragged(in) {
		return 0, 0, false
	}
	return g.seenAim(i, in)
}

// thunderAim is where slot i's Thunder would land. With a spot dragged out (CastX, CastY: the direction, its length 0..1 the
// share of `aim_range`) it stays there; without one it is on the nearest foe in sight, which it then follows. ok is false with
// neither: a foe hidden in grass has to be aimed at by hand. Under 禁用自動攻擊 a tap casts nothing, and a spot dragged
// out is only where the shadow starts: from there it follows the foe as a tap cast would.
func (g *Game) thunderAim(i int, in Input) (x, y float64, fixed, ok bool) {
	p := &g.P[i]
	if n := math.Hypot(in.CastX, in.CastY); n > 1e-9 {
		k := g.cfg.Pichu.Thunder.AimRange / math.Max(n, 1)
		return math.Max(0, math.Min(g.court.Length, p.X+in.CastX*k)), math.Max(0, math.Min(g.court.Width, p.Y+in.CastY*k)), !g.manualAim(i), true
	}
	if g.manualAim(i) {
		return 0, 0, false, false
	}
	if f := g.nearestSeenFoe(i); f != nil {
		return f.X, f.Y, false, true
	}
	return 0, 0, false, false
}

// seenAim is the way a skill aimed by hand goes: the way dragged out (CastX, CastY), else at the nearest foe in sight. ok is
// false with neither: a foe hidden in grass has to be aimed at by hand. The stick is ignored.
func (g *Game) seenAim(i int, in Input) (dx, dy float64, ok bool) {
	if n := math.Hypot(in.CastX, in.CastY); n > 1e-9 && !math.IsInf(n, 0) {
		return in.CastX / n, in.CastY / n, true
	}
	p, o := &g.P[i], g.nearestSeenFoe(i)
	if o == nil {
		return 0, 0, false
	}
	if dx, dy = unit(o.X-p.X, o.Y-p.Y); dx == 0 && dy == 0 {
		dx, dy = unit(float64(p.FX), float64(p.FY))
	}
	return dx, dy, true
}

// seenOrStick is the way a blow that needs no aiming goes: the way dragged out (a computer's), else at the nearest foe in sight,
// else (the foe hidden in grass) the way the walking stick points or last pointed. Under 禁用自動攻擊 it is always that
// last one: the walking stick's last direction, never at the foe and never the way a button was dragged.
func (g *Game) seenOrStick(i int, in Input) (float64, float64) {
	if !g.manualAim(i) {
		if dx, dy, ok := g.seenAim(i, in); ok {
			return dx, dy
		}
	}
	p := &g.P[i]
	if dx, dy := unit(p.AimX, p.AimY); dx != 0 || dy != 0 {
		return dx, dy
	}
	return unit(float64(p.FX), float64(p.FY))
}

// spotCast reads how a skill placed like Thunder was cast: a circle dragged out puts it there (Player.UltSpot); a tap
// needs a foe in sight, and hunts it. It says whether the cast goes ahead. Under 禁用自動攻擊 a tap casts nothing, and
// a spot dragged out is only where it starts (Player.UltChase): from there it hunts the foe as a tap cast would.
func (g *Game) spotCast(i int, in Input, reach float64) bool {
	p := &g.P[i]
	p.UltChase = false
	if p.UltSpotted = dragged(in); p.UltSpotted {
		p.UltSpotX, p.UltSpotY = g.draggedSpot(i, in, reach)
		p.UltChase = g.manualAim(i)
		return true
	}
	return !g.manualAim(i) && g.nearestSeenFoe(i) != nil
}

// homeOn is what something of owner's at (x, y) heads for when it hunts: the nearest foe in sight, else where the nearest
// was last seen.
func (g *Game) homeOn(owner int, x, y float64) (float64, float64, *Player) {
	f := g.seenFoeNearTo(owner, x, y)
	if f == nil {
		f = g.foeNearTo(owner, x, y)
	}
	fx, fy := seenSpot(f)
	return fx, fy, f
}

// dragged is whether a direction was aimed by hand.
func dragged(in Input) bool { return in.CastX != 0 || in.CastY != 0 }

// seenSpot is where f is as its foes know it: where it stands, or where it was last seen while the grass hides it.
func seenSpot(f *Player) (float64, float64) {
	if f.Unseen {
		return f.SeenX, f.SeenY
	}
	return f.X, f.Y
}

// seenFoeNearTo is the closest standing foe of `owner` to (x, y) that is not hidden in grass, or nil.
func (g *Game) seenFoeNearTo(owner int, x, y float64) *Player {
	var best *Player
	for _, j := range g.foes(owner) {
		if f := &g.P[j]; f.HP > 0 && !f.Unseen && (best == nil || math.Hypot(f.X-x, f.Y-y) < math.Hypot(best.X-x, best.Y-y)) {
			best = f
		}
	}
	return best
}

// sprayDir is the way one shot of a spray (Fire Breath, Bubble Beam) goes: the way aimed by hand, else at the nearest foe in
// sight; with that foe hidden meanwhile, the way of the shot before. (dx, dy) holds that way between shots.
func (g *Game) sprayDir(i int, dx, dy *float64, fixed bool) (float64, float64) {
	if !fixed {
		if x, y, ok := g.seenAim(i, Input{}); ok {
			*dx, *dy = x, y
		}
	}
	return *dx, *dy
}

// draggedSpot is the spot dragged out from slot i (CastX, CastY: the direction, its length 0..1 the share of `reach`).
func (g *Game) draggedSpot(i int, in Input, reach float64) (float64, float64) {
	p := &g.P[i]
	k := reach / math.Max(math.Hypot(in.CastX, in.CastY), 1)
	return g.clampX(p.X + in.CastX*k), g.clampY(p.Y + in.CastY*k)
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
