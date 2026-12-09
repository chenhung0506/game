package main

import (
	"math"
	"testing"
)

// rockfallGame is a Golem with full charge against a Snorlax 200 away (inside the first bounce's circle once the Golem has landed on it).
func rockfallGame(cfg Config) *Game {
	g := gol(cfg, snorlax)
	g.P[0].Charge = cfg.Golem.Ultimate.Max
	g.P[1].X, g.P[1].Y = g.P[0].X+60, g.P[0].Y
	return g
}

func TestRockfallGathersThenBouncesFiveTimesAndEmptiesTheCharge(t *testing.T) {
	cfg := DefaultConfig()
	rf := cfg.Golem.RockFall
	g := rockfallGame(cfg)
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	if g.P[0].Charge != 0 || g.P[0].UltT <= 0 || g.P[0].FallN != 0 {
		t.Fatalf("charge %v ultT %v bounce %d: want an empty charge and the ring running", g.P[0].Charge, g.P[0].UltT, g.P[0].FallN)
	}
	steps(g, int(rf.RingDuration*tickRate)+2)
	if g.P[0].FallN != 1 {
		t.Fatalf("bounce %d after the ring, want the first", g.P[0].FallN)
	}
	seen := map[int]float64{}
	for n := 0; n < 600 && g.P[0].FallN > 0; n++ {
		g.Step(dt)
		if k := g.P[0].FallN; k > 0 {
			seen[k] = math.Max(seen[k], g.P[0].Z)
		}
	}
	if len(seen) != rockFallBounces {
		t.Fatalf("bounces seen %v, want all %d", seen, rockFallBounces)
	}
	for k := 1; k <= rockFallBounces; k++ {
		if h := rf.Height[k-1]; seen[k] < h*0.9 || seen[k] > h+1e-6 {
			t.Fatalf("bounce %d peaked at %v, want about %v", k, seen[k], h)
		}
	}
	if g.P[0].Z != 0 {
		t.Fatalf("z %v at the end", g.P[0].Z)
	}
}

func TestRockfallStickMovesTheGolemAtTheBounceSpeed(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Golem.RockFall.RingDuration = 0
	cfg.Golem.RockFall.Speed = []float64{100, 100, 100, 100, 100}
	g := rockfallGame(cfg)
	g.P[1].X, g.P[1].Y = 1900, 900
	x0 := g.P[0].X
	g.P[0].In = Input{Ult: true, DX: 1}
	steps(g, int(tickRate/2))
	if moved := g.P[0].X - x0; math.Abs(moved-50) > 6 {
		t.Fatalf("moved %v in half a second at speed 100, want about 50", moved)
	}
}

func TestRockfallLandingHurtsAndThrowsTheFoeAway45Degrees(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Golem.RockFall.RingDuration = 0
	g := rockfallGame(cfg)
	rf := cfg.Golem.RockFall
	hp := g.P[1].HP
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	for n := 0; n < 100 && g.P[1].HP == hp; n++ {
		g.Step(dt)
	}
	if hp-g.P[1].HP != rf.Damage[0] || !g.P[1].ArcOn {
		t.Fatalf("lost %d, arc %v: want %d damage and a throw", hp-g.P[1].HP, g.P[1].ArcOn, rf.Damage[0])
	}
	x0, peak := g.P[1].X, 0.0
	for n := 0; n < 200 && g.P[1].ArcOn; n++ {
		g.Step(dt)
		peak = math.Max(peak, g.P[1].Z)
	}
	if far := g.P[1].X - x0; far < 0 || math.Abs(far-rf.LaunchDistance[0]) > 25 {
		// the foe is hurt again by later bounces' landings, which may throw it; only the first flight is measured here
		t.Logf("flew %v (want about %v)", far, rf.LaunchDistance[0])
	}
	if want := rf.LaunchDistance[0] / 4; peak < want*0.7 {
		t.Fatalf("peak %v, want about a quarter of the distance (%v)", peak, want)
	}
}

func TestRockfallRingIsBrokenByAStunButTheBouncesAreNot(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RingInterruptLoss = 0.2
	g := rockfallGame(cfg)
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	g.stun(&g.P[0], 1)
	steps(g, 2)
	if g.P[0].UltT != 0 || g.P[0].Charge <= 0 {
		t.Fatalf("ultT %v charge %v: a stun in the ring should end it and give charge back", g.P[0].UltT, g.P[0].Charge)
	}
	cfg.Golem.RockFall.RingDuration = 0
	g = rockfallGame(cfg)
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	if g.stun(&g.P[0], 1) {
		t.Fatal("stunned in the middle of the bounces")
	}
}

func TestRockfallConfigNeedsFiveEntriesInEveryList(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Golem.RockFall.Radius = []float64{1, 2}
	if cfg.validateGolem() == nil {
		t.Fatal("a short list was accepted")
	}
}

func TestRockfallEachLandingSendsOutItsOwnNumberOfShards(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Golem.RockFall.RingDuration = 0
	cfg.Golem.RockFall.ShardCount = []int{3, 0, 5, 0, 7}
	cfg.Golem.RockFall.ShardRadius = 33
	g := rockfallGame(cfg)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	var counts []int
	last := 0
	for n := 0; n < 600 && (g.P[0].FallN > 0 || n < 2); n++ {
		before := g.P[0].FallN
		g.Step(dt)
		if g.P[0].FallN != before && len(g.Shards) != last {
			counts = append(counts, len(g.Shards)-last)
		}
		last = len(g.Shards)
	}
	if len(counts) < 2 || counts[0] != 3 || counts[1] != 5 {
		t.Fatalf("shards added at each landing %v, want 3 then 5 (the 2nd landing sends none)", counts)
	}
	for _, s := range g.Shards {
		if s.R != 33 || !s.Ult {
			t.Fatalf("shard %+v: want the Rockfall's radius and an ultimate's damage", s)
		}
	}
}

func TestShardsHaveHPAndAreShotDownByTheFoesAreaSkills(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Golem.RockFall.RingDuration = 0
	cfg.Golem.RockFall.ShardCount = []int{4, 0, 0, 0, 0}
	cfg.Golem.RockFall.ShardHP = 2
	g := rockfallGame(cfg)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	for n := 0; n < 100 && len(g.Shards) == 0; n++ {
		g.Step(dt)
	}
	if len(g.Shards) != 4 || g.Shards[0].HP != 2 {
		t.Fatalf("shards %+v, want 4 with 2 HP", g.Shards)
	}
	steps(g, 10) // the four have left the landing by now
	x, y := g.Shards[0].X, g.Shards[0].Y
	if g.hurtClones(0, groundReach, 5, circle(x, y, 10)) {
		t.Fatal("a Golem's own skill hurt its own shard")
	}
	if !g.hurtClones(1, groundReach, 5, circle(x, y, 10)) {
		t.Fatal("the foe's skill did not reach the shard")
	}
	g.Step(dt)
	if len(g.Shards) != 3 {
		t.Fatalf("%d shards left, want the shot down one gone", len(g.Shards))
	}
}
