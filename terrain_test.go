package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func terrainConfig() Config {
	cfg := DefaultConfig()
	cfg.Terrain.Lava.Count, cfg.Terrain.Water.Count, cfg.Terrain.Rock.Count = 2, 2, 3
	return cfg
}

// A court without terrain config is bare, and the round does not draw from the random source for it.
func TestNoTerrainByDefault(t *testing.T) {
	g := NewGame(DefaultConfig())
	if g.Terrain != nil || len(g.Balls) != 0 {
		t.Fatalf("terrain %v, balls %d on a default court", g.Terrain, len(g.Balls))
	}
}

func TestTerrainIsMirroredClearOfSpawnsAndNeverOverlaps(t *testing.T) {
	cfg := terrainConfig()
	seenOnZone := false
	for seed := uint64(0); seed < 200; seed++ {
		g := NewGame(cfg)
		g.rng = rand.New(rand.NewPCG(seed, 7))
		g.Reset()
		tr := g.Terrain
		var rects []Rect
		for _, set := range [][]Rect{tr.Lava, tr.Water} {
			if len(set)%2 != 0 {
				t.Fatalf("seed %d: %d patches, want pairs", seed, len(set))
			}
			for k := 0; k < len(set); k += 2 {
				if g.mirror(set[k]) != set[k+1] {
					t.Fatalf("seed %d: %v and %v are not mirror images", seed, set[k], set[k+1])
				}
			}
			rects = append(rects, set...)
		}
		rr := cfg.Terrain.Rock.Radius
		rocks := 0
		var rocksAt []Rect // a rock may stand on lava or in a pool, so rocks are only checked against each other
		for _, b := range g.Balls {
			if b.K != ballRock {
				continue
			}
			rocks++
			if b.HP != cfg.Terrain.Rock.HP || b.X < rr || b.X > g.court.Length-rr || b.Y < rr || b.Y > g.court.Width-rr {
				t.Fatalf("seed %d: rock %+v", seed, b)
			}
			found := false
			for _, o := range g.Balls {
				found = found || (o.K == ballRock && o.X == g.court.Length-b.X && o.Y == g.court.Width-b.Y)
			}
			if !found {
				t.Fatalf("seed %d: rock at (%v,%v) has no mirror image", seed, b.X, b.Y)
			}
			rocksAt = append(rocksAt, Rect{b.X - rr, b.Y - rr, 2 * rr, 2 * rr})
		}
		if rocks%2 != 0 || rocks == 0 {
			t.Fatalf("seed %d: %d rocks", seed, rocks)
		}
		for _, set := range [][]Rect{rects, rocksAt} {
			for a := range set {
				for b := a + 1; b < len(set); b++ {
					if set[a].overlaps(set[b]) && g.mirror(set[a]) != set[b] { // a pool may meet its own mirror image
						t.Fatalf("seed %d: %v overlaps %v", seed, set[a], set[b])
					}
				}
				for i := range g.P {
					if sx, sy, _ := g.spawnAt(i); set[a].near(sx, sy, terrainClear) {
						t.Fatalf("seed %d: %v is on top of spawn %d", seed, set[a], i)
					}
				}
			}
		}
		onZone := false
		for _, o := range rocksAt {
			for _, z := range rects {
				onZone = onZone || o.overlaps(z)
			}
		}
		seenOnZone = seenOnZone || onZone
	}
	if !seenOnZone {
		t.Fatal("in 200 rounds no rock ever stood on lava or in a pool: the test does not cover it")
	}
}

func TestTerrainSizesFollowTheConfig(t *testing.T) {
	cfg := terrainConfig()
	cfg.Terrain.Lava.MinLength, cfg.Terrain.Lava.MaxLength = 120, 120
	cfg.Terrain.Lava.MinWidth, cfg.Terrain.Lava.MaxWidth = 90, 90
	cfg.Terrain.Rock.Radius, cfg.Terrain.Rock.HP = 25, 7
	g := NewGame(cfg)
	for _, r := range g.Terrain.Lava {
		if r.L != 120 || r.W != 90 {
			t.Fatalf("lava %v, want 120 x 90", r)
		}
	}
	for _, b := range g.Balls {
		if b.K == ballRock && (g.ballRadius(&b) != 25 || b.HP != 7) {
			t.Fatalf("rock radius %v hp %d", g.ballRadius(&b), b.HP)
		}
	}
}

func TestACountOfZeroLaysNone(t *testing.T) {
	cfg := terrainConfig()
	cfg.Terrain.Lava.Count, cfg.Terrain.Rock.Count = 0, 0
	g := NewGame(cfg)
	if len(g.Terrain.Lava) != 0 || len(g.Terrain.Water) == 0 || len(g.Balls) != 0 {
		t.Fatalf("lava %d water %d balls %d", len(g.Terrain.Lava), len(g.Terrain.Water), len(g.Balls))
	}
}

// A pool whose box comes near an edge of the court has its middle on the wall.
func TestAPoolNearTheEdgeIsCentredOnIt(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Terrain.Water.Count = 1
	cfg.Terrain.Water.MinLength, cfg.Terrain.Water.MaxLength = 300, 300
	cfg.Terrain.Water.MinWidth, cfg.Terrain.Water.MaxWidth = 200, 200
	edge, inner := 0, 0
	for seed := uint64(0); seed < 100; seed++ {
		g := NewGame(cfg)
		g.rng = rand.New(rand.NewPCG(seed, 1))
		g.Reset()
		for _, r := range g.Terrain.Water {
			for _, s := range []struct{ gap, half float64 }{{r.X, r.L / 2}, {g.court.Length - r.X - r.L, r.L / 2}, {r.Y, r.W / 2}, {g.court.Width - r.Y - r.W, r.W / 2}} {
				switch {
				case s.gap == -s.half: // its middle is on the wall
					edge++
				case s.gap >= waterEdgeSnap:
					inner++
				default:
					t.Fatalf("seed %d: pool %v stops %v short of an edge, neither on it nor clear of it", seed, r, s.gap)
				}
			}
		}
	}
	if edge == 0 || inner == 0 {
		t.Fatalf("%d sides on an edge, %d off: the test does not cover both", edge, inner)
	}
}

func TestLavaAndPoolsAreEllipses(t *testing.T) {
	r := Rect{100, 100, 200, 100} // centre (200,150), radii 100 and 50
	for _, c := range []struct {
		x, y float64
		in   bool
	}{{200, 150, true}, {290, 150, true}, {310, 150, false}, {200, 195, true}, {200, 205, false}, {110, 110, false}, {120, 130, true}} {
		if r.has(c.x, c.y) != c.in {
			t.Errorf("(%v,%v) inside = %v, want %v", c.x, c.y, !c.in, c.in)
		}
	}
}

func terrainDuel(cfg Config) *Game {
	cfg.Terrain.Lava.Count, cfg.Terrain.Water.Count, cfg.Terrain.Rock.Count = 0, 0, 0
	g := duel(cfg, pikachu, snorlax)
	g.P[0].X, g.P[0].Y = 500, 500
	g.P[1].X, g.P[1].Y = 1500, 500
	return g
}

func TestLavaBurnsAtGroundLevelAndGivesNoCharge(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Terrain.Lava.DamagePerSecond = 20
	g := terrainDuel(cfg)
	g.Terrain = &Terrain{Lava: []Rect{{400, 400, 200, 200}}}
	hp0, ch0 := g.P[0].HP, g.P[1].Charge
	steps(g, int(2*tickRate)) // two seconds standing in it
	if lost := hp0 - g.P[0].HP; lost < 39 || lost > 40 {
		t.Fatalf("lost %d HP in 2 s of 20 a second", lost)
	}
	if g.P[1].Charge > ch0+2*g.cfg.Snorlax.Ultimate.GainPerSecond+1e-6 {
		t.Fatalf("lava gave the other player charge: %v -> %v", ch0, g.P[1].Charge)
	}
	hp1 := g.P[1].HP
	g.P[1].X, g.P[1].Y = 500, 500 // up in the air: it passes over
	g.P[1].Z = 60
	steps(g, 3) // a jump comes down again, so only a moment
	if g.P[1].HP != hp1 {
		t.Fatalf("a body in the air burnt: %d -> %d", hp1, g.P[1].HP)
	}
	g.P[0].X = 700 // out of it
	hp := g.P[0].HP
	steps(g, int(tickRate))
	if g.P[0].HP != hp {
		t.Fatalf("burnt outside the lava: %d -> %d", hp, g.P[0].HP)
	}
}

func TestWaterSlowsWalkingOnlyInsideThePool(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Terrain.Water.Slow = 0.4
	walk := func(inPool bool) float64 {
		g := terrainDuel(cfg)
		g.Terrain = &Terrain{Water: []Rect{{400, 400, 300, 200}}}
		if !inPool {
			g.P[0].X = 800
		}
		g.P[0].In.DX = 1
		x0 := g.P[0].X
		steps(g, 4)
		return (g.P[0].X - x0) / (4 * dt)
	}
	dry, wet := walk(false), walk(true)
	if math.Abs(dry-cfg.Pikachu.WalkSpeed) > 1 || math.Abs(wet-dry*0.6) > 1 {
		t.Fatalf("dry %v wet %v, want %v and %v", dry, wet, cfg.Pikachu.WalkSpeed, cfg.Pikachu.WalkSpeed*0.6)
	}
}

func rockGame(cfg Config) (*Game, *Ball) {
	g := terrainDuel(cfg)
	g.Balls = []Ball{{K: ballRock, Owner: -1, X: 700, Y: 500, HP: 30, Life: rockLife, Rad: cfg.Terrain.Rock.Radius}}
	return g, &g.Balls[0]
}

func TestARockBlocksBothPlayersUntilItBreaks(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Terrain.Rock.Radius = 40
	for slot, dx := range map[int]int{0: 1, 1: -1} {
		g, _ := rockGame(cfg)
		g.P[0].X, g.P[1].X = 500, 900
		g.P[0].Y, g.P[1].Y = 500, 500
		g.P[slot].In.DX = dx
		steps(g, int(3*tickRate)) // plenty of time to cross it
		gap := math.Abs(g.P[slot].X - 700)
		if want := g.radius(slot) + 40 - 1; gap < want {
			t.Fatalf("slot %d walked into the rock: %v from its middle, want at least %v", slot, gap, want)
		}
		if (g.P[slot].X < 700) != (slot == 0) {
			t.Fatalf("slot %d is on the far side of the rock", slot)
		}
		g.Balls[0].HP = 0 // broken
		steps(g, int(3*tickRate))
		if (g.P[slot].X < 700) == (slot == 0) {
			t.Fatalf("slot %d is still held back after the rock broke (x=%v)", slot, g.P[slot].X)
		}
		if len(g.Balls) != 0 {
			t.Fatalf("a broken rock is still there: %+v", g.Balls)
		}
	}
}

func TestARockStopsAProjectileOfEitherPlayerAndTakesItsDamage(t *testing.T) {
	cfg := DefaultConfig()
	for _, owner := range []int{0, 1} {
		g, rock := rockGame(cfg)
		dx := 1.0
		x := 560.0
		if owner == 1 {
			dx, x = -1, 840
		}
		g.Balls = append(g.Balls, Ball{K: ballFire, Owner: owner, X: x, Y: 500, DX: dx, Left: 1000, HP: 1})
		steps(g, 30)
		if fires(g) != 0 {
			t.Fatalf("owner %d: the fire ball went through the rock", owner)
		}
		if want := 30 - cfg.Charizard.FireBreath.Damage; g.Balls[0].K != ballRock || g.Balls[0].HP != want {
			t.Fatalf("owner %d: rock %+v (%v), want HP %d", owner, g.Balls[0], rock, want)
		}
	}
}

func TestARockOfTheCourtLastsAndComesBackNextRound(t *testing.T) {
	cfg := terrainConfig()
	g := NewGame(cfg)
	n := len(g.Balls)
	steps(g, int(20*tickRate))
	if len(g.Balls) != n {
		t.Fatalf("%d rocks after 20 s, were %d", len(g.Balls), n)
	}
	g.Balls = nil
	g.Reset()
	if len(g.Balls) == 0 {
		t.Fatal("no rocks laid when the round started over")
	}
}

func TestTerrainConfigIsChecked(t *testing.T) {
	for name, edit := range map[string]func(*Config){
		"lava ranges":  func(c *Config) { c.Terrain.Lava.MinLength = c.Terrain.Lava.MaxLength + 1 },
		"water count":  func(c *Config) { c.Terrain.Water.Count = maxTerrainCount + 1 },
		"water slow":   func(c *Config) { c.Terrain.Water.Slow = 1 },
		"lava damage":  func(c *Config) { c.Terrain.Lava.DamagePerSecond = -1 },
		"rock radius":  func(c *Config) { c.Terrain.Rock.Radius = 0 },
		"rock hp":      func(c *Config) { c.Terrain.Rock.HP = 0 },
		"rock count":   func(c *Config) { c.Terrain.Rock.Count = -1 },
		"water widths": func(c *Config) { c.Terrain.Water.MinWidth = 0 },
		"center clear": func(c *Config) { c.Terrain.CenterClear = -1 },
		"water clear":  func(c *Config) { c.Terrain.Water.SpawnClear = -1 },
		"edge snap":    func(c *Config) { c.Terrain.Water.EdgeSnap = -1 },
	} {
		cfg := DefaultConfig()
		edit(&cfg)
		if cfg.validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The checked-in numbers must fit the small phone court too: there the middle is taken by the spawn points and the patches have to share what is left.
func TestTheLiveTerrainFitsBothCourts(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{modeMobile, modeWeb} {
		lava, water := 0, 0
		for seed := uint64(0); seed < 100; seed++ {
			g := NewGameFor(cfg, mode)
			g.rng = rand.New(rand.NewPCG(seed, 1))
			g.Reset()
			lava, water = lava+len(g.Terrain.Lava), water+len(g.Terrain.Water)
		}
		if lava < 100*cfg.Terrain.Lava.Count || water < 100*cfg.Terrain.Water.Count { // at least one patch of each pair on average
			t.Errorf("%s court: %d lava and %d water in 100 rounds", mode, lava, water)
		}
	}
}

// Lava burns bodies only: a rock standing on it keeps its HP, and a skill still wears it down.
func TestARockOnLavaIsNotBurntButSkillsStillHurtIt(t *testing.T) {
	g, _ := rockGame(DefaultConfig())
	g.Terrain = &Terrain{Lava: []Rect{{600, 400, 200, 200}}}
	g.cfg.Terrain.Lava.DamagePerSecond = 500
	steps(g, int(2*tickRate))
	if g.Balls[0].HP != 30 {
		t.Fatalf("the lava burnt the rock: HP %d", g.Balls[0].HP)
	}
	g.Balls = append(g.Balls, Ball{K: ballFire, Owner: 0, X: 560, Y: 500, DX: 1, Left: 1000, HP: 1})
	steps(g, 30)
	if g.Balls[0].HP >= 30 {
		t.Fatalf("a fire ball did not hurt the rock on lava: HP %d", g.Balls[0].HP)
	}
}

// A pool may lie across the middle, running into its own mirror image (and so be one pool); lava and rocks still may not, and a pool still keeps off the spawn points.
func TestAPoolMayRunIntoItsMirrorImage(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Terrain.Water.Count, cfg.Terrain.Water.SpawnClear = 1, 60
	cfg.Terrain.Water.MinWidth, cfg.Terrain.Water.MaxWidth, cfg.Terrain.Water.MinLength, cfg.Terrain.Water.MaxLength = 240, 440, 160, 260
	across := 0
	for seed := uint64(0); seed < 300; seed++ {
		g := NewGame(cfg)
		g.rng = rand.New(rand.NewPCG(seed, 5))
		g.Reset()
		for _, r := range g.Terrain.Water {
			for i := range g.P {
				if sx, sy, _ := g.spawnAt(i); r.near(sx, sy, 60) {
					t.Fatalf("seed %d: pool %v on spawn %d", seed, r, i)
				}
			}
		}
		if len(g.Terrain.Water) == 2 && g.Terrain.Water[0].overlaps(g.Terrain.Water[1]) {
			across++
		}
	}
	if across < 3 {
		t.Fatalf("a pool ran into its mirror image in only %d of 300 rounds", across)
	}
	cfg.Terrain.Water.Count, cfg.Terrain.Lava.Count = 0, 1
	for seed := uint64(0); seed < 100; seed++ {
		g := NewGame(cfg)
		g.rng = rand.New(rand.NewPCG(seed, 5))
		g.Reset()
		if l := g.Terrain.Lava; len(l) == 2 && l[0].overlaps(l[1]) {
			t.Fatalf("seed %d: lava %v runs into its mirror image", seed, l)
		}
	}
}

// edge_snap 0 never moves a pool onto an edge.
func TestWaterEdgeSnapZeroNeverMovesAPool(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Terrain.Water.Count, cfg.Terrain.Water.EdgeSnap = 1, 0
	laid := 0
	for seed := uint64(0); seed < 100; seed++ {
		g := NewGame(cfg)
		g.rng = rand.New(rand.NewPCG(seed, 9))
		g.Reset()
		for _, r := range g.Terrain.Water {
			laid++
			if r.X < 0 || r.Y < 0 || r.X+r.L > g.court.Length || r.Y+r.W > g.court.Width {
				t.Fatalf("seed %d: pool %v was moved onto an edge with edge_snap 0", seed, r)
			}
		}
	}
	if laid < 100 {
		t.Fatalf("only %d pools laid in 100 rounds", laid)
	}
}

// center_clear keeps lava, pools and rocks off the middle of the court; without it they do lie there now and then.
func TestCenterClearKeepsTheMiddleBare(t *testing.T) {
	const d = 90.0
	for _, clear := range []float64{0, d} {
		cfg := terrainConfig()
		cfg.Terrain.Water.SpawnClear, cfg.Terrain.Water.EdgeSnap = 20, 10
		cfg.Terrain.Water.Count, cfg.Terrain.Lava.Count, cfg.Terrain.Rock.Count = 3, 3, 6
		cfg.Terrain.CenterClear = clear
		onMiddle := 0
		for seed := uint64(0); seed < 300; seed++ {
			g := NewGame(cfg)
			g.rng = rand.New(rand.NewPCG(seed, 11))
			g.Reset()
			cx, cy := g.court.Length/2, g.court.Width/2
			var at []Rect
			at = append(at, g.Terrain.Lava...)
			at = append(at, g.Terrain.Water...)
			for _, b := range g.Balls {
				if b.K == ballRock {
					at = append(at, Rect{b.X - b.Rad, b.Y - b.Rad, 2 * b.Rad, 2 * b.Rad})
				}
			}
			for _, r := range at {
				if r.nearEllipse(cx, cy, d-5) {
					onMiddle++
					break
				}
			}
		}
		if clear == 0 && onMiddle == 0 {
			t.Fatal("without center_clear nothing ever lay on the middle: the test does not cover it")
		}
		if clear > 0 && onMiddle != 0 {
			t.Fatalf("center_clear %v: ground within the zone in %d of 300 rounds", clear, onMiddle)
		}
	}
}

// terrain.mix: the rocks are always there, and each round has the water and the lava its pick says, in the weights given.
func TestTerrainMixPicksTheKindOfGroundByWeight(t *testing.T) {
	cfg := terrainConfig()
	cfg.Terrain.Water.SpawnClear, cfg.Terrain.CenterClear = 20, 0
	cfg.Terrain.Water.Count, cfg.Terrain.Lava.Count = 1, 1
	cfg.Terrain.Mix = []TerrainMix{{Water: true, Lava: true, Weight: 40}, {Water: true, Weight: 30}, {Lava: true, Weight: 30}}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	var got [4]int // by water*2 + lava
	const rounds = 2000
	for seed := uint64(0); seed < rounds; seed++ {
		g := NewGame(cfg)
		g.rng = rand.New(rand.NewPCG(seed, 13))
		g.Reset()
		rocks := 0
		for _, b := range g.Balls {
			if b.K == ballRock {
				rocks++
			}
		}
		if rocks == 0 {
			t.Fatalf("seed %d: no rocks", seed)
		}
		k := 0
		if len(g.Terrain.Water) > 0 {
			k += 2
		}
		if len(g.Terrain.Lava) > 0 {
			k++
		}
		got[k]++
	}
	for k, want := range map[int]float64{3: 0.4, 2: 0.3, 1: 0.3} {
		if f := float64(got[k]) / rounds; math.Abs(f-want) > 0.05 {
			t.Errorf("water %v lava %v in %.2f of the rounds, want about %.2f", k >= 2, k%2 == 1, f, want)
		}
	}
	if got[0] != 0 {
		t.Errorf("%d rounds with neither", got[0])
	}
	cfg.Terrain.Mix = []TerrainMix{{Water: true, Lava: true}}
	if cfg.validate() == nil {
		t.Error("weights adding up to 0 were accepted")
	}
}

// Each scenario of terrain.mix may carry its own lava / water / rock numbers; what it leaves out keeps the top-level value.
func TestTerrainScenarioOverrides(t *testing.T) {
	cfg := terrainConfig()
	cfg.Terrain.Lava.Count, cfg.Terrain.Water.Count, cfg.Terrain.Rock.Count = 1, 1, 1
	one, five, big := 1, 5, 70.0
	cfg.Terrain.Mix = []TerrainMix{{Water: true, Lava: true, Weight: 1,
		LavaCfg: &LavaOverride{ZoneOverride: ZoneOverride{Count: &five}},
		RockCfg: &RockOverride{Count: &one, Radius: &big}}}
	for seed := uint64(1); seed <= 20; seed++ {
		g := NewGame(cfg)
		g.rng = rand.New(rand.NewPCG(seed, 7))
		g.Reset()
		if n := len(g.Terrain.Lava); n < 2 || n > 10 || n%2 != 0 {
			t.Fatalf("lava %d, want pairs of up to 5", n)
		}
		if len(g.Terrain.Water) > 2 || len(g.Balls) != 2 || g.Balls[0].Rad != 70 {
			t.Fatalf("water %d balls %d rad %v", len(g.Terrain.Water), len(g.Balls), g.Balls[0].Rad)
		}
	}
	if cfg.Terrain.Lava.Count != 1 {
		t.Fatal("the config itself was changed")
	}
	bad := -1.0
	cfg.Terrain.Mix[0].WaterCfg = &WaterOverride{Slow: &bad}
	if cfg.Terrain.validate() == nil {
		t.Fatal("a bad scenario number was accepted")
	}
}
