package main

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

// grassDuel is a duel with one patch of grass, slot 0 standing in the middle of it and slot 1 well outside.
func grassDuel() *Game {
	g := NewGame(DefaultConfig())
	g.Terrain = &Terrain{Grass: []Rect{{X: 100, Y: 100, L: 200, W: 200}}}
	g.P[0].X, g.P[0].Y = 200, 200
	g.P[1].X, g.P[1].Y = 800, 200
	return g
}

func TestGrassHidesFromFoesOnly(t *testing.T) {
	g := grassDuel()
	g.P[0].SeenX = 90
	g.hideInGrass()
	if !g.P[0].Grass || !g.P[0].Unseen || g.P[1].Grass {
		t.Fatalf("in the grass: %+v / %+v", g.P[0].Grass, g.P[0].Unseen)
	}
	if own, hidden := g.viewFor(0); hidden || own[0].X != 200 {
		t.Fatal("its own side must see it")
	}
	seen, hidden := g.viewFor(1)
	if !hidden || !seen[0].Gone || seen[0].X != 90 || seen[0].HP != g.P[0].HP || g.P[0].X != 200 {
		t.Fatalf("the foe must only know where it was last seen: %+v", seen[0])
	}
	g.cfg.Terrain.Grass.SightDistance = 60
	g.P[1].X = 280 // the foe walks into the same patch, but not near enough
	g.hideInGrass()
	if !g.P[0].Unseen || !g.P[1].Unseen {
		t.Fatal("seen across the patch from further than sight_distance")
	}
	g.P[1].X = 250 // near enough
	g.hideInGrass()
	if _, hidden := g.viewFor(1); hidden || g.P[0].SeenX != 200 {
		t.Fatal("a foe in the same patch sees it")
	}
}

func TestGrassHidesNobodyInTheAir(t *testing.T) {
	g := grassDuel()
	g.P[0].Z = 100
	g.hideInGrass()
	if g.P[0].Unseen {
		t.Fatal("hidden while in the air")
	}
}

func TestGrassHidesTheDummy(t *testing.T) {
	g := grassDuel()
	g.P[1].Kind, g.P[1].X = dummy, 200
	g.P[0].X = 800
	g.hideInGrass()
	if !g.P[1].Unseen {
		t.Fatal("the dummy stayed in sight")
	}
}

func TestBeingHitShowsIt(t *testing.T) {
	g := grassDuel()
	g.cfg.Terrain.Grass.HitRevealDuration = 0.5
	hp0 := [maxSlots]int{g.P[0].HP, g.P[1].HP}
	g.P[0].HP -= 10
	g.showTheHit(hp0)
	g.hideInGrass()
	if g.P[0].Unseen {
		t.Fatal("hit and still hidden")
	}
	for range tickRate {
		g.hideInGrass()
	}
	if !g.P[0].Unseen {
		t.Fatal("still shown after hit_reveal_duration")
	}
	g.hpAdj[0] = -10 // lost to the ground or a change of form: nobody's hit
	hp0[0] = g.P[0].HP + 10
	g.showTheHit(hp0)
	if g.P[0].RevealT > 1e-9 {
		t.Fatal("shown without being hit")
	}
}

func TestGrassHidesTheFloaters(t *testing.T) {
	for _, k := range []int{mew, rowlet} {
		g := grassDuel()
		g.P[0].Kind = k
		g.P[0].Z = map[int]float64{mew: g.cfg.Mew.FlyHigh, rowlet: g.cfg.Rowlet.FlyHigh}[k]
		g.hideInGrass()
		if !g.P[0].Unseen {
			t.Fatal("floating at its usual height and still in sight:", k)
		}
		g.P[0].Z = 100
		g.hideInGrass()
		if g.P[0].Unseen {
			t.Fatal("hidden high in the air:", k)
		}
	}
}

func TestStepHidesInGrass(t *testing.T) {
	g := grassDuel()
	g.Step(1.0 / tickRate)
	if !g.P[0].Unseen {
		t.Fatal("Step did not mark it")
	}
}

func TestRoomSendsTheFoeItsOwnSnapshot(t *testing.T) {
	g := grassDuel()
	r := &room{g: g, winner: -1}
	msg := r.step(time.Now())
	if r.views[0] != nil || r.views[1] == nil {
		t.Fatal("only side 1 has something hidden from it")
	}
	for name, c := range map[string]struct {
		data []byte
		x    float64
	}{"common": {msg, 200}, "foe": {r.views[1], g.P[0].SeenX}} {
		var s struct {
			P []Player `json:"p"`
		}
		if err := json.Unmarshal(c.data, &s); err != nil || s.P[0].X != c.x {
			t.Fatalf("%s: x = %v, want %v (%v)", name, s.P[0].X, c.x, err)
		}
	}
}

// A skill used from the grass shows its user for reveal_duration seconds; walking does not.
func TestSkillShowsItsUserForAWhile(t *testing.T) {
	g := grassDuel()
	g.P[0].In = Input{DX: 1, AimX: 1}
	g.Step(1.0 / tickRate)
	if !g.P[0].Unseen {
		t.Fatal("walking showed it")
	}
	g.P[0].In = Input{Skill: true}
	g.Step(1.0 / tickRate)
	g.P[0].In = Input{}
	shown := 0
	for ; shown < 3*tickRate && !g.P[0].Unseen; shown++ {
		g.P[0].X, g.P[0].Y = 200, 200 // the skill may have carried it off
		g.Step(1.0 / tickRate)
	}
	if want := int(g.cfg.Terrain.Grass.RevealDuration * tickRate); shown != want {
		t.Fatalf("shown for %d ticks, want %d", shown, want)
	}
}

// config.json lays grass, mirrored, on both courts. Which kinds of round have it is the file's to choose, so only the kinds that do are counted.
func TestConfiguredCourtsGetGrass(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	var mix []TerrainMix
	for _, m := range cfg.Terrain.Mix {
		if m.Grass {
			mix = append(mix, m)
		}
	}
	if len(mix) == 0 {
		t.Skip("config.json lays no grass in any kind of round")
	}
	cfg.Terrain.Mix = mix
	for _, mode := range []string{modeWeb, modeMobile} {
		with := 0
		for range 200 {
			g := NewGameFor(cfg, mode)
			if n := len(g.Terrain.Grass); n == 2 && g.mirror(g.Terrain.Grass[0]) == g.Terrain.Grass[1] {
				with++
			}
		}
		t.Logf("%s: %d/200 rounds have grass", mode, with)
		if with < 150 {
			t.Errorf("%s: grass in only %d/200 rounds", mode, with)
		}
	}
}

func TestAimedSkillsAtAFoeInTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(vulpix, pichu)
	g.P[1].Unseen = true
	x, y := g.P[0].X, g.P[0].Y
	g.stepVulpix(0, Input{Storm: true}, 1.0/tickRate)
	if g.P[0].StormCD != 0 {
		t.Fatal("a tap with nobody in sight cast the storm")
	}
	g.stepVulpix(0, Input{Storm: true, CastY: 1}, 1.0/tickRate)
	if g.P[0].StormCD == 0 || g.P[0].StormX != x || g.P[0].StormY <= y {
		t.Fatal("the storm must go the dragged way:", g.P[0].StormX, g.P[0].StormY)
	}
	g.P[1].Unseen = false // it shows itself: the storm turns to chase it
	at := dist(&Player{X: g.P[0].StormX, Y: g.P[0].StormY}, &g.P[1])
	g.stepVulpix(0, Input{}, 1.0/tickRate)
	if dist(&Player{X: g.P[0].StormX, Y: g.P[0].StormY}, &g.P[1]) >= at {
		t.Fatal("the storm did not turn to the foe in sight")
	}
}

func TestTornadoRunsOnUntilTheFoeShows(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(rowlet, pichu)
	g.P[1].Unseen = true
	x, y := g.P[0].X, g.P[0].Y
	g.Balls = []Ball{{K: ballTornado, Owner: 0, HP: 10, Left: 500, Life: 5, DY: 1, X: x, Y: y}}
	g.stepBalls(1.0 / tickRate)
	if g.Balls[0].X != x || g.Balls[0].Y <= y {
		t.Fatal("it must run the way it was sent:", g.Balls[0].X, g.Balls[0].Y)
	}
}

func TestSpraysMustBeAimedByHandAtAFoeInTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(charizard, magikarp)
	g.P[0].Unseen, g.P[1].Unseen = true, true
	g.stepCharizard(0, Input{Fire: true}, 1.0/tickRate)
	g.stepBubbleBeam(1, Input{Fire: true}, 1.0/tickRate)
	if g.P[0].BreathCD != 0 || g.P[1].BubbleCD != 0 {
		t.Fatal("a tap with nobody in sight cast a spray")
	}
	g.stepCharizard(0, Input{Fire: true, CastY: 1}, 1.0/tickRate)
	g.stepBubbleBeam(1, Input{Fire: true, CastY: -1}, 1.0/tickRate)
	if g.P[0].SprayDY != 1 || g.P[1].SprayDY != -1 {
		t.Fatal("the dragged way:", g.P[0].SprayDY, g.P[1].SprayDY)
	}
}

func TestTheFishAreFasterOverWater(t *testing.T) {
	g := grassDuel()
	g.Terrain = &Terrain{Water: []Rect{{X: 100, Y: 100, L: 200, W: 200}}}
	for kind, want := range map[int]float64{magikarp: 1.8, gyarados: 1.5} {
		g.P[0].Kind, g.P[0].Z = kind, 100
		if got := g.waterFactor(0); got != want {
			t.Fatal(kind, got)
		}
	}
}

func TestSpotSkillsAtAFoeInTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.SetKinds(golem, vulpix)
	g.P[0].Unseen, g.P[1].Unseen = true, true
	g.stepGolem(0, Input{Slide: true}, 1.0/tickRate)
	u := g.cfg.Vulpix.Ultimate
	g.P[1].Charge = u.Max
	g.stepGlaciateCast(1, Input{Ult: true}, u, 1.0/tickRate)
	if g.P[0].SlideCD != 0 || g.P[1].Charge != u.Max {
		t.Fatal("a tap with nobody in sight cast a spot skill")
	}
	x, y := g.P[1].X, g.P[1].Y
	g.stepGlaciateCast(1, Input{Ult: true, CastY: 0.5}, u, 1.0/tickRate)
	g.startGlaciate(1)
	c := g.Casts[len(g.Casts)-1]
	if c.X != x || math.Abs(c.Y-g.clampY(y+0.5*g.cfg.Vulpix.Glaciate.Distance)) > 1e-6 {
		t.Fatal("the area is not on the dragged spot:", c.X, c.Y)
	}
	g.stepGolem(0, Input{Slide: true, CastY: 0.3}, 1.0/tickRate)
	g.throwRock(0)
	rs := g.cfg.Golem.RockSlide
	if r := g.Rocks[len(g.Rocks)-1]; r.TX != g.P[0].X || math.Abs(r.TY-g.clampY(g.P[0].Y+0.3*rs.Speed*rs.Duration)) > 1e-6 {
		t.Fatal("the boulder is not headed for the spot:", r.TX, r.TY)
	}
}

func TestBeamTailAndWhirlpoolAimedByHand(t *testing.T) {
	g := gya(DefaultConfig(), snorlax)
	g.P[1].Unseen = true
	u := g.cfg.Gyarados.Ultimate
	g.P[0].Charge = u.Max
	press(g, 0, Input{Beam: true, Tail: true, Ult: true})
	if p := g.P[0]; p.BeamCD != 0 || p.TailCD != 0 || p.Charge != u.Max {
		t.Fatal("a tap with nobody in sight cast:", p.BeamCD, p.TailCD, p.Charge)
	}
	g.stepWhirlCast(0, Input{Ult: true, CastY: 0.5}, u, 1.0/tickRate)
	g.openWhirl(0)
	w := g.Whirls[0]
	if w.X != g.P[0].X || math.Abs(w.Y-g.clampY(g.P[0].Y+0.5*g.cfg.Gyarados.Whirlpool.Distance)) > 1e-6 {
		t.Fatal("the whirlpool is not on the dragged spot:", w.X, w.Y)
	}
	g = gya(DefaultConfig(), snorlax)
	press(g, 0, Input{Beam: true, CastY: -1})
	if p := g.P[0]; p.BeamX != 0 || p.BeamY != -1 || p.BeamCD == 0 {
		t.Fatal("the beam did not go the way dragged:", p.BeamX, p.BeamY)
	}
}

func TestSkillsAtAHiddenFoeNeedAnAimOrGoWithTheStick(t *testing.T) {
	g := duel(DefaultConfig(), pichu, snorlax)
	g.P[1].Unseen = true
	press(g, 0, Input{Ball: true})
	if p := g.P[0]; p.BallT != 0 || p.BallCD != 0 {
		t.Fatal("cast with no aim at a hidden foe:", p.BallT, p.BallCD)
	}
	// The Volt Tackle needs no aim chosen by hand, like Pikachu's Iron Tail: with nobody in sight a plain
	// press dashes along the walking (left) stick, and dragging the button (CastX/CastY) does not turn it.
	g.P[1].Unseen = true
	press(g, 0, Input{Skill: true, DX: -1, CastX: 1})
	if p := g.P[0]; p.DashT == 0 || p.DashX != -1 || p.DashY != 0 {
		t.Fatal("the Volt Tackle at a hidden foe should go along the left stick, not the drag:", p.DashT, p.DashX, p.DashY)
	}
	for _, c := range [][2]int{{chikorita, 0}, {gengar, 1}} {
		g = duel(DefaultConfig(), c[0], snorlax)
		g.P[1].Unseen = true
		press(g, 0, Input{Vine: c[1] == 0, SBall: c[1] == 1})
		if p := g.P[0]; p.VineCD != 0 || p.SBallCD != 0 {
			t.Fatal("cast with no aim at a hidden foe:", c[0])
		}
	}
	g = duel(DefaultConfig(), jigglypuff, snorlax)
	g.P[1].Unseen, g.P[0].AimX, g.P[0].AimY = true, 0, -1
	if x, y := g.seenOrStick(0, Input{}); x != 0 || y != -1 {
		t.Fatal("a blow at a hidden foe should go with the stick:", x, y)
	}
	g = gya(DefaultConfig(), snorlax)
	g.P[0].FX, g.P[0].FY = 0, 1
	if x, y := g.surfDir(0, Input{}); x != 0 || y != 1 {
		t.Fatal("the Surf turned to the foe on its own:", x, y)
	}
}

func TestAshAndMachampDoNotPlayOnTheGrassField(t *testing.T) {
	cfg := DefaultConfig()
	r := &room{g: NewGame(cfg)}
	r.pick = [2]int{ash, -1}
	r.bot[1], r.pick[1] = newBot(machamp, 1), machamp
	r.c[0] = &client{}
	r.pick[1] = -1 // nothing on yet
	r.setScene(sceneGrass)
	if r.pick[0] != -1 || r.g.bans(r.bot[1].kind) || r.pick[1] != r.bot[1].kind {
		t.Fatal("still held on the grass:", r.pick, r.bot[1].kind)
	}
	if r.canPick(ash) || r.canPick(machamp) || !r.canPick(pichu) {
		t.Fatal("canPick on the grass field")
	}
	for n := 0; n < 200; n++ {
		if r.g.bans(r.g.botKind()) {
			t.Fatal("a computer drew a character the ground rules out")
		}
	}
	r.setScene("")
	if !r.canPick(ash) {
		t.Fatal("Ash stays out of the usual ground")
	}
}

func TestBigSkillsAreSpottedByHandOnAHiddenFoe(t *testing.T) {
	for _, kind := range []int{chikorita, rowlet, mew} {
		g := duel(DefaultConfig(), kind, snorlax)
		u, _ := g.cfg.ultimateOf(kind)
		g.P[0].Charge = u.Max
		g.P[1].Unseen = true
		press(g, 0, Input{Ult: true})
		if g.P[0].Charge != u.Max {
			t.Fatal("cast with no aim at a hidden foe:", kind)
		}
		g.P[1].Unseen = true
		press(g, 0, Input{Ult: true, CastY: 0.5})
		if p := g.P[0]; p.Charge != 0 || !p.UltSpotted || math.Abs(p.UltSpotY-g.clampY(p.Y+0.5*700)) > 1 {
			t.Fatal("not placed where dragged:", kind, p.Charge, p.UltSpotted, p.UltSpotY, p.Y)
		}
	}
}

func TestTheFieldsAreRoundedOffWhereTheArmsCross(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Scene = sceneGrass
	g := NewGame(cfg)
	g.layGrassField()
	tr := g.Terrain
	v, h := tr.Water[0], tr.Water[1]
	// just inside the sharp corner of the top left field: water now; further along its edges: still grass
	x, y := v.X-5, h.Y-5
	if !tr.wet(x, y) || g.grassAt(x, y) >= 0 {
		t.Fatalf("the corner: wet %v, grass %d", tr.wet(x, y), g.grassAt(x, y))
	}
	for _, p := range [][2]float64{{v.X - tr.Round - 5, h.Y - 5}, {v.X - 5, h.Y - tr.Round - 5}, {v.X - 40, h.Y - 40}} {
		if tr.wet(p[0], p[1]) || g.grassAt(p[0], p[1]) < 0 {
			t.Fatalf("at %v: wet %v, grass %d", p, tr.wet(p[0], p[1]), g.grassAt(p[0], p[1]))
		}
	}
}

func TestOneRiverSplitsTheGrassInTwoAsTheScreenShowsIt(t *testing.T) {
	for _, mode := range []string{modeWeb, "mobile"} {
		for _, scene := range []string{sceneGrass2, sceneGrass3} {
			g := NewGameFor(DefaultConfig(), mode)
			g.setScene(scene)
			g.Reset()
			tr := g.Terrain
			if len(tr.Water) != 1 || len(tr.Grass) != 2 || tr.Round != 0 {
				t.Fatalf("%s %s: %+v", mode, scene, tr)
			}
			// level on the screen is along the court's length on a web page, and across it on a phone
			alongLength := tr.Water[0].L == g.court.Length
			if want := (scene == sceneGrass2) == (mode == modeWeb); alongLength != want {
				t.Fatalf("%s %s: the river runs along the length: %v", mode, scene, alongLength)
			}
			a, b := g.grassAt(g.P[0].X, g.P[0].Y), g.grassAt(g.P[1].X, g.P[1].Y)
			if a < 0 || b < 0 || a == b {
				t.Fatalf("%s %s: the sides start in fields %d and %d", mode, scene, a, b)
			}
			if !g.bans(ash) {
				t.Fatalf("%s: Ash is not ruled out", scene)
			}
		}
	}
}
