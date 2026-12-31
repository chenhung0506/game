package main

import (
	"fmt"
	"math"
)

// The court's terrain: every round (Reset) lays lava, pools, grass and rocks at random, each placed together with its mirror
// image through the middle of the court (a point reflection, so what is top-left also appears bottom-right) and so the
// two sides get the same ground. Spawn points are kept clear, and lava, pools and rocks each keep clear of their own kind. A pool may run into its own mirror image (the two are then one pool across the middle).
//
// Grass hides a character from its foes (grass.go). Lava and pools are flat ellipses (Terrain, sent with every snapshot): a character standing on them at ground level
// burns, or is slowed. Skills fly over them untouched. A rock is a ball (ballRock, in Game.Balls) with no owner, which
// is why it works like Machamp's stones for everybody and everything: a solid disc, worn down by every skill that wears
// down projectiles, and gone when its HP is. A rock may stand on lava or in a pool (lava burns bodies, never rocks).

// TerrainZoneCfg is how often and how big a rectangular patch (lava or a pool) is laid. `count` patches are laid at
// random places and each is mirrored, so 2 x count are on the court. Each is an ellipse (a circle when the two are alike) with a random length (along the line
// between the players) and width, which are its two diameters, in the given ranges.
type TerrainZoneCfg struct {
	Count     int     `json:"count"`
	MinLength float64 `json:"min_length"`
	MaxLength float64 `json:"max_length"`
	MinWidth  float64 `json:"min_width"`
	MaxWidth  float64 `json:"max_width"`
}

func (z TerrainZoneCfg) validate(name string) error {
	if z.Count < 0 || z.Count > maxTerrainCount {
		return fmt.Errorf("terrain.%s.count must be between 0 and %d, got %d", name, maxTerrainCount, z.Count)
	}
	if !(z.MinLength > 0 && z.MinLength <= z.MaxLength && z.MinWidth > 0 && z.MinWidth <= z.MaxWidth) {
		return fmt.Errorf("terrain.%s: min_length/min_width must be above 0 and not above max_length/max_width, got length %v..%v width %v..%v", name, z.MinLength, z.MaxLength, z.MinWidth, z.MaxWidth)
	}
	return nil
}

// TerrainMix is one kind of round: with or without pools, with or without lava.
type TerrainMix struct {
	Water  bool    `json:"water"`
	Lava   bool    `json:"lava"`
	Grass  bool    `json:"grass,omitempty"`
	Weight float64 `json:"weight"`
	// LavaCfg, WaterCfg and RockCfg (all optional) set this kind of round's own count, sizes and so on for that ground; a field left out keeps the
	// value of the top-level lava / water / rock block. Whether lava or water is laid at all is still the two booleans above.
	LavaCfg  *LavaOverride  `json:"lava_cfg,omitempty"`
	WaterCfg *WaterOverride `json:"water_cfg,omitempty"`
	RockCfg  *RockOverride  `json:"rock_cfg,omitempty"`
	GrassCfg *ZoneOverride  `json:"grass_cfg,omitempty"`
}

// ZoneOverride is the fields of TerrainZoneCfg a scenario may replace.
type ZoneOverride struct {
	Count     *int     `json:"count,omitempty"`
	MinLength *float64 `json:"min_length,omitempty"`
	MaxLength *float64 `json:"max_length,omitempty"`
	MinWidth  *float64 `json:"min_width,omitempty"`
	MaxWidth  *float64 `json:"max_width,omitempty"`
}

type LavaOverride struct {
	ZoneOverride
	DamagePerSecond *float64 `json:"damage_per_second,omitempty"`
}

type WaterOverride struct {
	ZoneOverride
	Slow       *float64 `json:"slow,omitempty"`
	SpawnClear *float64 `json:"spawn_clear,omitempty"`
	EdgeSnap   *float64 `json:"edge_snap,omitempty"`
}

type RockOverride struct {
	Count  *int     `json:"count,omitempty"`
	Radius *float64 `json:"radius,omitempty"`
	HP     *int     `json:"hp,omitempty"`
}

func set[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (o ZoneOverride) apply(z *TerrainZoneCfg) {
	set(&z.Count, o.Count)
	set(&z.MinLength, o.MinLength)
	set(&z.MaxLength, o.MaxLength)
	set(&z.MinWidth, o.MinWidth)
	set(&z.MaxWidth, o.MaxWidth)
}

// resolve is the terrain config as this kind of round has it: the top-level blocks with the scenario's overrides on top.
func (t TerrainCfg) resolve(m TerrainMix) TerrainCfg {
	if m.LavaCfg != nil {
		m.LavaCfg.apply(&t.Lava.TerrainZoneCfg)
		set(&t.Lava.DamagePerSecond, m.LavaCfg.DamagePerSecond)
	}
	if m.WaterCfg != nil {
		m.WaterCfg.apply(&t.Water.TerrainZoneCfg)
		set(&t.Water.Slow, m.WaterCfg.Slow)
		set(&t.Water.SpawnClear, m.WaterCfg.SpawnClear)
		set(&t.Water.EdgeSnap, m.WaterCfg.EdgeSnap)
	}
	if m.GrassCfg != nil {
		m.GrassCfg.apply(&t.Grass.TerrainZoneCfg)
	}
	if m.RockCfg != nil {
		set(&t.Rock.Count, m.RockCfg.Count)
		set(&t.Rock.Radius, m.RockCfg.Radius)
		set(&t.Rock.HP, m.RockCfg.HP)
	}
	return t
}

// TerrainCfg is the four kinds of ground (config key `terrain`).
type TerrainCfg struct {
	// Mix is which kinds of ground a round has besides the rocks (which are always laid): each round picks one entry, with chance weight / the sum of the weights, and lays
	// the water, the lava and the grass it says (each as often as its own `count`). Empty = every round lays all of them.
	Mix []TerrainMix `json:"mix"`
	// CenterClear keeps the very middle of the court bare: no lava, pool or rock comes within this distance of the middle point (0 = no such zone).
	CenterClear float64 `json:"center_clear"`
	// Lava burns a character standing on it at ground level `damage_per_second` HP a second. Not an attack: it gives nobody ultimate charge.
	Lava struct {
		TerrainZoneCfg
		DamagePerSecond float64 `json:"damage_per_second"`
	} `json:"lava"`
	// Water slows a character walking in it: its walking speed is cut by `slow` (0 to below 1). A pool that comes within a short way of
	// the court's edge is moved onto the edge, half in the court and half in the sea, and the page cuts a bay through the beach to it.
	Water struct {
		TerrainZoneCfg
		Slow float64 `json:"slow"`
		// SpawnClear is how far from a spawn point (the box's edge to the point) a pool stays: the other ground keeps 150 clear, but a pool that may lie
		// across the middle needs less than that between the two spawn points (they are 400 apart). 0 lets a pool lie right up to one.
		SpawnClear float64 `json:"spawn_clear"`
		// EdgeSnap is how near an edge of the court a pool's box has to come to be moved onto that edge (see above); 0 never moves one.
		EdgeSnap float64 `json:"edge_snap"`
	} `json:"water"`
	// Grass hides whoever stands in it at ground level from its foes. A skill used from it shows the user for `reveal_duration` seconds (0 = never).
	Grass struct {
		TerrainZoneCfg
		RevealDuration    float64 `json:"reveal_duration"`
		HitRevealDuration float64 `json:"hit_reveal_duration"` // seconds being hit shows the one hit; 0: it stays hidden
		// SightDistance is how near (centre to centre) a foe in the same patch has to be to see who stands in it (0 = never).
		SightDistance float64 `json:"sight_distance"`
	} `json:"grass"`
	// CrossWidth is how wide the two arms of water are on the grass map (grassfield.go).
	CrossWidth float64 `json:"cross_width"`
	// CrossRound is the radius the four fields are rounded off with where the arms cross (0 = sharp corners).
	CrossRound float64 `json:"cross_round"`
	// Rock is a solid disc of `radius` and `hp` that nothing passes: not characters, not skills. Whatever wears projectiles down wears it down, and
	// once its HP is gone it breaks and the way is open. `count` rocks are laid, each mirrored.
	Rock struct {
		Count  int     `json:"count"`
		Radius float64 `json:"radius"`
		HP     int     `json:"hp"`
	} `json:"rock"`
}

func (t TerrainCfg) validate() error {
	if len(t.Mix) > 8 {
		return fmt.Errorf("terrain.mix has at most 8 entries, got %d", len(t.Mix))
	}
	sum := 0.0
	for _, m := range t.Mix {
		if !(m.Weight >= 0 && m.Weight <= 1e6) {
			return fmt.Errorf("terrain.mix weight must be between 0 and 1000000, got %v", m.Weight)
		}
		sum += m.Weight
	}
	if len(t.Mix) > 0 && !(sum > 0) {
		return fmt.Errorf("terrain.mix weights add up to 0")
	}
	if !(t.CenterClear >= 0 && t.CenterClear <= 1000) {
		return fmt.Errorf("terrain.center_clear must be between 0 and 1000, got %v", t.CenterClear)
	}
	if err := t.validateBlocks(); err != nil {
		return err
	}
	for i, m := range t.Mix { // every scenario's own numbers have to be as sound as the top-level ones
		if err := t.resolve(m).validateBlocks(); err != nil {
			return fmt.Errorf("terrain.mix[%d]: %w", i, err)
		}
	}
	return nil
}

func (t TerrainCfg) validateBlocks() error {
	if err := t.Lava.validate("lava"); err != nil {
		return err
	}
	if err := t.Water.validate("water"); err != nil {
		return err
	}
	if err := t.Grass.validate("grass"); err != nil {
		return err
	}
	if !(t.Grass.HitRevealDuration >= 0 && t.Grass.HitRevealDuration <= 60) {
		return fmt.Errorf("terrain.grass.hit_reveal_duration must be between 0 and 60, got %v", t.Grass.HitRevealDuration)
	}
	if !(t.Grass.RevealDuration >= 0 && t.Grass.RevealDuration <= 60) {
		return fmt.Errorf("terrain.grass.reveal_duration must be between 0 and 60, got %v", t.Grass.RevealDuration)
	}
	if !(t.Grass.SightDistance >= 0 && t.Grass.SightDistance <= 5000) {
		return fmt.Errorf("terrain.grass.sight_distance must be between 0 and 5000, got %v", t.Grass.SightDistance)
	}
	if !(t.CrossRound >= 0 && t.CrossRound <= 300) {
		return fmt.Errorf("terrain.cross_round must be from 0 to 300, got %v", t.CrossRound)
	}
	if !(t.CrossWidth > 0 && t.CrossWidth <= 600) {
		return fmt.Errorf("terrain.cross_width must be above 0 and at most 600, got %v", t.CrossWidth)
	}
	if !(t.Water.EdgeSnap >= 0 && t.Water.EdgeSnap <= 1000) {
		return fmt.Errorf("terrain.water.edge_snap must be between 0 and 1000, got %v", t.Water.EdgeSnap)
	}
	if !(t.Water.SpawnClear >= 0 && t.Water.SpawnClear <= 1000) {
		return fmt.Errorf("terrain.water.spawn_clear must be between 0 and 1000, got %v", t.Water.SpawnClear)
	}
	if !(t.Lava.DamagePerSecond >= 0 && t.Lava.DamagePerSecond <= 1000) {
		return fmt.Errorf("terrain.lava.damage_per_second must be between 0 and 1000, got %v", t.Lava.DamagePerSecond)
	}
	if !(t.Water.Slow >= 0 && t.Water.Slow < 1) {
		return fmt.Errorf("terrain.water.slow must be at least 0 and below 1, got %v", t.Water.Slow)
	}
	if r := t.Rock; r.Count < 0 || r.Count > maxTerrainCount || !(r.Radius > 0) || r.HP <= 0 {
		return fmt.Errorf("terrain.rock: count must be between 0 and %d, radius and hp above 0, got count %d radius %v hp %d", maxTerrainCount, r.Count, r.Radius, r.HP)
	}
	return nil
}

func defaultTerrain() (t TerrainCfg) {
	t.Lava.TerrainZoneCfg = TerrainZoneCfg{MinLength: 200, MaxLength: 300, MinWidth: 150, MaxWidth: 250}
	t.Lava.DamagePerSecond = 10
	t.Water.TerrainZoneCfg = TerrainZoneCfg{MinLength: 250, MaxLength: 400, MinWidth: 200, MaxWidth: 300}
	t.Water.Slow = 0.4
	t.CrossWidth = 160
	t.CrossRound = 80
	t.Grass.TerrainZoneCfg = TerrainZoneCfg{MinLength: 200, MaxLength: 300, MinWidth: 200, MaxWidth: 300}
	t.Grass.RevealDuration = 1
	t.Grass.HitRevealDuration = 1
	t.Grass.SightDistance = 150
	t.Water.SpawnClear, t.Water.EdgeSnap = terrainClear, waterEdgeSnap
	t.Rock.Radius, t.Rock.HP = 40, 30
	return t // no count: a config that says nothing has a bare court
}

const (
	maxTerrainCount = 20    // patches (pairs) of each kind at most
	terrainTries    = 300   // places tried for each before it is left out
	terrainClear    = 150.0 // how far from a spawn point nothing is laid
	waterEdgeSnap   = 100.0 // a pool whose box comes this near an edge of the court has its middle put on the wall
	rockLife        = 1e9   // a field rock does not crumble with time
)

// rockReach is the heights a field rock blocks at.
var rockReach = Reach{MinHeight: 0, MaxHeight: 120}

// Rect is the box a patch of lava or a pool fits in: X, Y its corner, L along the court's length and W across. The patch is the ellipse that fits it (a circle when L = W).
// A pool at an edge of the court has its middle on the wall, so its box reaches out of the court.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	L float64 `json:"l"`
	W float64 `json:"w"`
}

// Terrain is the ground laid this round. RockHP is the full HP of a field rock, for the page's cracks.
type Terrain struct {
	Lava   []Rect      `json:"lava,omitempty"`
	Water  []Rect      `json:"water,omitempty"`
	Grass  []Rect      `json:"grass,omitempty"`
	Box    bool        `json:"box,omitempty"`   // water and grass are rectangles (the grass map, grassfield.go)
	Round  float64     `json:"round,omitempty"` // how far the fields' corners at the crossing are rounded off
	RockHP int         `json:"rhp,omitempty"`
	cfg    *TerrainCfg // this round's lava damage and pool slow (the scenario's own, if it has them); nil = the config's
}

// terrainCfg is the terrain numbers in force this round.
func (g *Game) terrainCfg() TerrainCfg {
	if g.Terrain != nil && g.Terrain.cfg != nil {
		return *g.Terrain.cfg
	}
	return g.cfg.Terrain
}

// has is whether the point is inside the ellipse that fits the rectangle (a circle when it is square).
func (r Rect) has(x, y float64) bool {
	dx, dy := (x-r.X-r.L/2)/(r.L/2), (y-r.Y-r.W/2)/(r.W/2)
	return dx*dx+dy*dy <= 1
}

func (r Rect) overlaps(o Rect) bool {
	return r.X < o.X+o.L && o.X < r.X+r.L && r.Y < o.Y+o.W && o.Y < r.Y+r.W
}

// nearEllipse is whether the point is within about d of the ellipse that fits the rectangle (the ellipse grown by d all round).
func (r Rect) nearEllipse(x, y, d float64) bool {
	dx, dy := (x-r.X-r.L/2)/(r.L/2+d), (y-r.Y-r.W/2)/(r.W/2+d)
	return dx*dx+dy*dy <= 1
}

// near is whether the point is within d of the rectangle.
func (r Rect) near(x, y, d float64) bool {
	dx := math.Max(0, math.Max(r.X-x, x-(r.X+r.L)))
	dy := math.Max(0, math.Max(r.Y-y, y-(r.Y+r.W)))
	return math.Hypot(dx, dy) <= d
}

func anyHas(rs []Rect, x, y float64) bool {
	for _, r := range rs {
		if r.has(x, y) {
			return true
		}
	}
	return false
}

// mirror is the rectangle's image through the middle of the court.
func (g *Game) mirror(r Rect) Rect {
	return Rect{g.court.Length - r.X - r.L, g.court.Width - r.Y - r.W, r.L, r.W}
}

// spawnAt is where slot i starts a round, and which way it faces: the sides face each other across the middle, and in a 2v2 each
// side's pair stands apart along its line.
func (g *Game) spawnAt(i int) (x, y float64, fx int) {
	c := g.court
	x, fx, y = c.Length/2-spawnHalfGap, 1, c.Width/2
	if g.side(i) == 1 {
		x, fx = c.Length/2+spawnHalfGap, -1
	}
	spread := 1.0
	if isGrassScene(g.cfg.Scene) && !g.riverBetween() { // the middle is water: each side starts in a field of its own, diagonally across
		y, spread = c.Width*float64(1+2*g.side(i))/4, 0.5
	}
	switch len(g.P) {
	case 4:
		y += float64(2*(i/2)-1) * spread * c.Width / 6
	case 6:
		y += float64(i/2-1) * spread * c.Width / 4
	}
	return x, y, fx
}

// layTerrain lays this round's ground. It draws nothing from the random source when the config has none, so a court
// without terrain plays exactly as before.
func (g *Game) layTerrain() {
	g.Terrain = nil
	if isGrassScene(g.cfg.Scene) {
		g.layGrassField()
		return
	}
	tc := g.cfg.Terrain
	if len(tc.Mix) == 0 && tc.Lava.Count+tc.Water.Count+tc.Grass.Count+tc.Rock.Count == 0 {
		return
	}
	if len(tc.Mix) > 0 { // this round's kind of ground (tc is a copy): its own numbers on top, the water and the lava only if the pick has them
		sum := 0.0
		for _, m := range tc.Mix {
			sum += m.Weight
		}
		pick, m := g.rng.Float64()*sum, tc.Mix[len(tc.Mix)-1]
		for _, c := range tc.Mix {
			if pick < c.Weight {
				m = c
				break
			}
			pick -= c.Weight
		}
		tc = tc.resolve(m)
		if !m.Water {
			tc.Water.Count = 0
		}
		if !m.Lava {
			tc.Lava.Count = 0
		}
		if !m.Grass {
			tc.Grass.Count = 0
		}
	}
	if tc.Lava.Count+tc.Water.Count+tc.Grass.Count+tc.Rock.Count == 0 {
		return
	}
	var zones, rocks []Rect                                                      // a rock may stand on any ground; lava, pools and grass do not overlap each other, and rocks do not overlap each other
	free := func(r Rect, taken []Rect, mayMeetMirror bool, clear float64) bool { // clear of the spawn points and of what is laid of its kind, and (unless it may) of its own mirror image
		m := g.mirror(r)
		if !mayMeetMirror && r.overlaps(m) {
			return false
		}
		if d := tc.CenterClear; d > 0 && r.nearEllipse(g.court.Length/2, g.court.Width/2, d) { // its mirror image is as near the middle as it is
			return false
		}
		for _, o := range [2]Rect{r, m} {
			for i := range g.P {
				if sx, sy, _ := g.spawnAt(i); o.near(sx, sy, clear) {
					return false
				}
			}
		}
		for _, o := range taken {
			if r.overlaps(o) || m.overlaps(o) {
				return false
			}
		}
		return true
	}
	lay := func(z TerrainZoneCfg, water bool) []Rect {
		clear := terrainClear
		if water {
			clear = tc.Water.SpawnClear
		}
		var out []Rect
		for n := 0; n < z.Count; n++ {
			for try := 0; try < terrainTries; try++ {
				l := math.Min(math.Round(z.MinLength+g.rng.Float64()*(z.MaxLength-z.MinLength)), g.court.Length)
				w := math.Min(math.Round(z.MinWidth+g.rng.Float64()*(z.MaxWidth-z.MinWidth)), g.court.Width)
				r := Rect{math.Round(g.rng.Float64() * (g.court.Length - l)), math.Round(g.rng.Float64() * (g.court.Width - w)), l, w}
				if water && tc.Water.EdgeSnap > 0 { // near an edge its middle moves onto the wall: half of it is in the court and half in the sea, which it joins
					if r.X < tc.Water.EdgeSnap {
						r.X = -r.L / 2
					}
					if g.court.Length-(r.X+r.L) < tc.Water.EdgeSnap {
						r.X = g.court.Length - r.L/2
					}
					if r.Y < tc.Water.EdgeSnap {
						r.Y = -r.W / 2
					}
					if g.court.Width-(r.Y+r.W) < tc.Water.EdgeSnap {
						r.Y = g.court.Width - r.W/2
					}
				}
				if free(r, zones, water, clear) { // a pool may run into its own mirror image: the two make one pool across the middle
					m := g.mirror(r)
					zones = append(zones, r, m)
					out = append(out, r, m)
					break
				}
			}
		}
		return out
	}
	t := &Terrain{RockHP: tc.Rock.HP, cfg: &tc}
	rr := tc.Rock.Radius
	for n := 0; n < tc.Rock.Count; n++ {
		for try := 0; try < terrainTries; try++ {
			x := math.Round(rr + g.rng.Float64()*(g.court.Length-2*rr))
			y := math.Round(rr + g.rng.Float64()*(g.court.Width-2*rr))
			r := Rect{x - rr, y - rr, 2 * rr, 2 * rr}
			if free(r, rocks, false, terrainClear) {
				m := g.mirror(r)
				rocks = append(rocks, r, m)
				for _, c := range [2]Rect{r, m} {
					g.Balls = append(g.Balls, Ball{K: ballRock, Owner: -1, X: c.X + rr, Y: c.Y + rr, HP: tc.Rock.HP, Life: rockLife, Rad: rr})
				}
				break
			}
		}
	}
	t.Lava = lay(tc.Lava.TerrainZoneCfg, false)
	t.Water = lay(tc.Water.TerrainZoneCfg, true)
	t.Grass = lay(tc.Grass.TerrainZoneCfg, false) // last, so a court without grass draws the same from the random source as before
	g.Terrain = t
}

// stepTerrain burns whoever stands in lava at ground level. HP comes off in whole points as they add up, and is taken from the
// ultimate's reckoning (hpAdj): the ground is nobody's attack, so it fills no charge for either side.
func (g *Game) stepTerrain(dt float64) {
	dps := g.terrainCfg().Lava.DamagePerSecond
	if g.Terrain == nil || dps <= 0 || len(g.Terrain.Lava) == 0 {
		return
	}
	for i := range g.P {
		p := &g.P[i]
		if p.HP <= 0 || p.Kind == dummy || !groundReach.hits(p) || !anyHas(g.Terrain.Lava, p.X, p.Y) {
			continue
		}
		p.LavaAcc += dps * dt
		if n := int(p.LavaAcc); n > 0 {
			p.LavaAcc -= float64(n)
			before := p.HP
			g.hit(p, n)
			g.hpAdj[i] -= before - p.HP
		}
	}
}

// waterFactor is how fast slot i walks where it stands in a pool, compared with usual.
func (g *Game) waterFactor(i int) float64 {
	if g.Terrain == nil {
		return 1
	}
	p := &g.P[i]
	if p.Kind == magikarp || p.Kind == gyarados { // water is theirs: faster over a pool, at any height
		if g.Terrain.wet(p.X, p.Y) {
			if p.Kind == gyarados {
				return g.cfg.Gyarados.WaterSpeed
			}
			return g.cfg.Magikarp.WaterSpeed
		}
		return 1
	}
	if groundReach.hits(p) && g.Terrain.wet(p.X, p.Y) {
		return 1 - g.terrainCfg().Water.Slow
	}
	return 1
}
