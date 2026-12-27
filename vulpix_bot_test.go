package main

import (
	"fmt"
	"math"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/websocket"
)

// vulpixDuel is Vulpix (slot 0, at 700,250) against a Snorlax that does not walk off (slot 1, at 700+d,250), the skills ready.
func vulpixDuel(d float64) *Game {
	g := duel(DefaultConfig(), vulpix, snorlax)
	g.P[0].X, g.P[1].X = 700, 700+d
	g.P[1].JumpCD = 99
	return g
}

func TestTheVulpixBotOpensWithTheIceStormOnAnOpponentWithinItsReach(t *testing.T) {
	g := vulpixDuel(300)
	in, ok := firstAct(newBot(vulpix, 1), g, 0, 200)
	if !ok || !in.Storm || in.Skill || in.Freeze {
		t.Fatalf("decision %+v (pressed %v), want the Ice Storm", in, ok)
	}
}

func TestTheVulpixBotRidesTheIcebergAtAnOpponentThatIsFarAndWallsOneThatIsNear(t *testing.T) {
	g := vulpixDuel(600)
	g.P[0].StormCD = 99
	g.P[1].PunchCD = 99 // the Ice Punch is on cooldown, so riding in is safe
	in, ok := firstAct(newBot(vulpix, 2), g, 0, 400)
	if !ok || !in.Skill || in.DX != 1 {
		t.Fatalf("decision %+v (pressed %v), want a ride at the opponent (+x)", in, ok)
	}
	g = vulpixDuel(250)
	g.P[0].StormCD, g.P[0].FrostCD = 99, 99
	g.P[1].PunchCD = 99 // on cooldown: close enough to wall it in
	in, ok = firstAct(newBot(vulpix, 3), g, 0, 600)
	if !ok || !in.Freeze || in.AimX <= 0 {
		t.Fatalf("decision %+v (pressed %v), want the Freeze Beam aimed at the opponent", in, ok)
	}
}

func TestTheVulpixBotSteersTheRideAndTheBeamAtTheOpponentAndPressesNothingMeanwhile(t *testing.T) {
	g := vulpixDuel(400)
	g.P[1].PunchCD = 99 // on cooldown: the ride goes at the opponent
	g.P[0].FrostT = 2   // riding
	b := newBot(vulpix, 4)
	for i := 0; i < 12; i++ {
		in := b.Decide(g, 0)
		if hasAct(in) || (in.DX == 0 && i >= 4) {
			t.Fatalf("riding: %+v, want the stick at the opponent and no key", in)
		}
	}
	g = vulpixDuel(400)
	g.P[0].FBeamT = 3 // the beam is out
	b = newBot(vulpix, 5)
	for i := 0; i < 12; i++ {
		in := b.Decide(g, 0)
		if hasAct(in) || (in.DX != 1 && i >= 4) {
			t.Fatalf("beam out: %+v, want the stick toward the opponent and no key", in)
		}
	}
}

func TestAVulpixBotFightsAndLandsBlowsOnAnOpponentThatStandsStillWithKeysOfItsOwnOnly(t *testing.T) {
	for seed := uint64(1); seed <= 3; seed++ {
		g := vulpixDuel(500)
		b := newBot(vulpix, seed)
		for range 30 * 30 {
			in := b.Decide(g, 0)
			if in.Thunder || in.Beam || in.Ball || in.Punch || in.Razor || in.Vine || in.Comet || in.Rock || in.Mega || in.Kick || in.Toss || in.GFire || in.SBall || in.Fire {
				t.Fatalf("Vulpix's bot pressed a key that is not its: %+v", in)
			}
			g.P[0].In = in
			g.Step(dt)
		}
		if g.P[1].HP >= g.maxHP(1) {
			t.Fatalf("seed %d: the bot did no harm in 30 seconds", seed)
		}
	}
}

func TestAGengarBotAndAVulpixBotFightItOutWithTheLiveNumbersEachUsingItsSkills(t *testing.T) {
	cfg := liveConfig(t)
	for seed := uint64(1); seed <= 3; seed++ {
		g := duel(cfg, gengar, vulpix)
		g.P[0].HP, g.P[1].HP = g.maxHP(0), g.maxHP(1)
		bots := [2]*Bot{newBot(gengar, seed), newBot(vulpix, seed+10)}
		var keys [2]int
		for range 60 * 30 {
			for me := range bots {
				in := bots[me].Decide(g, me)
				if hasAct(in) || in.Storm || in.Freeze {
					keys[me]++
				}
				g.P[me].In = in
			}
			g.Step(dt)
			if g.P[0].HP <= 0 || g.P[1].HP <= 0 {
				break
			}
		}
		if keys[0] == 0 || keys[1] == 0 {
			t.Fatalf("seed %d: skills pressed gengar %d vulpix %d, want both to fight", seed, keys[0], keys[1])
		}
		if g.P[0].HP == g.maxHP(0) && g.P[1].HP == g.maxHP(1) {
			t.Fatalf("seed %d: nobody was hurt in a minute", seed)
		}
	}
}

func TestAPersonCanPlayGengarOrVulpixAgainstTheComputerPlayingTheOther(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()
	for _, c := range []struct{ me, bot int }{{gengar, vulpix}, {vulpix, gengar}} {
		conn := dialPlay(t, srv, "computer")
		next(t, conn, "hi")
		if err := conn.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf(`{"bot":%d}`, c.bot))); err != nil {
			t.Fatal(err)
		}
		pick(t, conn, c.me)
		for {
			ps := next(t, conn, "s")["p"].([]any)
			if int(ps[0].(map[string]any)["k"].(float64)) == c.me && int(ps[1].(map[string]any)["k"].(float64)) == c.bot {
				break
			}
		}
		conn.Close()
	}
}

// Against a foe whose close-range punish is ready (Snorlax's Ice Punch, Charizard's Seismic Toss) the Vulpix bot
// keeps its distance: inside that reach it rides the iceberg away, and from far off it never rides in. Only while
// the punish is on cooldown does it ride at the foe.
func TestTheVulpixBotKeepsAwayFromAReadyClosePunishAndRidesInOnCooldown(t *testing.T) {
	for _, tc := range []struct {
		name string
		foe  int
		cd   func(g *Game)
	}{
		{"snorlax ice punch", snorlax, func(g *Game) { g.P[1].PunchCD = 99 }},
		{"charizard seismic toss", charizard, func(g *Game) { g.P[1].TossCD = 99 }},
	} {
		scene := func(d float64) *Game {
			g := duel(DefaultConfig(), vulpix, tc.foe)
			g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 700, 250, 700+d, 250
			g.P[0].StormCD = 99 // the iceberg is the decision under test
			return g
		}
		// Inside the punish's reach with it ready: ride the iceberg away (-x), not in.
		in, ok := firstAct(newBot(vulpix, 11), scene(300), 0, 200)
		if !ok || !in.Skill || in.DX != -1 {
			t.Fatalf("%s ready and close: decision %+v (pressed %v), want the iceberg ridden away (-x)", tc.name, in, ok)
		}
		// Far off with it ready: never ride in, however long it decides.
		b, g := newBot(vulpix, 12), scene(600)
		for i := 0; i < 400; i++ {
			if in := b.Decide(g, 0); in.Skill && in.DX > 0 {
				t.Fatalf("%s ready and far: decision %+v, want no ride at the foe", tc.name, in)
			}
		}
		// The punish on cooldown: ride at the foe as before.
		g = scene(600)
		tc.cd(g)
		in, ok = firstAct(newBot(vulpix, 13), g, 0, 400)
		if !ok || !in.Skill || in.DX != 1 {
			t.Fatalf("%s on cooldown: decision %+v (pressed %v), want a ride at the foe (+x)", tc.name, in, ok)
		}
	}
}

// From bot_prepare_percent (95%) of Glaciate's charge the Vulpix bot prepares the ultimate with the Freeze Beam
// instead of casting it at a foe free to walk out: at 96% it walls the foe in, at 100% with no pillars round the
// foe it still does not cast, and once its pillars box the foe in it casts.
func TestTheVulpixBotWallsTheFoeInBeforeGlaciate(t *testing.T) {
	scene := func(charge float64) *Game {
		g := vulpixDuel(300)
		g.P[1].PunchCD = 99 // no close punish to keep away from
		g.P[0].StormCD, g.P[0].FrostCD = 99, 99
		g.P[0].Charge = charge
		return g
	}
	in, ok := firstAct(newBot(vulpix, 21), scene(96), 0, 200)
	if !ok || !in.Freeze || in.Ult {
		t.Fatalf("96%% charged: decision %+v (pressed %v), want the Freeze Beam to wall the foe in", in, ok)
	}
	b, g := newBot(vulpix, 22), scene(100)
	g.P[0].FBeamCD = 99 // the beam is spent and nothing boxes the foe in: hold the ultimate
	for i := 0; i < 400; i++ {
		if in := b.Decide(g, 0); in.Ult {
			t.Fatalf("100%% charged, foe not boxed in: decision %+v, want no Glaciate yet", in)
		}
	}
	g = scene(100)
	ring := botRingRadius(g, g.bodyRadius(&g.P[1]))
	for k := 0; k < 8; k++ { // its own pillars all round the foe
		a := float64(k) * math.Pi / 4
		g.Balls = append(g.Balls, Ball{K: ballPillar, Owner: 0, X: g.P[1].X + ring*math.Cos(a), Y: g.P[1].Y + ring*math.Sin(a), HP: 10, Life: 10})
	}
	in, ok = firstAct(newBot(vulpix, 23), g, 0, 200)
	if !ok || !in.Ult {
		t.Fatalf("100%% charged, foe boxed in: decision %+v (pressed %v), want Glaciate", in, ok)
	}
}

// Preparing Glaciate, one cast of the Freeze Beam walls the foe in twice: a ring of pillars and another outside it.
func TestTheVulpixBotWallsTheFoeInWithTwoRings(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	g := duel(cfg, vulpix, snorlax)
	g.P[0].X, g.P[0].Y = g.court.Length/2-150, g.court.Width/2
	g.P[1].X, g.P[1].Y = g.court.Length/2+150, g.court.Width/2
	g.P[0].StormCD, g.P[0].FrostCD, g.P[0].Charge = 99, 99, cfg.Vulpix.Ultimate.Max*0.96
	b, fr := newBot(vulpix, 7), g.bodyRadius(&g.P[1])
	for i := range int(cfg.Vulpix.FreezeBeam.ControlDuration*tickRate) + 2*tickRate {
		g.P[0].In = b.Decide(g, 0)
		if i > 0 && g.P[0].FBeamT == 0 && g.P[0].FBeamCD > 0 {
			break
		}
		g.P[1].X, g.P[1].Y, g.P[1].HP = g.court.Length/2+150, g.court.Width/2, 100 // held still, to look at the wall
		g.Step(1.0 / tickRate)
	}
	for name, r := range map[string]float64{"inner": botRingRadius(g, fr), "outer": botOuterRingRadius(g, fr)} {
		var shut [8]bool
		for _, o := range ballsOf(g, ballPillar) {
			if dx, dy := o.X-g.P[1].X, o.Y-g.P[1].Y; math.Abs(math.Hypot(dx, dy)-r) < cfg.Vulpix.FreezeBeam.PillarRadius {
				shut[int(math.Round(math.Atan2(dy, dx)/(math.Pi/4)))&7] = true
			}
		}
		n := 0
		for _, v := range shut {
			if v {
				n++
			}
		}
		if n < 8 {
			t.Errorf("%s ring: %d of 8 ways shut (%v)", name, n, shut)
		}
	}
}

// Against Jigglypuff the Vulpix bot always keeps its distance, whatever Jigglypuff has on cooldown: inside the
// roll-and-kick reach it rides the iceberg away, and from far off it never rides in.
func TestTheVulpixBotAlwaysKeepsItsDistanceFromJigglypuff(t *testing.T) {
	scene := func(d float64) *Game {
		g := duel(DefaultConfig(), vulpix, jigglypuff)
		g.P[0].X, g.P[0].Y, g.P[1].X, g.P[1].Y = 700, 250, 700+d, 250
		g.P[0].StormCD = 99
		g.P[1].SlapCD, g.P[1].RollCD, g.P[1].JumpSkillCD = 99, 99, 99 // everything on cooldown: still keep away
		return g
	}
	in, ok := firstAct(newBot(vulpix, 31), scene(300), 0, 200)
	if !ok || !in.Skill || in.DX != -1 {
		t.Fatalf("jigglypuff close: decision %+v (pressed %v), want the iceberg ridden away (-x)", in, ok)
	}
	b, g := newBot(vulpix, 32), scene(600)
	for i := 0; i < 400; i++ {
		if in := b.Decide(g, 0); in.Skill && in.DX > 0 {
			t.Fatalf("jigglypuff far: decision %+v, want no ride at the foe", in)
		}
	}
}
