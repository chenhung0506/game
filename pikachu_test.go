package main

import (
	"math"
	"testing"
)

// pikaDuel is Pikachu (slot 0) with a Snorlax (slot 1) just in front of it.
func pikaDuel(t *testing.T) *Game {
	t.Helper()
	g := duel(DefaultConfig(), pikachu, snorlax)
	g.P[0].X, g.P[1].X = 400, 470
	return g
}

// pressCut presses the main button once and runs until that cut has landed.
func pressCut(g *Game) (events []Event) {
	g.P[0].In.Skill = true
	events = g.Step(dt)
	g.P[0].In.Skill = false
	for g.P[0].TcT > 0 {
		events = append(events, g.Step(dt)...)
	}
	return events
}

// jumpUp presses Jump and runs for n ticks.
func jumpUp(g *Game, n int) {
	g.P[0].In.Jump = true
	g.Step(dt)
	g.P[0].In.Jump = false
	steps(g, n-1)
}

func TestPikachuGroundChainStepsForwardKnocksBackFloatsAndSlams(t *testing.T) {
	g := pikaDuel(t)
	c := g.cfg.Pikachu.Combo.Ground
	p, f := &g.P[0], &g.P[1]
	for n := range 4 {
		px, fx, hp := p.X, f.X, f.HP
		pressCut(g)
		if hp-f.HP != c.Damage[n] {
			t.Fatalf("cut %d: %d damage, want %d", n+1, hp-f.HP, c.Damage[n])
		}
		if p.X <= px || f.X <= fx {
			t.Fatalf("cut %d: Pikachu %v→%v and foe %v→%v must both move forward", n+1, px, p.X, fx, f.X)
		}
		if n == 2 {
			steps(g, 8)
			if f.Z <= 0 || f.Z > c.FloatHeight+1 {
				t.Fatalf("after the backflip the foe should float a little, z=%v", f.Z)
			}
		}
	}
	if p.TcChain || p.TcCD == 0 {
		t.Fatalf("the chain should be over and cooling down: chain %v, cd %v", p.TcChain, p.TcCD)
	}
	steps(g, 30)
	if f.Z != 0 || f.Held {
		t.Fatalf("the slammed foe must be on the floor and free, z=%v held=%v", f.Z, f.Held)
	}
}

func TestPikachuJumpGoesUpAndComesDownAndCannotBeDoubled(t *testing.T) {
	g := pikaDuel(t)
	p := &g.P[0]
	g.P[1].X = 1500
	jumpUp(g, 14) // about the top
	if p.Z < g.cfg.Pikachu.Jump.Height*0.9 {
		t.Fatalf("z=%v at the top of a %v jump", p.Z, g.cfg.Pikachu.Jump.Height)
	}
	steps(g, 30)
	if p.Z != 0 {
		t.Fatalf("it should have landed, z=%v", p.Z)
	}
	jumpUp(g, 3) // still cooling down
	if p.Z != 0 {
		t.Fatalf("a jump on cooldown must not start, z=%v", p.Z)
	}
}

func TestPikachuAirChainPullsTheFoeUpNobodyFallsAndTheLastCutSlams(t *testing.T) {
	g := pikaDuel(t)
	c := g.cfg.Pikachu.Combo.Air
	p, f := &g.P[0], &g.P[1]
	jumpUp(g, 14)
	for n := range 5 {
		z, hp := p.Z, f.HP
		pressCut(g)
		if hp-f.HP != c.Damage[n] {
			t.Fatalf("cut %d: %d damage, want %d (p z=%v, foe z=%v, d=%v)", n+1, hp-f.HP, c.Damage[n], p.Z, f.Z, math.Abs(f.X-p.X))
		}
		if n == 4 {
			break
		}
		steps(g, 6) // a pause between two presses
		if p.Z < z-1e-9 {
			t.Fatalf("cut %d: Pikachu fell from %v to %v while the chain was on", n+1, z, p.Z)
		}
		want := p.Z
		if n == 3 {
			want += c.LaunchHeight
		}
		if math.Abs(f.Z-want) > 2 || !f.Held {
			t.Fatalf("cut %d: the foe should hang at %v, z=%v held=%v", n+1, want, f.Z, f.Held)
		}
	}
	steps(g, 60)
	if p.Z != 0 || f.Z != 0 || f.Held || p.TcChain {
		t.Fatalf("after the slam: p z=%v, foe z=%v held=%v chain=%v", p.Z, f.Z, f.Held, p.TcChain)
	}
}

func TestPikachuAirChainGoesOnThroughAllFiveCutsWithNobodyThere(t *testing.T) {
	g := pikaDuel(t)
	g.P[1].X = 1500
	p := &g.P[0]
	jumpUp(g, 14)
	z := p.Z
	for n := range 5 {
		if pressCut(g); n < 4 && (!p.TcChain || p.TcN != n+1 || p.Z < z-1e-9) {
			t.Fatalf("cut %d missed: chain %v, n %d, z %v→%v", n+1, p.TcChain, p.TcN, z, p.Z)
		}
	}
	if p.TcChain || p.TcCD == 0 {
		t.Fatal("five cuts should finish the chain")
	}
}

func TestPikachuAirChainEndsOnAnInterruptOrTheWindow(t *testing.T) {
	for name, end := range map[string]func(g *Game){
		"stun":   func(g *Game) { g.stun(&g.P[0], 0.5); g.Step(dt) },
		"window": func(g *Game) { steps(g, int(g.cfg.Pikachu.Combo.UseWindow/dt)+2) },
	} {
		g := pikaDuel(t)
		p, f := &g.P[0], &g.P[1]
		jumpUp(g, 14)
		pressCut(g)
		steps(g, 5)
		end(g)
		if p.TcChain || p.TcCD == 0 {
			t.Fatalf("%s: the chain should have ended into its cooldown", name)
		}
		steps(g, 60)
		if p.Z != 0 || f.Z != 0 || f.Held {
			t.Fatalf("%s: both should be down again: p z=%v, foe z=%v held=%v", name, p.Z, f.Z, f.Held)
		}
	}
}

func TestPikachuCanJumpOutOfTheGroundChainIntoTheAirChain(t *testing.T) {
	g := pikaDuel(t)
	p := &g.P[0]
	pressCut(g)
	jumpUp(g, 10)
	pressCut(g)
	if !p.TcAir || p.TcN != 1 || !g.P[1].Held {
		t.Fatalf("air=%v n=%d foe held=%v", p.TcAir, p.TcN, g.P[1].Held)
	}
}

func TestPikachuEachPressAddsToTheWindowUpToTheCap(t *testing.T) {
	g := pikaDuel(t)
	c := g.cfg.Pikachu.Combo
	p := &g.P[0]
	jumpUp(g, 14)
	pressCut(g)
	steps(g, 3) // 0.1 s gone
	left := p.TcWin
	g.P[0].In.Skill = true
	g.Step(dt)
	g.P[0].In.Skill = false
	if want := math.Min(c.UseWindow, left+c.WindowPerPress); math.Abs(p.TcWin-want) > 1e-9 {
		t.Fatalf("window %v after the second press, want %v", p.TcWin, want)
	}
	for p.TcT > 0 {
		g.Step(dt)
	}
	steps(g, int(c.UseWindow/dt)+1)
	z := p.Z
	steps(g, 5)
	if p.TcChain || p.Z >= z || g.P[1].Z >= z {
		t.Fatalf("after %v s without a press both must be falling: chain %v, p %v→%v, foe %v", c.UseWindow, p.TcChain, z, p.Z, g.P[1].Z)
	}
}

func TestPikachuAirReachMovesWithItsHeight(t *testing.T) {
	for _, tc := range []struct {
		height float64
		hit    bool
	}{{299, true}, {600, false}} {
		g := pikaDuel(t)
		g.P[0].Z = tc.height
		hp := g.P[1].HP
		pressCut(g)
		if got := g.P[1].HP < hp; got != tc.hit {
			t.Fatalf("from %v: hit the foe on the ground = %v, want %v", tc.height, got, tc.hit)
		}
	}
}

func TestPikachuAirCutsNeverReachUnderTheGround(t *testing.T) {
	g := pikaDuel(t)
	g.P[0].Z = 100 // the band would be -200..400
	g.P[1].Z = g.cfg.Gengar.ShadowSneak.Height
	hp := g.P[1].HP
	pressCut(g)
	if g.P[1].HP != hp {
		t.Fatal("an air cut reached under the ground")
	}
}

func TestPikachuSpinOnTheGroundKnocksFoesAndSkillsAwayAndCanBeSteered(t *testing.T) {
	g := pikaDuel(t)
	sg := g.cfg.Pikachu.Spin.Ground
	p, f := &g.P[0], &g.P[1]
	g.Balls = append(g.Balls, Ball{K: ballPillar, Owner: 1, X: p.X - 50, Y: p.Y, HP: 100, Life: 9})
	x, fx, hp, y := p.X, f.X, f.HP, p.Y
	p.In = Input{Spin: true}
	g.Step(dt)
	if f.HP != hp-sg.Damage || f.X <= fx {
		t.Fatalf("foe HP %d→%d, x %v→%v", hp, f.HP, fx, f.X)
	}
	if b := g.Balls[0]; b.HP != 100-sg.Damage || b.X >= x-50 {
		t.Fatalf("the pillar: HP %d, x %v", b.HP, b.X)
	}
	p.In = Input{DY: 1}
	steps(g, 10)
	if p.Y <= y || p.SpinT == 0 {
		t.Fatalf("it should be spinning and walking: y %v→%v, left %v", y, p.Y, p.SpinT)
	}
	p.In = Input{}
	steps(g, 60)
	if p.SpinT != 0 || p.SpinCD == 0 {
		t.Fatalf("spin %v, cooldown %v", p.SpinT, p.SpinCD)
	}
}

func TestPikachuSpinInTheAirFallsAsItRollsCanBeSteeredAndStuns(t *testing.T) {
	g := pikaDuel(t)
	air := g.cfg.Pikachu.Spin.Air
	p, f := &g.P[0], &g.P[1]
	jumpUp(g, 14)
	z, hp := p.Z, f.HP
	p.In = Input{Spin: true}
	g.Step(dt)
	p.In = Input{}
	p.In = Input{DY: 1}
	y := p.Y
	steps(g, int(air.HopDuration/dt))
	top := p.Z
	if top < z+air.HopHeight*0.9 || top > z+air.HopHeight+1e-9 {
		t.Fatalf("it hops %v higher first: z %v→%v", air.HopHeight, z, top)
	}
	steps(g, 12)
	p.In = Input{}
	if p.Z >= top || p.Z <= 0 || p.Y <= y || f.HP != hp {
		t.Fatalf("it falls and moves as it rolls: z %v→%v, y %v→%v, foe HP %d", top, p.Z, y, p.Y, f.HP)
	}
	f.X, f.Y = p.X+60, p.Y // where it was steered to
	for n := 0; n < 30 && p.spinning(); n++ {
		g.Step(dt)
	}
	if p.Z != 0 || f.HP != hp-air.Damage || f.StunT <= 0 {
		t.Fatalf("after the slam: z %v, foe HP %d→%d, stun %v", p.Z, hp, f.HP, f.StunT)
	}
}

func TestPikachuSpinStopsWhenStunned(t *testing.T) {
	g := pikaDuel(t)
	g.P[0].In = Input{Spin: true}
	g.Step(dt)
	g.stun(&g.P[0], 0.5)
	g.Step(dt)
	if g.P[0].spinning() {
		t.Fatal("still spinning")
	}
}

func TestPikachuListsMustHaveTheRightLength(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pikachu.Combo.Air.Knockback = []float64{1, 2}
	if cfg.validatePikachu() == nil {
		t.Fatal("a short list must be refused")
	}
}

func TestPikachuGroundSpinPicksUpSpeed(t *testing.T) {
	g := pikaDuel(t)
	g.P[1].X = g.P[0].X + 600 // out of the way
	g.P[0].In = Input{Spin: true, DX: 1}
	g.Step(dtBot)
	g.P[0].In = Input{DX: 1}
	var steps []float64
	for g.P[0].SpinT > 2*dtBot {
		x := g.P[0].X
		g.Step(dtBot)
		steps = append(steps, g.P[0].X-x)
	}
	sg := g.cfg.Pikachu.Spin.Ground
	first, last := steps[0], steps[len(steps)-1]
	if first > (sg.Speed+20)*dtBot || last < (sg.EndSpeed-20)*dtBot || last <= first {
		t.Fatalf("a tick moved %.2f at the start and %.2f at the end, want about %.2f and %.2f", first, last, sg.Speed*dtBot, sg.EndSpeed*dtBot)
	}
}

func TestPikachuSpinCooldownDependsOnWhereItWasCast(t *testing.T) {
	for _, air := range []bool{false, true} {
		g := pikaDuel(t)
		sp := g.cfg.Pikachu.Spin
		want := sp.Ground.Cooldown
		if air {
			want = sp.Air.Cooldown
			g.P[0].Z, g.P[0].PkAir = 100, true
		}
		g.P[0].In = Input{Spin: true}
		g.Step(dtBot)
		if got := g.P[0].SpinCD; got < want-2*dtBot || got > want || g.P[0].SpinCDMax != want {
			t.Errorf("air %v: cooldown %.2f of %.2f, want %.2f", air, got, g.P[0].SpinCDMax, want)
		}
	}
}

func TestPikachuThirdCutFloatsAFoeThatCanStillActWithFreeInAir(t *testing.T) {
	for _, free := range []bool{true, false} {
		g := pikaDuel(t)
		g.cfg.Pikachu.Combo.Ground.FreeInAir = free
		f := &g.P[1]
		for range 3 {
			pressCut(g)
		}
		steps(g, 3)
		if f.Z <= 0 || f.Held == free {
			t.Fatalf("free %v: floating foe z=%v held=%v", free, f.Z, f.Held)
		}
		y := f.Y
		f.In.DY = 1
		steps(g, 3)
		if (f.Y != y) != free {
			t.Fatalf("free %v: foe walked from %v to %v", free, y, f.Y)
		}
		f.In = Input{}
		steps(g, 60)
		if f.Z != 0 || f.Held || f.Juggle || f.JuggleFree {
			t.Fatalf("free %v: it must land clean, z=%v held=%v", free, f.Z, f.Held)
		}
	}
}
