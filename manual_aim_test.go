package main

import (
	"math"
	"testing"
)

// ---- 禁用自動攻擊 (Config.ManualAim): a person's aimed skills have to be dragged out by hand ----

// manualDuel is duel with the box on for slot 0 (a person; slot 1 stands still at 900,250).
func manualDuel(a, b int) *Game {
	g := duel(DefaultConfig(), a, b)
	g.setManualAim(true)
	return g
}

func TestManualAimTapCastsNothingDragCasts(t *testing.T) {
	// A skills: a tap (no CastX/CastY) casts nothing even with the foe in sight; a drag casts that way.
	cases := []struct {
		name string
		kind int
		in   Input // the tap; the drag adds CastX/CastY straight up
		on   func(g *Game) bool
	}{
		{"electro ball", pichu, Input{Ball: true}, func(g *Game) bool { return g.P[0].BallT > 0 }},
		{"hyper beam", snorlax, Input{Beam: true}, func(g *Game) bool { return g.P[0].BeamT > 0 || g.P[0].SweepT > 0 }},
		{"fire breath", charizard, Input{Fire: true}, func(g *Game) bool { return g.P[0].BreathT > 0 }},
		{"razor leaf", chikorita, Input{Razor: true}, func(g *Game) bool { return len(g.Balls) > 0 }},
		{"vine whip", chikorita, Input{Vine: true}, func(g *Game) bool { return g.P[0].VineChargeT > 0 || g.P[0].VineT > 0 }},
		{"bubble beam", magikarp, Input{Fire: true}, func(g *Game) bool { return g.P[0].BubbleT > 0 }},
		{"shadow ball", gengar, Input{SBall: true}, func(g *Game) bool { return g.P[0].SBallT > 0 }},
		{"water shuriken", greninja, Input{Star: true}, func(g *Game) bool { return len(g.Balls) > 0 }},
		{"rock slide", golem, Input{Slide: true}, func(g *Game) bool { return g.P[0].SlideChargeT > 0 || len(g.Rocks) > 0 }},
		{"pounce", eevee, Input{Pounce: true}, func(g *Game) bool { return g.P[0].PoChargeT > 0 || g.P[0].PoLeft > 0 }},
		{"photon geyser", mew, Input{Photon: true}, func(g *Game) bool { return g.P[0].PhT > 0 || len(g.Balls) > 0 }},
		{"zen headbutt", mew, Input{Headbutt: true}, func(g *Game) bool { return g.P[0].ZenPhase != 0 }},
		{"arrows", rowlet, Input{Arrow: true}, func(g *Game) bool { return g.P[0].ArrowT > 0 }},
		{"ice storm", vulpix, Input{Storm: true}, func(g *Game) bool { return g.P[0].StormLeft > 0 }},
		{"tornado", rowlet, Input{Twister: true}, func(g *Game) bool { return g.P[0].TwistT > 0 }},
		{"thunder", pichu, Input{Thunder: true}, func(g *Game) bool { return g.P[0].ThunderLeft > 0 }},
	}
	for _, c := range cases {
		g := manualDuel(c.kind, snorlax)
		press(g, 0, c.in)
		if c.on(g) {
			t.Errorf("%s: a tap cast it under 禁用自動攻擊", c.name)
		}
		g = manualDuel(c.kind, snorlax)
		in := c.in
		in.CastY = -1 // dragged straight up, away from the foe
		press(g, 0, in)
		if !c.on(g) {
			t.Errorf("%s: a drag did not cast it under 禁用自動攻擊", c.name)
		}
	}
	// Gyarados's beam and tail whip, and the Gigantamax Charizard's meteor shower.
	g := manualDuel(magikarp, snorlax)
	g.P[0].Kind = gyarados
	press(g, 0, Input{Beam: true})
	if g.P[0].BeamT > 0 {
		t.Error("gyarados beam: a tap cast it")
	}
	press(g, 0, Input{Tail: true})
	if g.P[0].TailT > 0 {
		t.Error("tail whip: a tap cast it")
	}
	press(g, 0, Input{Tail: true, CastY: -1})
	if g.P[0].TailT == 0 || g.P[0].TailY != -1 {
		t.Errorf("tail whip dragged up: TailT %v way %v,%v", g.P[0].TailT, g.P[0].TailX, g.P[0].TailY)
	}
	g = manualDuel(charizard, snorlax)
	g.P[0].GmaxT = 100
	press(g, 0, Input{Toss: true})
	if g.P[0].MetT > 0 || len(g.Showers) > 0 {
		t.Error("meteor shower: a tap cast it")
	}
	press(g, 0, Input{Toss: true, CastY: -1})
	if g.P[0].MetT == 0 && len(g.Showers) == 0 {
		t.Error("meteor shower: a drag did not cast it")
	}
}

func TestManualAimUltimateTapKeepsTheCharge(t *testing.T) {
	// The spot ultimates (A and B alike): a tap casts nothing and the charge stays; a drag casts.
	cases := []struct {
		name string
		kind int
	}{
		{"glaciate", vulpix}, {"giant vines", chikorita}, {"brave bird", rowlet},
		{"giant shuriken", greninja}, {"psystrike", mew},
	}
	for _, c := range cases {
		g := manualDuel(c.kind, snorlax)
		u, _ := g.cfg.ultimateOf(c.kind)
		g.P[0].Charge = u.Max
		press(g, 0, Input{Ult: true})
		if g.P[0].Charge < u.Max || g.P[0].UltT > 0 {
			t.Errorf("%s: a tap cast it (charge %v, ult %v)", c.name, g.P[0].Charge, g.P[0].UltT)
		}
		press(g, 0, Input{Ult: true, CastX: 0.5})
		if g.P[0].Charge >= u.Max {
			t.Errorf("%s: a drag did not cast it", c.name)
		}
	}
	// The Rain Whirlpool (Gyarados) and the Inferno (Gigantamax Charizard's main button).
	g := manualDuel(magikarp, snorlax)
	g.P[0].Kind = gyarados
	u, _ := g.cfg.ultimateOf(gyarados)
	g.P[0].Charge = u.Max
	press(g, 0, Input{Ult: true})
	if g.P[0].Charge < u.Max {
		t.Error("whirlpool: a tap cast it")
	}
	press(g, 0, Input{Ult: true, CastX: 0.5})
	if g.P[0].Charge >= u.Max {
		t.Error("whirlpool: a drag did not cast it")
	}
	g = manualDuel(charizard, snorlax)
	g.P[0].GmaxT = 100
	press(g, 0, Input{Skill: true})
	if g.P[0].InfT > 0 {
		t.Error("inferno: a tap cast it")
	}
	press(g, 0, Input{Skill: true, CastX: 0.5})
	if g.P[0].InfT == 0 {
		t.Error("inferno: a drag did not cast it")
	}
	// The Swift Stars (Gigantamax Eevee's J).
	g = manualDuel(eevee, snorlax)
	g.P[0].GmaxT = 100
	press(g, 0, Input{Pounce: true})
	if len(g.Stars) > 0 {
		t.Error("swift stars: a tap cast them")
	}
	press(g, 0, Input{Pounce: true, CastX: 0.5})
	if len(g.Stars) == 0 {
		t.Error("swift stars: a drag did not cast them")
	}
}

func TestManualAimDraggedSpotThenHunts(t *testing.T) {
	// B: Thunder's shadow starts on the spot dragged out, then follows the foe.
	g := manualDuel(pichu, snorlax)
	press(g, 0, Input{Thunder: true, CastY: -1}) // a spot straight up from Pichu
	p := &g.P[0]
	if p.ThunderFixed {
		t.Fatal("thunder dragged out under 禁用自動攻擊 is fixed; it should hunt from the spot")
	}
	x0, y0 := p.ShadowX, p.ShadowY
	steps(g, 10)
	if math.Hypot(p.ShadowX-x0, p.ShadowY-y0) < 1 || p.ShadowX <= x0 {
		t.Errorf("thunder shadow stayed at %v,%v (from %v,%v); it should chase the foe at 900,250", p.ShadowX, p.ShadowY, x0, y0)
	}
	// B: Brave Bird dives from the spot dragged out but homes on the foe on the way down.
	g = manualDuel(rowlet, snorlax)
	u, _ := g.cfg.ultimateOf(rowlet)
	g.P[0].Charge = u.Max
	press(g, 0, Input{Ult: true, CastY: -1})
	for n := 0; n < 10*tickRate && !g.P[0].BirdDive; n++ {
		g.Step(dt)
	}
	if !g.P[0].BirdDive {
		t.Fatal("brave bird never dived")
	}
	steps(g, 5)
	if g.P[0].BirdTX < 800 { // homing on the foe at 900,250, not the spot above Rowlet
		t.Errorf("brave bird aims at %v,%v, want it homing on the foe", g.P[0].BirdTX, g.P[0].BirdTY)
	}
	// B: the giant vine head starts toward the spot dragged out, then runs at the foe.
	g = manualDuel(chikorita, snorlax)
	u, _ = g.cfg.ultimateOf(chikorita)
	g.P[0].Charge = u.Max
	press(g, 0, Input{Ult: true, CastY: -1})
	var head *Ball
	for n := 0; n < 10*tickRate && head == nil; n++ {
		g.Step(dt)
		for i := range g.Balls {
			if g.Balls[i].K == ballGiantHead {
				head = &g.Balls[i]
			}
		}
	}
	if head == nil {
		t.Fatal("no giant vine head")
	}
	steps(g, 30)
	if head.DX < 0.5 {
		t.Errorf("giant vine head runs %v,%v, want it chasing the foe to the right", head.DX, head.DY)
	}
}

func TestManualAimPlainPressGoesAlongTheStick(t *testing.T) {
	// C: with the foe to the right and the walking stick last pointing up, the blow goes up.
	up := func(g *Game) { g.P[0].AimX, g.P[0].AimY = 0, -1 }
	g := manualDuel(pichu, snorlax)
	up(g)
	press(g, 0, Input{Skill: true}) // Volt Tackle, no stick held
	if g.P[0].DashY > -0.99 {
		t.Errorf("volt tackle goes %v,%v, want up along the stick's last direction", g.P[0].DashX, g.P[0].DashY)
	}
	g = manualDuel(jigglypuff, snorlax)
	up(g)
	press(g, 0, Input{Skill: true}) // a slap
	if g.P[0].SlapY > -0.99 {
		t.Errorf("slap goes %v,%v, want up", g.P[0].SlapX, g.P[0].SlapY)
	}
	g = manualDuel(pikachu, snorlax)
	up(g)
	press(g, 0, Input{Skill: true}) // a tail cut
	if g.P[0].TcY > -0.99 {
		t.Errorf("tail cut goes %v,%v, want up", g.P[0].TcX, g.P[0].TcY)
	}
	g = manualDuel(eevee, snorlax)
	up(g)
	if ux, uy := g.eeveeAim(0); ux != 0 || uy != -1 {
		t.Errorf("eeveeAim = %v,%v, want up (quick attack, ram and the hug)", ux, uy)
	}
	g = manualDuel(rowlet, snorlax)
	up(g)
	g.throwSlash(0) // an air slash of the Tailwind
	if b := g.Balls[len(g.Balls)-1]; b.DY > -0.99 {
		t.Errorf("air slash goes %v,%v, want up along the stick's last direction", b.DX, b.DY)
	}
	// A clone's X slash goes at where the body's slash ends, not at the foe.
	g = manualDuel(greninja, snorlax)
	g.addClone(0, 300, 600) // below the body; the body slashes right, ending at (300+distance, 250)
	press(g, 0, Input{Skill: true, DX: 1})
	for _, b := range g.Balls {
		if b.K == ballClone && b.Left > 0 {
			if b.DX < 0.5 || b.DY > -0.1 {
				t.Errorf("clone slashes %v,%v, want it toward where the body's slash ends (right and up)", b.DX, b.DY)
			}
		}
	}
}

func TestManualAimLeavesTheComputerAndTheBrawlersAlone(t *testing.T) {
	g := manualDuel(pichu, snorlax)
	g.bot[0] = true // the computer plays slot 0: a tap still casts at the foe
	press(g, 0, Input{Ball: true})
	if g.P[0].BallT == 0 {
		t.Error("the computer's electro ball did not cast on a tap under 禁用自動攻擊")
	}
	for _, k := range []int{ash, machamp} {
		g = manualDuel(k, snorlax)
		if g.manualAim(0) {
			t.Errorf("kind %d is under 禁用自動攻擊; Ash and Machamp are not part of it", k)
		}
	}
	// D: Sing still goes out on a plain press and its notes hunt.
	g = manualDuel(jigglypuff, snorlax)
	u, _ := g.cfg.ultimateOf(jigglypuff)
	g.P[0].Charge = u.Max
	press(g, 0, Input{Ult: true})
	notes := 0
	for _, b := range g.Balls {
		if b.K == ballNote {
			notes++
		}
	}
	if notes == 0 {
		t.Error("sing cast nothing under 禁用自動攻擊; it keeps aiming itself")
	}
	// With the box off, a tap casts at the foe as before.
	g = duel(DefaultConfig(), pichu, snorlax)
	press(g, 0, Input{Ball: true})
	if g.P[0].BallT == 0 {
		t.Error("with the box off a tap no longer casts the electro ball")
	}
}

func TestManualAimIsRefusedDuringAMatchButNotInTheDummyRoom(t *testing.T) {
	h := newHub(DefaultConfig())
	r := h.open(modeWeb)
	r.c[0], r.c[1] = &client{send: make(chan []byte, 8)}, &client{send: make(chan []byte, 8)}
	if !r.setManualAim(true) || !r.g.cfg.ManualAim {
		t.Fatal("refused in the lobby")
	}
	r.pick = [2]int{pichu, snorlax}
	if r.setManualAim(false) || !r.g.cfg.ManualAim {
		t.Fatal("changed while a match is on")
	}
	r.dummy = true
	r.pick = [2]int{-1, -1}
	if !r.setManualAim(false) || r.g.cfg.ManualAim {
		t.Fatal("refused in the dummy room; practising by hand is the point")
	}
}

func TestManualAimFirstStarAndOrbOnTheSpotTheRestHunt(t *testing.T) {
	// B: the Swift Stars' first star falls on the spot dragged out, the rest on the foe.
	g := manualDuel(eevee, snorlax)
	g.P[0].GmaxT = 100
	press(g, 0, Input{Pounce: true, CastY: -1}) // a spot straight up from Eevee
	var stars []icicle
	seen := map[[2]float64]bool{}
	for n := 0; n < 3*tickRate; n++ {
		g.Step(dt)
		for _, ic := range g.Icicles {
			if ic.St && !seen[[2]float64{ic.X, ic.Y}] {
				seen[[2]float64{ic.X, ic.Y}] = true
				stars = append(stars, ic)
			}
		}
	}
	if len(stars) < 2 {
		t.Fatalf("%d stars called, want at least 2", len(stars))
	}
	if stars[0].X > 400 {
		t.Errorf("first star at %v,%v, want the spot dragged out above Eevee", stars[0].X, stars[0].Y)
	}
	if last := stars[len(stars)-1]; last.X < 800 {
		t.Errorf("last star at %v,%v, want it hunting the foe at 900,250", last.X, last.Y)
	}
	// B: Psystrike's first orb arcs to the spot dragged out, the rest to the foe.
	g = manualDuel(mew, snorlax)
	u, _ := g.cfg.ultimateOf(mew)
	g.P[0].Charge = u.Max
	press(g, 0, Input{Ult: true, CastY: -1})
	end := func(b Ball) (float64, float64) { x, y, _, _ := b.Arc.at(b.Arc.length()); return x, y }
	if x, _ := end(g.stormOrb(0, 0)); x > 450 {
		t.Errorf("first psystrike orb arcs to x=%v, want the spot dragged out above Mew", x)
	}
	if x, _ := end(g.stormOrb(0, 1)); x < 800 {
		t.Errorf("second psystrike orb arcs to x=%v, want it hunting the foe at 900,250", x)
	}
	// B: the Inferno's bird dives from the spot dragged out but homes on the foe.
	g = manualDuel(charizard, snorlax)
	g.P[0].GmaxT = 100
	press(g, 0, Input{Skill: true, CastY: -1})
	var bird *Ball
	for n := 0; n < 10*tickRate; n++ {
		g.Step(dt)
		for i := range g.Balls {
			if g.Balls[i].K == ballFirebird && g.Balls[i].Phase == birdDiving {
				bird = &g.Balls[i]
			}
		}
		if bird != nil {
			break
		}
	}
	if bird == nil {
		t.Fatal("the bird of fire never dived")
	}
	steps(g, 5)
	if bird.AnchorX < 800 {
		t.Errorf("bird of fire aims at %v,%v, want it homing on the foe", bird.AnchorX, bird.AnchorY)
	}
}
