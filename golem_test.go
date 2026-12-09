package main

import (
	"encoding/json"
	"math"
	"testing"
)

// gol is a Golem (slot 0, at 300,250) against foe (slot 1, at 900,250).
func gol(cfg Config, foe int) *Game {
	g := duel(cfg, golem, foe)
	g.P[0].HP, g.P[1].HP = g.maxHP(0), g.maxHP(1)
	return g
}

// ---- Rock Slide ----

func TestRockSlideLandsOnTheOpponentWhenNoAimWasChosenAndHurtsOnlyWhenItLands(t *testing.T) {
	cfg := DefaultConfig()
	sb := cfg.Golem.RockSlide
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 300+300, 250 // within the range
	hp := g.P[1].HP
	gpress(g, Input{Slide: true})
	if len(g.Rocks) != 1 || math.Abs(g.Rocks[0].TX-g.P[1].X) > 1e-6 {
		t.Fatalf("balls %+v, want one to land on the opponent at %v", g.Rocks, g.P[1].X)
	}
	for n := 0; n < int(sb.Duration*tickRate)-3; n++ {
		g.Step(dt)
		if g.P[1].HP != hp {
			t.Fatal("hurt before the ball landed")
		}
	}
	if z := g.Rocks[0].Z; z <= 0 || z > sb.Height+1e-6 {
		t.Fatalf("height %v in flight, want it up in the air", z)
	}
	steps(g, 8)
	if g.P[1].HP >= hp {
		t.Fatal("the ball did not hurt where it landed")
	}
	if len(g.Rocks) != 0 {
		t.Fatal("the ball is still in the air")
	}
}

func TestRockSlideAtAnOpponentOutOfRangeLandsAsFarAsItGoes(t *testing.T) {
	cfg := DefaultConfig()
	sb := cfg.Golem.RockSlide
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 300+sb.Speed*sb.Duration+500, 250
	gpress(g, Input{Slide: true})
	if got := g.Rocks[0].TX - 300; math.Abs(got-sb.Speed*sb.Duration) > 1e-6 {
		t.Fatalf("lands %v away, want the range %v", got, sb.Speed*sb.Duration)
	}
}

func TestRockSlideWithAnAimLandsAtMaxRangeThatWay(t *testing.T) {
	cfg := DefaultConfig()
	sb := cfg.Golem.RockSlide
	g := gol(cfg, snorlax)
	g.P[0].X, g.P[0].Y = 800, 500
	g.P[1].X, g.P[1].Y = 1500, 500 // the opponent is to the right, the aim is up
	gpress(g, Input{Slide: true, CastX: 0, CastY: -3})
	b := g.Rocks[0]
	if math.Abs(b.TX-800) > 1e-6 || math.Abs((500-b.TY)-math.Min(500, sb.Speed*sb.Duration)) > 1e-6 {
		t.Fatalf("lands at %v,%v, want straight up from 800,500 as far as the range or the wall", b.TX, b.TY)
	}
}

func TestRockSlideFlamesSpreadOutAndDoNotComeBack(t *testing.T) {
	cfg := DefaultConfig()
	sb := cfg.Golem.RockSlide
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 2000, 900
	gpress(g, Input{Slide: true})
	for len(g.Shards) == 0 && len(g.Rocks) > 0 {
		g.Step(dt)
	}
	if len(g.Shards) != sb.ShardCount {
		t.Fatalf("%d shards, want %d", len(g.Shards), sb.ShardCount)
	}
	tx, ty := g.Shards[0].X, g.Shards[0].Y
	for n := 0; n < int((sb.ShardSpreadDistance/sb.ShardSpreadSpeed)*tickRate)+5; n++ {
		g.Step(dt)
		for _, f := range g.Shards {
			if math.Hypot(f.X-tx, f.Y-ty) > sb.ShardSpreadDistance+1 {
				t.Fatalf("a shard went %v out, past %v", math.Hypot(f.X-tx, f.Y-ty), sb.ShardSpreadDistance)
			}
		}
	}
	if len(g.Shards) != 0 {
		t.Fatalf("%d shards left after they had spread their distance", len(g.Shards))
	}
}

func TestARockSlidesFlamesHurtTheOpponentOnlyOnceBetweenThem(t *testing.T) {
	cfg := DefaultConfig()
	sb := &cfg.Golem.RockSlide
	sb.Damage, sb.ShardCount, sb.ShardRadius, sb.ShardDamage = 0, 36, 60, 7
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 300+300, 250
	g.Rocks = []rockBall{{Owner: 0, X: 300, Y: 250, X0: 300, Y0: 250, TX: 300 + 300 - 160, TY: 250}} // lands 160 short of it: outside the blast
	hp := g.P[1].HP
	steps(g, int(sb.Duration*tickRate)+int(sb.ShardSpreadDistance/sb.ShardSpreadSpeed*tickRate)+10)
	if lost := hp - g.P[1].HP; lost != 7 {
		t.Fatalf("lost %d, want exactly one hit of 7 from 36 shards that all reached it", lost)
	}
}

func TestRockSlideLandsAsFarAsTheAimIsLongAndNoFartherThanItsRange(t *testing.T) {
	cfg := DefaultConfig()
	reach := cfg.Golem.RockSlide.Speed * cfg.Golem.RockSlide.Duration
	for _, c := range []struct{ cast, share float64 }{{0.5, 0.5}, {0.25, 0.25}, {1, 1}, {3, 1}} {
		g := gol(cfg, snorlax)
		g.P[1].X, g.P[1].Y = 300+reach/2, 250 // the opponent stands right in the way: it must not pull the ball
		g.P[0].X, g.P[0].Y = 300, 250
		gpress(g, Input{Slide: true, CastX: c.cast, CastY: 0})
		if want := 300 + reach*c.share; math.Abs(g.Rocks[0].TX-want) > 1e-6 || g.Rocks[0].TY != 250 {
			t.Fatalf("cast %v lands at %v,%v, want %v,250", c.cast, g.Rocks[0].TX, g.Rocks[0].TY, want)
		}
	}
}

func TestRockSlideAimedNearTheOpponentStaysWhereAimedAndIsNotPulledOntoIt(t *testing.T) {
	cfg := DefaultConfig()
	reach := cfg.Golem.RockSlide.Speed * cfg.Golem.RockSlide.Duration
	g := gol(cfg, snorlax)
	g.P[0].X, g.P[0].Y = 300, 250
	g.P[1].X, g.P[1].Y = 300+reach/2, 250+40 // a little off the line of the aim
	gpress(g, Input{Slide: true, CastX: 0.5, CastY: 0})
	if b := g.Rocks[0]; math.Abs(b.TX-(300+reach/2)) > 1e-6 || b.TY != 250 {
		t.Fatalf("lands at %v,%v, want %v,250 where it was aimed, not on the opponent", b.TX, b.TY, 300+reach/2)
	}
}

// ---- Rock Tomb ----

func TestGolemRockTombJumpsAndSteersFasterOrSlowerByHalvesAndRaisesTheRingOnLanding(t *testing.T) {
	cfg := DefaultConfig()
	rt := cfg.Golem.RockTomb
	cfg.Golem.RockTomb.AirSpeedFirstHalf, cfg.Golem.RockTomb.AirSpeedSecondHalf = 300, 60
	g := gol(cfg, snorlax)
	g.P[0].X, g.P[0].Y = 1000, 500
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].In = Input{Rock: true, DX: 1}
	var first, second, peak float64
	ticks := int(math.Round(rt.Duration * tickRate))
	for n := 1; n <= ticks; n++ {
		x := g.P[0].X
		g.Step(dt)
		peak = math.Max(peak, g.P[0].Z)
		if d := g.P[0].X - x; n <= ticks/2-1 {
			first = d / dt
		} else if n > ticks/2+1 && n < ticks {
			second = d / dt
		}
	}
	if math.Abs(first-300) > 1e-6 || math.Abs(second-60) > 1e-6 {
		t.Fatalf("air speeds %v then %v, want 300 then 60", first, second)
	}
	if math.Abs(peak-rt.Height) > rt.Height*0.05 {
		t.Fatalf("peak %v, want about %v", peak, rt.Height)
	}
	if g.P[0].Z != 0 || g.P[0].RockT != 0 {
		t.Fatalf("Z %v RockT %v after the jump", g.P[0].Z, g.P[0].RockT)
	}
	if n := stoneCount(g); n != rt.Count {
		t.Fatalf("%d stones, want %d", n, rt.Count)
	}
	for _, b := range g.Balls {
		if b.K != ballStone {
			continue
		}
		if d := math.Hypot(b.X-g.P[0].X, b.Y-g.P[0].Y); math.Abs(d-rt.RingRadius) > cfg.Golem.WalkSpeed*dt+1e-6 { // centred on where it was a tick before it stood
			t.Fatalf("a stone %v from the Golem, want %v", d, rt.RingRadius)
		}
		if b.HP != rt.StoneHP || math.Abs(b.Life-rt.StoneDuration) > dt+1e-9 { // it has already ticked once, on the landing step
			t.Fatalf("stone HP %d life %v, want %d and %v", b.HP, b.Life, rt.StoneHP, rt.StoneDuration)
		}
	}
}

func TestGolemRockTombLeavesOutStonesThatWouldBeOutsideTheCourt(t *testing.T) {
	cfg := DefaultConfig()
	g := gol(cfg, snorlax)
	g.P[0].X, g.P[0].Y = 100, 500 // near the left wall: the left of the ring is outside
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].In = Input{Rock: true}
	steps(g, int(cfg.Golem.RockTomb.Duration*tickRate)+2)
	n := stoneCount(g)
	if n == 0 || n >= cfg.Golem.RockTomb.Count {
		t.Fatalf("%d stones, want some but not all", n)
	}
	for _, b := range g.Balls {
		if b.K == ballStone && (b.X < 0 || b.X > g.court.Length || b.Y < 0 || b.Y > g.court.Width) {
			t.Fatalf("a stone outside the court at %v,%v", b.X, b.Y)
		}
	}
}

func TestStonesBlockTheOpponentButNotGolemOrWhatFliesOverThem(t *testing.T) {
	cfg := DefaultConfig()
	rt := cfg.Golem.RockTomb
	g := gol(cfg, snorlax)
	g.Balls = []Ball{{K: ballStone, Owner: 0, X: 600, Y: 250, HP: rt.StoneHP, Life: 5}}
	g.P[1].X, g.P[1].Y = 600+rt.StoneRadius+cfg.Snorlax.Radius+30, 250 // to its right, walking left into it
	g.P[1].In = Input{DX: -1}
	steps(g, 60)
	if gap := math.Hypot(g.P[1].X-600, g.P[1].Y-250); gap < rt.StoneRadius+cfg.Snorlax.Radius-1e-6 {
		t.Fatalf("the opponent walked into the stone: %v from its middle", gap)
	}
	g.P[0].X, g.P[0].Y = 600+rt.StoneRadius+cfg.Golem.Radius+30, 250
	g.P[0].In = Input{DX: -1}
	steps(g, 60)
	if g.P[0].X > 600 {
		t.Fatalf("the Golem is held by its own stone at %v", g.P[0].X)
	}
	// Above the band a body passes over.
	g = golFlyer(cfg, rt.MaxHeight+20)
	g.Balls = []Ball{{K: ballStone, Owner: 0, X: 600, Y: 250, HP: rt.StoneHP, Life: 5}}
	g.P[1].X, g.P[1].Y = 600+rt.StoneRadius+cfg.Charizard.Radius+30, 250
	g.P[1].In = Input{DX: -1}
	steps(g, 60)
	if g.P[1].X > 600 {
		t.Fatal("the stone held something above its band")
	}
}

func TestAStoneCrumblesWhenItsTimeIsUpAndIsWornDownByProjectiles(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Golem.RockTomb.StoneDuration = 1
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.Balls = []Ball{{K: ballStone, Owner: 0, X: 600, Y: 250, HP: 100, Life: 1}}
	steps(g, tickRate+2)
	if stoneCount(g) != 0 {
		t.Fatal("the stone outlived stone_duration")
	}
	// A projectile that runs into it is spent, and the stone loses that projectile's damage.
	g = gol(cfg, pikachu)
	g.Balls = []Ball{
		{K: ballStone, Owner: 0, X: 600, Y: 250, HP: 100, Life: 5},
		{K: ballElectro, Owner: 1, X: 603, Y: 250, DX: -1, HP: cfg.Pikachu.ElectroBall.HP},
	}
	g.Balls[0].X0, g.Balls[0].Y0, g.Balls[1].X0, g.Balls[1].Y0 = 600, 250, 603, 250
	g.clashBalls()
	if g.Balls[0].HP != 100-cfg.Pikachu.ElectroBall.ContactDamage {
		t.Fatalf("stone HP %d, want it to lose the ball's damage", g.Balls[0].HP)
	}
	if g.Balls[1].HP > 0 {
		t.Fatalf("the ball kept %d HP after hitting a stone", g.Balls[1].HP)
	}
}

// A ring of stones whose band reaches higher than a jump goes keeps the jumper in; a lower band is jumped over.
func TestARingWhoseBandIsHigherThanSnorlaxsJumpKeepsItIn(t *testing.T) {
	for _, tc := range []struct {
		maxHeight float64
		escapes   bool
	}{{120, false}, {60, true}} {
		cfg, err := LoadConfig("config.json") // the jump the game really has (its height and the speed it is steered at)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Golem.RockTomb.MaxHeight = tc.maxHeight
		g := duel(cfg, golem, snorlax)
		g.P[0].X, g.P[0].Y = 1000, 500
		g.P[1].X, g.P[1].Y = 1000, 500
		rt := cfg.Golem.RockTomb
		for n := 0; n < rt.Count; n++ {
			a := 2 * math.Pi * float64(n) / float64(rt.Count)
			g.Balls = append(g.Balls, Ball{K: ballStone, Owner: 0, X: 1000 + math.Cos(a)*rt.RingRadius, Y: 500 + math.Sin(a)*rt.RingRadius, HP: 1 << 20, Life: 1000})
		}
		furthest := 0.0
		for tick := 0; tick < int(10*tickRate); tick++ {
			g.P[1].In = Input{Skill: true, DX: 1} // jump and walk at the wall, again and again
			g.Step(dt)
			furthest = math.Max(furthest, math.Hypot(g.P[1].X-1000, g.P[1].Y-500))
		}
		if out := furthest > rt.RingRadius+rt.StoneRadius; out != tc.escapes {
			t.Fatalf("band up to %v: got out %v (furthest %.0f from the middle), want %v", tc.maxHeight, out, furthest, tc.escapes)
		}
	}
}

// golFlyer makes slot 1 a Charizard in the air at `height` (it stays there: the flight is long), against a Golem in slot 0.
func golFlyer(cfg Config, height float64) *Game {
	cfg.Charizard.Fly.Height = height
	cfg.Charizard.Fly.Duration = 100
	g := gol(cfg, charizard)
	g.P[1].In.Skill = true
	g.Step(dt)
	g.P[1].In = Input{}
	steps(g, 20)
	return g
}

// ---- Roll ----

// rollAway is a Golem at (300,250) with the foe out of its way, the roll just pressed along `dx, dy`.
func rollAway(cfg Config, dx, dy int) *Game {
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].In = Input{Skill: true, DX: dx, DY: dy}
	return g
}

func TestTheRollSpeedsUpEvenlyFromStartToEndSpeed(t *testing.T) {
	cfg := DefaultConfig()
	rl := cfg.Golem.Roll
	cfg.Court.Web, cfg.Court.Mobile = CourtConfig{MinLength: 4000, MinWidth: 1000, MaxLength: 4000, MaxWidth: 1000}, CourtConfig{MinLength: 4000, MinWidth: 1000, MaxLength: 4000, MaxWidth: 1000}
	g := rollAway(cfg, 1, 0)
	ticks := int(math.Round(rl.Duration * tickRate))
	prev := 0.0
	for n := 1; n <= ticks; n++ {
		x := g.P[0].X
		g.Step(dt)
		v := (g.P[0].X - x) / dt
		want := rl.StartSpeed + (rl.EndSpeed-rl.StartSpeed)*(float64(n)-0.5)*dt/rl.Duration
		if math.Abs(v-want) > 1e-6 || v <= prev {
			t.Fatalf("tick %d: speed %v, want %v rising from %v", n, v, want, prev)
		}
		prev = v
		g.P[0].In = Input{}
		if g.P[1].HP != g.maxHP(1) {
			t.Fatal("the foe was hurt: it was out of the way")
		}
	}
	if g.P[0].GolRollT != 0 {
		t.Fatalf("%v s of the roll left after its duration", g.P[0].GolRollT)
	}
	x := g.P[0].X
	g.Step(dt)
	if g.P[0].X != x {
		t.Fatal("it went on moving after the roll was over, without a stick")
	}
}

func TestTheRollIsSteeredAtMostTurnRateAndGoesStraightWithoutAStick(t *testing.T) {
	cfg := DefaultConfig()
	rl := cfg.Golem.Roll
	g := rollAway(cfg, 1, 0)
	g.Step(dt)
	for n := 0; n < 5; n++ { // no stick: straight on
		g.P[0].In = Input{}
		g.Step(dt)
		if a := math.Atan2(g.P[0].GolRollY, g.P[0].GolRollX); math.Abs(a) > 1e-9 {
			t.Fatalf("turned to %v rad with no stick", a)
		}
	}
	prev := 0.0
	for n := 1; n <= 8; n++ { // the stick says down (+y): it turns that way, at most turn_rate a second
		g.P[0].In = Input{DY: 1}
		g.Step(dt)
		a := math.Atan2(g.P[0].GolRollY, g.P[0].GolRollX)
		if d := a - prev; d > rl.TurnRate*dt+1e-9 || d < rl.TurnRate*dt*0.99 && a < math.Pi/2-1e-6 {
			t.Fatalf("tick %d: turned %v rad, want %v", n, d, rl.TurnRate*dt)
		}
		prev = a
	}
	for n := 0; n < 20; n++ { // it never turns past the stick
		g.P[0].In = Input{DY: 1}
		g.Step(dt)
	}
	if a := math.Atan2(g.P[0].GolRollY, g.P[0].GolRollX); math.Abs(a-math.Pi/2) > 1e-6 {
		t.Fatalf("angle %v, want it to settle on the stick (pi/2)", a)
	}
}

func TestTheRollHurtsAndPushesAFoeOnceAlongTheRoll(t *testing.T) {
	cfg := DefaultConfig()
	rl := cfg.Golem.Roll
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 700, 250
	hp := g.P[1].HP
	g.P[0].In = Input{Skill: true, DX: 1}
	var pushed float64
	hits := 0
	for n := 0; n < int(rl.Duration*tickRate)+3; n++ {
		x := g.P[1].X
		hpBefore := g.P[1].HP
		g.Step(dt)
		g.P[0].In = Input{}
		if g.P[1].HP != hpBefore {
			hits++
			pushed = g.P[1].X - x
		}
	}
	if hits != 1 || hp-g.P[1].HP != rl.Damage {
		t.Fatalf("hit %d times, lost %d, want one hit of %d", hits, hp-g.P[1].HP, rl.Damage)
	}
	if math.Abs(pushed-rl.Knockback) > 1e-6 || g.P[1].Y != 250 {
		t.Fatalf("pushed %v (y %v), want %v along the roll", pushed, g.P[1].Y, rl.Knockback)
	}
	// the next roll hurts again
	g.P[0].GolRollCD = 0
	g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 300, 250, 700, 250
	hp = g.P[1].HP
	press(g, 0, Input{Skill: true, DX: 1})
	steps(g, int(rl.Duration*tickRate))
	if hp-g.P[1].HP != rl.Damage {
		t.Fatalf("the second roll did %d, want %d", hp-g.P[1].HP, rl.Damage)
	}
}

func TestTheRollKeepsToItsHeightBandAndLeavesAHeldFoeWhereItIs(t *testing.T) {
	cfg := DefaultConfig()
	rl := cfg.Golem.Roll
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y, g.P[1].Z = 700, 250, rl.MaxHeight+10 // above its band
	g.P[1].Held = true
	hp := g.P[1].HP
	press(g, 0, Input{Skill: true, DX: 1})
	steps(g, int(rl.Duration*tickRate))
	if g.P[1].HP != hp || g.P[1].X != 700 {
		t.Fatalf("a foe above the band was hurt or pushed: HP %d x %v", g.P[1].HP, g.P[1].X)
	}
	g = gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 700, 250
	g.P[1].Held = true // inside the band, but something else has hold of it
	hp = g.P[1].HP
	press(g, 0, Input{Skill: true, DX: 1})
	steps(g, int(rl.Duration*tickRate))
	if hp-g.P[1].HP != rl.Damage || g.P[1].X != 700 {
		t.Fatalf("a held foe: lost %d (want %d), x %v (want 700: not pushed)", hp-g.P[1].HP, rl.Damage, g.P[1].X)
	}
}

func TestTheRollBouncesOffTheWalls(t *testing.T) {
	cfg := DefaultConfig()
	g := gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 100, 900
	g.P[0].X, g.P[0].Y = g.court.Length-60, 250
	g.P[0].In = Input{Skill: true, DX: 1}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 6)
	if g.P[0].GolRollX >= 0 || g.P[0].X > g.court.Length || g.P[0].X < g.court.Length-600 {
		t.Fatalf("x %v dir %v,%v: it should be coming back from the right wall", g.P[0].X, g.P[0].GolRollX, g.P[0].GolRollY)
	}
	g = gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].X, g.P[0].Y = 300, 40
	g.P[0].In = Input{Skill: true, DX: 1, DY: -1}
	for n := 0; n < int(cfg.Golem.Roll.Duration*tickRate); n++ {
		g.Step(dt)
		g.P[0].In = Input{}
		if p := g.P[0]; p.X < 0 || p.X > g.court.Length || p.Y < 0 || p.Y > g.court.Width {
			t.Fatalf("left the court at %v,%v", p.X, p.Y)
		}
	}
	if g.P[0].GolRollY < 0 && g.P[0].GolRollT > 0 {
		t.Fatal("still going up after the top wall")
	}
}

func TestAStunOrAFreezeOrAHoldEndsTheRoll(t *testing.T) {
	cfg := DefaultConfig()
	for name, hit := range map[string]func(g *Game){
		"stun":   func(g *Game) { g.stun(&g.P[0], 1) },
		"freeze": func(g *Game) { g.freeze(&g.P[0], 1) },
		"held":   func(g *Game) { g.P[0].Held = true },
	} {
		g := rollAway(cfg, 1, 0)
		g.Step(dt)
		g.P[0].In = Input{}
		steps(g, 5)
		if g.P[0].GolRollT == 0 {
			t.Fatalf("%s: the roll was not running", name)
		}
		hit(g)
		g.Step(dt)
		x := g.P[0].X
		steps(g, 5)
		if g.P[0].GolRollT != 0 || g.P[0].X != x {
			t.Fatalf("%s: roll left %v, moved %v after it", name, g.P[0].GolRollT, g.P[0].X-x)
		}
	}
}

func TestTheRollCoolsDownFromThePressAndNeedsTheGround(t *testing.T) {
	cfg := DefaultConfig()
	rl := cfg.Golem.Roll
	g := rollAway(cfg, 1, 0)
	g.Step(dt)
	if g.P[0].GolRollCD != rl.Cooldown || g.P[0].GolRollT <= 0 {
		t.Fatalf("cooldown %v roll %v after the press, want %v counted from it", g.P[0].GolRollCD, g.P[0].GolRollT, rl.Cooldown)
	}
	steps(g, int(rl.Duration*tickRate)+2) // over
	cd := g.P[0].GolRollCD
	press(g, 0, Input{Skill: true, DX: 1})
	if g.P[0].GolRollT != 0 || g.P[0].GolRollCD > cd {
		t.Fatal("a second roll started during the cooldown")
	}
	g = gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].Z = 20 // in the air (a jump of the Rock Tomb, say)
	press(g, 0, Input{Skill: true, DX: 1})
	if g.P[0].GolRollT != 0 {
		t.Fatal("it rolled in the air")
	}
	g = gol(cfg, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].BoundT = 1 // bound by a vine: no movement skill
	press(g, 0, Input{Skill: true, DX: 1})
	if g.P[0].GolRollT != 0 {
		t.Fatal("it rolled while bound")
	}
}

func TestAnyOtherGolemSkillWaitsWhileItRolls(t *testing.T) {
	g := rollAway(DefaultConfig(), 1, 0)
	g.P[0].In.Rock, g.P[0].In.Slide = true, true
	g.Step(dt)
	g.Step(dt)
	if g.P[0].RockT != 0 || g.P[0].SlideCD != 0 || len(g.Rocks) != 0 {
		t.Fatal("another skill started in the middle of the roll")
	}
}

func TestTheRollReachesTheSnapshotAndReset(t *testing.T) {
	g := rollAway(DefaultConfig(), 0, 1)
	g.Step(dt)
	b, _ := json.Marshal(g.P[0])
	var m map[string]any
	json.Unmarshal(b, &m)
	for _, k := range []string{"gort", "gorx", "gory", "gorcd", "rscd", "rkt", "rkcd"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("snapshot missing %q: %s", k, b)
		}
	}
	if m["gort"].(float64) <= 0 || m["gory"].(float64) <= 0 {
		t.Fatalf("snapshot %s: want the roll's time left and direction", b)
	}
	g.Reset()
	if g.P[0].GolRollT != 0 || g.P[0].GolRollCD != 0 {
		t.Fatal("a roll survived Reset")
	}
}

// ---- config and the character ----

func TestGolemIsPickableAndItsConfigIsValidated(t *testing.T) {
	r := teamRoom()
	if !r.choose(0, golem) {
		t.Fatal("a person could not pick the Golem")
	}
	c := DefaultConfig()
	if c.maxHPOf(golem) != c.Golem.MaxHP || c.walkSpeedOf(golem) != c.Golem.WalkSpeed || c.radiusOf(golem) != c.Golem.Radius {
		t.Fatal("the HP, speed or size of a Golem are not its own")
	}
	if _, ok := c.ultimateOf(golem); ok {
		t.Fatal("the Golem has no ultimate yet")
	}
	for name, mut := range map[string]func(c *Config){
		"roll duration":       func(c *Config) { c.Golem.Roll.Duration = 0 },
		"roll start speed":    func(c *Config) { c.Golem.Roll.StartSpeed = 0 },
		"roll turn rate":      func(c *Config) { c.Golem.Roll.TurnRate = -1 },
		"roll band":           func(c *Config) { c.Golem.Roll.MinHeight, c.Golem.Roll.MaxHeight = 50, 10 },
		"slide duration":      func(c *Config) { c.Golem.RockSlide.Duration = 0 },
		"slide speed":         func(c *Config) { c.Golem.RockSlide.Speed = 0 },
		"slide shard count":   func(c *Config) { c.Golem.RockSlide.ShardCount = -1 },
		"slide band":          func(c *Config) { c.Golem.RockSlide.MinHeight, c.Golem.RockSlide.MaxHeight = 50, 10 },
		"rock duration":       func(c *Config) { c.Golem.RockTomb.Duration = 0 },
		"stone radius":        func(c *Config) { c.Golem.RockTomb.StoneRadius = 0 },
		"stone hp":            func(c *Config) { c.Golem.RockTomb.StoneHP = 0 },
		"stone duration":      func(c *Config) { c.Golem.RockTomb.StoneDuration = 0 },
		"too many stones":     func(c *Config) { c.Golem.RockTomb.Count = 101 },
		"stone band":          func(c *Config) { c.Golem.RockTomb.MaxHeight = -1 },
		"ring radius":         func(c *Config) { c.Golem.RockTomb.RingRadius = -1 },
		"air speed second":    func(c *Config) { c.Golem.RockTomb.AirSpeedSecondHalf = -1 },
		"golem max hp":        func(c *Config) { c.Golem.MaxHP = 0 },
		"golem radius":        func(c *Config) { c.Golem.Radius = 0 },
		"golem walk speed":    func(c *Config) { c.Golem.WalkSpeed = 0 },
		"roll cooldown below": func(c *Config) { c.Golem.Roll.Cooldown = -1 },
	} {
		c := DefaultConfig()
		mut(&c)
		if err := c.validate(); err == nil {
			t.Errorf("%s: a bad value was accepted", name)
		}
	}
	c = DefaultConfig()
	c.Golem.RockSlide.ShardCount = 0 // the blast alone, without shards
	if err := c.validate(); err != nil {
		t.Fatalf("no shards refused: %v", err)
	}
}

func TestTheRealConfigGivesTheGolemItsSkills(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	gl := cfg.Golem
	if gl.MaxHP != 400 || gl.Radius != 27 || !gl.RockTomb.Enabled || gl.Roll.EndSpeed <= gl.Roll.StartSpeed || gl.RockSlide.Duration <= 0 {
		t.Fatalf("golem section %+v", gl)
	}
}

// What a Golem lets out is a foe's body to walk round for every computer character: none of them may choke on it.
func TestEveryComputerCharacterFightsAGolemForAWhileWithoutTrouble(t *testing.T) {
	cfg := DefaultConfig()
	for _, kind := range botKinds {
		g := duel(cfg, kind, golem)
		g.P[1].X, g.P[1].Y = 700, 450
		g.P[0].X, g.P[0].Y = 1100, 450
		b := newBot(kind, 3)
		for tick := 0; tick < 25*tickRate; tick++ {
			g.P[0].In = b.Decide(g, 0)
			g.P[1].In = Input{Skill: tick%90 < 3, Rock: tick%200 < 3, Slide: tick%130 < 3, DX: 1 - 2*(tick/120%2)}
			g.Step(dt)
			for i := range g.P {
				if p := g.P[i]; math.IsNaN(p.X) || math.IsNaN(p.Y) || p.X < 0 || p.X > g.court.Length || p.Y < 0 || p.Y > g.court.Width {
					t.Fatalf("kind %d tick %d: player %d at %v,%v", kind, tick, i, p.X, p.Y)
				}
			}
			if g.Winner() >= 0 {
				break
			}
		}
	}
}
