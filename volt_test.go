package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// ---- Pichu's Volt Tackle: a chain of dashes that paralyzes, and how it clashes with the heavier skills ----

// voltGame has Pichu at (500,250) and a Snorlax at (560,250), a body-width away along the dash.
func voltGame(cfg Config) *Game {
	g := duel(cfg, pichu, snorlax)
	g.P[0].X, g.P[0].Y = 500, 250
	g.P[1].X, g.P[1].Y = 560, 250
	return g
}

// dashStarts holds the space bar for n ticks and returns the ticks (1-based) on which a dash began.
func dashStarts(g *Game, n int) []int {
	var starts []int
	g.P[0].In = Input{DX: 0, DY: 0, Skill: true}
	g.P[0].FX, g.P[0].FY = 0, -1 // dash up the court, away from the opponent
	for tick := 1; tick <= n; tick++ {
		was := g.P[0].DashT
		g.Step(dt)
		if was == 0 && g.P[0].DashT > 0 {
			starts = append(starts, tick)
		}
	}
	return starts
}

func TestVoltTackleChainsMaxUsesThenCoolsDown(t *testing.T) {
	cfg := DefaultConfig()                   // 3 uses, a 0.2s dash (6 ticks), a 0.6s cooldown (18 ticks)
	cfg.Pichu.VoltTackle.TailDuration = 0.35 // pinned: this test counts ticks of dash + tail slap
	g := voltGame(cfg)
	got := dashStarts(g, 60) // the second chain's first dash is the fourth; each dash is followed by its 0.35s tail slap
	if len(got) != 4 || got[0] != 1 || got[1] < 17 || got[1] > 19 || got[2] < 34 || got[2] > 37 || got[3] <= got[2]+17 {
		t.Fatalf("dashes began on ticks %v, want 1, then each next after dash (0.2s) + tail slap (0.35s), then the cooldown", got)
	}
}

func TestVoltTackleCooldownStartsWhenTheWindowRunsOut(t *testing.T) {
	cfg := DefaultConfig() // 3 uses within 2s
	g := voltGame(cfg)
	press := func() {
		g.P[0].In = Input{Skill: true}
		g.P[0].FX, g.P[0].FY = 0, -1
		g.Step(dt)
		g.P[0].In = Input{}
	}
	press()
	if p := g.P[0]; p.VoltLeft != 2 || p.DashCD != 0 {
		t.Fatalf("after the first use: %d uses left, cooldown %v, want 2 and none yet", p.VoltLeft, p.DashCD)
	}
	steps(g, 50) // 1.7s in: the window is still open
	press()
	if p := g.P[0]; p.DashT == 0 || p.VoltLeft != 1 {
		t.Fatalf("a second use inside the window: dash %v, %d left, want it to go with 1 left", p.DashT, p.VoltLeft)
	}

	g = voltGame(cfg)
	press()
	steps(g, 70) // 2.3s in: the window (2s) has run out with two uses unspent
	if p := g.P[0]; p.VoltLeft != 0 || !(p.DashCD > 0 && p.DashCD < cfg.Pichu.VoltTackle.Cooldown) {
		t.Fatalf("after the window: %d uses left, cooldown %v, want the chain over and the cooldown running", p.VoltLeft, p.DashCD)
	}
	press()
	if g.P[0].DashT != 0 {
		t.Fatal("a use while the cooldown runs must not start a dash")
	}
	steps(g, 30)
	press()
	if p := g.P[0]; p.DashT == 0 || p.VoltLeft != cfg.Pichu.VoltTackle.MaxUses-1 {
		t.Fatalf("after the cooldown: dash %v, %d left, want a fresh chain", p.DashT, p.VoltLeft)
	}
}

func TestVoltTackleHitsOncePerDashAndParalyzes(t *testing.T) {
	cfg := DefaultConfig()               // dashes 220 through a Snorlax 60 ahead, and stays overlapping for several ticks
	cfg.Pichu.VoltTackle.Knockback = 220 // the dash shoves the Snorlax ahead of where it ends, so the tail (same way) catches it
	g := voltGame(cfg)
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	if p := g.P[1]; p.ParalyzeT < cfg.Paralyze.RecoveryTime-0.1 || p.ParalyzeT > cfg.Paralyze.RecoveryTime {
		t.Fatalf("paralysis %v, want about recovery_time %v", p.ParalyzeT, cfg.Paralyze.RecoveryTime)
	}
	steps(g, 30) // the dash, then the tail slap carrying on the same way
	if want := cfg.Snorlax.MaxHP - cfg.Pichu.VoltTackle.Damage - cfg.Pichu.VoltTackle.TailDamage; g.P[1].HP != want {
		t.Fatalf("Snorlax HP %d, want %d: one dash hit and one tail slap per dash", g.P[1].HP, want)
	}

	// Paralysis slows walking 100% at first, recovering linearly; skills still cast normally.
	g.paralyze(&g.P[1]) // fresh paralysis: 100% slow at first
	x := g.P[1].X
	g.P[1].In = Input{DX: 1}
	steps(g, 5)
	if g.P[1].X-x > 2 {
		t.Fatalf("paralyzed Snorlax walked to x=%v (from %v): want barely moved at first", g.P[1].X, x)
	}
	g.P[1].In = Input{Skill: true} // a movement skill casts normally while paralyzed
	g.Step(dt)
	if g.P[1].Z == 0 && g.P[1].VZ == 0 {
		t.Fatal("paralyzed Snorlax should still be able to jump")
	}
	g.P[1].Z, g.P[1].VZ = 0, 0 // back on the ground
	g.P[1].In = Input{Beam: true}
	g.Step(dt)
	if g.P[1].BeamT == 0 {
		t.Fatal("a paralyzed Snorlax should still be able to start Hyper Beam")
	}
	g.P[1].In = Input{}
	g.P[1].BeamT, g.P[1].SweepT, g.P[1].RechargeT = 0, 0, 0
	steps(g, 150) // past the 4s recovery: it wears off
	if g.P[1].ParalyzeT != 0 {
		t.Fatalf("paralysis %v after recovery, want it gone", g.P[1].ParalyzeT)
	}
	g.P[1].In = Input{DX: 1}
	g.Step(dt)
	if g.P[1].X <= x {
		t.Fatal("Snorlax should walk again once the paralysis is over")
	}
}

func TestVoltTackleReachFollowsItsRadius(t *testing.T) {
	for _, tc := range []struct {
		radius float64
		hit    bool
	}{{10, false}, {40, true}} {
		cfg := DefaultConfig()
		cfg.Pichu.VoltTackle.Radius = tc.radius
		g := voltGame(cfg)
		g.P[1].Y = 250 + 20 + cfg.Snorlax.Radius // passes 20 + Snorlax's body off the dash line: 10 is short of it, 40 is not
		g.P[0].In = Input{DX: 1, Skill: true}
		steps(g, 8)
		if hit := g.P[1].ParalyzeT > 0; hit != tc.hit {
			t.Errorf("radius %v: paralyzed=%v, want %v", tc.radius, hit, tc.hit)
		}
	}
}

func TestVoltTackleMissesWhoeverIsOutsideItsHeightBand(t *testing.T) {
	for _, tc := range []struct {
		name string
		max  float64
		hit  bool
	}{{"band stops below the target", 12, false}, {"band reaches the target", 200, true}} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.Pichu.VoltTackle.MaxHeight = tc.max
			g := voltGame(cfg)
			g.P[1].Z = 100 // mid-jump
			g.P[0].In = Input{DX: 1, Skill: true}
			g.Step(dt)
			if hit := g.P[1].ParalyzeT > 0; hit != tc.hit || (g.P[1].HP < cfg.Snorlax.MaxHP) != tc.hit {
				t.Fatalf("paralyzed=%v hp=%d, want hit=%v", g.P[1].ParalyzeT > 0, g.P[1].HP, tc.hit)
			}
		})
	}
}

// clash puts a Pichu mid-Volt-Tackle (slot pi) face to face with another character running its own dash, in
// either slot order, since whoever is stepped first must not decide the result.
func clash(cfg Config, other int, swap bool) (g *Game, pi, oi int) {
	pi, oi = 0, 1
	a, b := pichu, other
	if swap {
		pi, oi, a, b = 1, 0, other, pichu
	}
	g = duel(cfg, a, b)
	g.P[pi].X, g.P[pi].Y = 500, 250
	g.P[oi].X, g.P[oi].Y = 560, 250
	vt := cfg.Pichu.VoltTackle
	g.P[pi].DashT, g.P[pi].DashX, g.P[pi].VoltLeft, g.P[pi].VoltT = vt.Duration, 1, vt.MaxUses-1, vt.UseWindow
	switch other {
	case snorlax:
		g.P[oi].PunchLeft, g.P[oi].PunchDX, g.P[oi].PunchID = cfg.Snorlax.IcePunch.Distance, -1, 1
	case charizard:
		g.P[oi].TossPhase, g.P[oi].TossLeft, g.P[oi].TossDX = tossDash, cfg.Charizard.SeismicToss.Length, -1
	}
	return g, pi, oi
}

func TestIcePunchBeatsAVoltTackle(t *testing.T) {
	cfg := DefaultConfig()
	for _, swap := range []bool{false, true} {
		g, pi, oi := clash(cfg, snorlax, swap)
		steps(g, 3)
		p, s := g.P[pi], g.P[oi]
		if p.FrozenT == 0 || p.DashT != 0 || p.HP != cfg.Pichu.MaxHP-cfg.Snorlax.IcePunch.Damage {
			t.Errorf("swap=%v: Pichu frozen %v dash %v hp %d, want it frozen, stopped and punched", swap, p.FrozenT, p.DashT, p.HP)
		}
		if s.ParalyzeT != 0 || s.HP != cfg.Snorlax.MaxHP {
			t.Errorf("swap=%v: Snorlax paralyzed %v hp %d, want it untouched by the lighter tackle", swap, s.ParalyzeT, s.HP)
		}
	}
}

func TestSeismicTossBeatsAVoltTackle(t *testing.T) {
	cfg := DefaultConfig()
	for _, swap := range []bool{false, true} {
		g, pi, oi := clash(cfg, charizard, swap)
		steps(g, 3)
		p, c := g.P[pi], g.P[oi]
		if !p.Held || c.TossPhase != tossRise || p.DashT != 0 {
			t.Errorf("swap=%v: Pichu held=%v dash=%v, Charizard phase %d, want it caught and lifted", swap, p.Held, p.DashT, c.TossPhase)
		}
		if c.ParalyzeT != 0 || c.HP != cfg.Charizard.MaxHP || p.ParalyzeT != 0 {
			t.Errorf("swap=%v: Charizard paralyzed %v hp %d: the heavier toss takes no paralysis", swap, c.ParalyzeT, c.HP)
		}
	}
}

func TestIcePunchBeatsASeismicToss(t *testing.T) {
	cfg := DefaultConfig()
	for _, swap := range []bool{false, true} {
		si, ci := 0, 1
		a, b := snorlax, charizard
		if swap {
			si, ci, a, b = 1, 0, charizard, snorlax
		}
		g := duel(cfg, a, b)
		g.P[si].X, g.P[si].Y = 500, 250
		g.P[ci].X, g.P[ci].Y = 560, 250
		g.P[si].PunchLeft, g.P[si].PunchDX, g.P[si].PunchID = cfg.Snorlax.IcePunch.Distance, 1, 1
		g.P[ci].TossPhase, g.P[ci].TossLeft, g.P[ci].TossDX = tossDash, cfg.Charizard.SeismicToss.Length, -1
		steps(g, 3)
		s, c := g.P[si], g.P[ci]
		if c.FrozenT == 0 || c.TossPhase != tossNone || c.HP != cfg.Charizard.MaxHP-cfg.Snorlax.IcePunch.Damage {
			t.Errorf("swap=%v: Charizard frozen %v phase %d hp %d, want it frozen with the toss cancelled", swap, c.FrozenT, c.TossPhase, c.HP)
		}
		if s.Held || s.Z != 0 || s.HP != cfg.Snorlax.MaxHP {
			t.Errorf("swap=%v: Snorlax held=%v z=%v hp=%d, want it left alone: no lift, no slam", swap, s.Held, s.Z, s.HP)
		}
	}
}

func TestEqualMassesCancelEachOther(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Charizard.SeismicToss.Mass = cfg.Snorlax.IcePunch.Mass
	for _, swap := range []bool{false, true} {
		si, ci := 0, 1
		a, b := snorlax, charizard
		if swap {
			si, ci, a, b = 1, 0, charizard, snorlax
		}
		g := duel(cfg, a, b)
		g.P[si].X, g.P[si].Y = 500, 250
		g.P[ci].X, g.P[ci].Y = 560, 250
		g.P[si].PunchLeft, g.P[si].PunchDX, g.P[si].PunchID = cfg.Snorlax.IcePunch.Distance, 1, 1
		g.P[ci].TossPhase, g.P[ci].TossLeft, g.P[ci].TossDX = tossDash, cfg.Charizard.SeismicToss.Length, -1
		steps(g, 3)
		if s, c := g.P[si], g.P[ci]; c.FrozenT != 0 || s.Held || c.Held || s.FrozenT != 0 || s.PunchLeft != 0 || c.TossPhase != tossNone || s.HP != cfg.Snorlax.MaxHP || c.HP != cfg.Charizard.MaxHP {
			t.Errorf("swap=%v: punch left %v, toss phase %d, frozen %v/%v, hp %d/%d: equal masses should stop both and hurt neither", swap, s.PunchLeft, c.TossPhase, s.FrozenT, c.FrozenT, s.HP, c.HP)
		}
	}
}

func TestAHeavierTackleWinsWhenTheConfigSaysSo(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pichu.VoltTackle.Mass = cfg.Snorlax.IcePunch.Mass + 1
	g, pi, oi := clash(cfg, snorlax, false)
	steps(g, 3)
	if g.P[oi].ParalyzeT == 0 || g.P[pi].FrozenT != 0 || g.P[oi].PunchLeft != 0 {
		t.Fatalf("Snorlax paralyzed %v, punch left %v, Pichu frozen %v: the heavier tackle should win", g.P[oi].ParalyzeT, g.P[oi].PunchLeft, g.P[pi].FrozenT)
	}
}

func TestDefaultMassesOrderThePunchTossTackle(t *testing.T) {
	c := DefaultConfig()
	if !(c.Snorlax.IcePunch.Mass > c.Charizard.SeismicToss.Mass && c.Charizard.SeismicToss.Mass > c.Pichu.VoltTackle.Mass) {
		t.Fatalf("masses punch %v, toss %v, tackle %v, want punch > toss > tackle", c.Snorlax.IcePunch.Mass, c.Charizard.SeismicToss.Mass, c.Pichu.VoltTackle.Mass)
	}
	r, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	if !(r.Snorlax.IcePunch.Mass > r.Charizard.SeismicToss.Mass && r.Charizard.SeismicToss.Mass > r.Pichu.VoltTackle.Mass) {
		t.Fatalf("config.json masses punch %v, toss %v, tackle %v, want punch > toss > tackle", r.Snorlax.IcePunch.Mass, r.Charizard.SeismicToss.Mass, r.Pichu.VoltTackle.Mass)
	}
}

func TestVoltTackleStateIsInTheSnapshot(t *testing.T) {
	g := voltGame(DefaultConfig())
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[1].ParalyzeT = 1
	b, _ := json.Marshal(g.P)
	for _, k := range []string{`"vd":`, `"vn":`, `"vw":`, `"pz":`, `"vtt":`, `"vtx":`, `"vty":`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("snapshot lacks %s", k)
		}
	}
}

// After each dash Pichu steps tail_step_distance toward the foe over tail_duration and slaps it with
// its tail for tail_damage, once; the whole attack lasts duration + tail_duration.
func TestVoltTackleTailSlapStepsInAndHits(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pichu.VoltTackle.Distance = 100
	cfg.Pichu.VoltTackle.Radius = 40
	cfg.Pichu.VoltTackle.TailStepDistance = 60 // pinned: the geometry below is worked out for a 60 step
	cfg.Pichu.VoltTackle.TailDuration = 0.35
	g := voltGame(cfg)
	g.P[1].X = 700 // the dash (500 -> 600) falls short; the 60 step (600 -> 660) brings the tail in reach
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30) // dash 0.2s + tail slap 0.35s, with room to spare
	if g.P[0].VoltTailT != 0 || g.P[0].DashT != 0 {
		t.Fatalf("dash %v tail %v, want the whole attack over", g.P[0].DashT, g.P[0].VoltTailT)
	}
	if x := g.P[0].X; x < 655 || x > 665 {
		t.Fatalf("Pichu x=%v, want about 660: dash 100 then a 60 step toward the foe", x)
	}
	if want := cfg.Snorlax.MaxHP - cfg.Pichu.VoltTackle.TailDamage; g.P[1].HP != want {
		t.Fatalf("Snorlax HP %d, want %d: only the tail slap landed, once", g.P[1].HP, want)
	}
	if x := g.P[1].X; x < 700+cfg.Pichu.VoltTackle.TailKnockback-1 {
		t.Fatalf("Snorlax x=%v, want knocked back to at least %v by the tail slap", x, 700+cfg.Pichu.VoltTackle.TailKnockback)
	}

	cfg.Pichu.VoltTackle.TailKnockback = 0 // no knockback: the foe stays where the tail caught it
	g = voltGame(cfg)
	g.P[1].X = 700
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30)
	if g.P[1].X != 700 || g.P[1].HP != cfg.Snorlax.MaxHP-cfg.Pichu.VoltTackle.TailDamage {
		t.Fatalf("tail_knockback 0: Snorlax x=%v hp=%d, want unmoved at 700 but still slapped", g.P[1].X, g.P[1].HP)
	}
}

// The tail step always locks onto the nearest foe, whatever the stick or keys are doing.
func TestVoltTackleTailStepLocksOntoTheFoe(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pichu.VoltTackle.Distance = 100
	cfg.Pichu.VoltTackle.TailStepDistance = 60
	cfg.Pichu.VoltTackle.TailDuration = 0.35

	for name, held := range map[string]Input{
		"stick down":   {DY: 1, AimY: 1},
		"key up":       {DY: -1},
		"nothing held": {},
	} {
		g := voltGame(cfg)
		g.P[1].X = 700
		g.P[0].In = Input{DX: 1, Skill: true}
		g.Step(dt)
		g.P[0].In = held
		steps(g, 16) // dash + tail slap, before walking resumes
		if x := g.P[0].X; x < 655 || x > 665 {
			t.Fatalf("%s: Pichu x=%v, want about 660 (step toward the foe regardless)", name, x)
		}
	}
}

// The silver crescent slash swung out on landing deals the same tail_damage as the tail itself:
// a foe only the slash reaches is struck once, and a foe the tail already struck is not struck twice.
func TestVoltTackleSlashDealsTailDamageOnce(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pichu.VoltTackle.Distance = 100
	cfg.Pichu.VoltTackle.Radius = 40
	cfg.Pichu.VoltTackle.TailStepDistance = 60
	cfg.Pichu.VoltTackle.TailDuration = 0.35

	g := voltGame(cfg)
	g.P[1].X = 780 // beyond the tail's reach along the step, but inside the slash swung out on landing
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30)
	if want := cfg.Snorlax.MaxHP - cfg.Pichu.VoltTackle.TailDamage; g.P[1].HP != want {
		t.Fatalf("slash only: Snorlax HP %d, want %d (one tail_damage from the slash)", g.P[1].HP, want)
	}
	if x := g.P[1].X; x < 780+cfg.Pichu.VoltTackle.TailKnockback-1 {
		t.Fatalf("slash only: Snorlax x=%v, want knocked back by tail_knockback", x)
	}

	g = voltGame(cfg)
	g.P[1].X = 700 // the tail catches it during the step and it is still inside the slash on landing
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30)
	if want := cfg.Snorlax.MaxHP - cfg.Pichu.VoltTackle.TailDamage; g.P[1].HP != want {
		t.Fatalf("tail + slash: Snorlax HP %d, want %d (struck once, not twice)", g.P[1].HP, want)
	}
}

// tail_slash_range sets how far the silver crescent slash reaches from the strike point:
// a small range misses a foe the default catches, a large range catches one further out,
// and 0 means the slash reaches nothing.
func TestVoltTackleSlashRangeIsConfigurable(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pichu.VoltTackle.Distance = 100
	cfg.Pichu.VoltTackle.Radius = 40
	cfg.Pichu.VoltTackle.TailStepDistance = 60
	cfg.Pichu.VoltTackle.TailDuration = 0.35

	run := func(foeX float64) int {
		g := voltGame(cfg)
		g.P[1].X = foeX
		g.P[0].In = Input{DX: 1, Skill: true}
		g.Step(dt)
		g.P[0].In = Input{}
		steps(g, 30)
		return g.P[1].HP
	}
	want := cfg.Snorlax.MaxHP - cfg.Pichu.VoltTackle.TailDamage
	if hp := run(780); hp != want {
		t.Fatalf("default tail_slash_range %v: Snorlax HP %d, want %d (slash reaches it)", cfg.Pichu.VoltTackle.TailSlashRange, hp, want)
	}
	cfg.Pichu.VoltTackle.TailSlashRange = 10 // too short to reach the same foe
	if hp := run(780); hp != cfg.Snorlax.MaxHP {
		t.Fatalf("tail_slash_range 10: Snorlax HP %d, want untouched", hp)
	}
	cfg.Pichu.VoltTackle.TailSlashRange = 0 // the slash reaches nothing
	if hp := run(780); hp != cfg.Snorlax.MaxHP {
		t.Fatalf("tail_slash_range 0: Snorlax HP %d, want untouched", hp)
	}
	cfg.Pichu.VoltTackle.TailSlashRange = 220 // long enough to catch a foe further out
	if hp := run(900); hp != want {
		t.Fatalf("tail_slash_range 220: Snorlax HP %d, want %d (slash reaches it)", hp, want)
	}
	cfg.Pichu.VoltTackle.TailSlashRange = -1
	if err := cfg.validate(); err == nil {
		t.Fatal("tail_slash_range -1: validate passed, want an error")
	}
}

func TestVoltTackleTailSlapMissesFromTooFarAndCanBeTurnedOff(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pichu.VoltTackle.Distance = 100
	cfg.Pichu.VoltTackle.TailStepDistance = 60 // pinned: 900 is far beyond dash + a 60 step + reach
	cfg.Pichu.VoltTackle.TailDuration = 0.35
	g := voltGame(cfg)
	g.P[1].X = 900 // far beyond dash + step + reach
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	bursts := 0
	for n := 0; n < 30; n++ {
		for _, ev := range g.Step(dt) {
			if ev.T == "volttail" {
				bursts++
			}
		}
	}
	if bursts != 1 {
		t.Fatalf("volttail events %d, want 1: the tail bursts the ground open where it lands, hit or miss", bursts)
	}
	if g.P[1].HP != cfg.Snorlax.MaxHP {
		t.Fatalf("Snorlax HP %d, want untouched: the tail never reached it", g.P[1].HP)
	}
	if x := g.P[0].X; x < 655 || x > 665 {
		t.Fatalf("Pichu x=%v, want about 660: it still stepped toward the foe", x)
	}

	cfg.Pichu.VoltTackle.TailDuration = 0 // no tail slap at all
	g = voltGame(cfg)
	g.P[1].X = 700
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, 30)
	if g.P[0].VoltTailT != 0 || g.P[0].X > 605 || g.P[1].HP != cfg.Snorlax.MaxHP {
		t.Fatalf("tail_duration 0: tail %v x=%v foe hp %d, want no step and no slap", g.P[0].VoltTailT, g.P[0].X, g.P[1].HP)
	}
}

// The tail step is a hop: Pichu's height follows a parabola peaking at tail_jump_height halfway
// through tail_duration and lands (z back to 0, volttail burst) at the end; tail_jump_height 0
// keeps it on the ground.
func TestVoltTackleTailStepHopsToJumpHeight(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Pichu.VoltTackle.Distance = 100
	cfg.Pichu.VoltTackle.TailStepDistance = 60
	cfg.Pichu.VoltTackle.TailDuration = 0.5
	cfg.Pichu.VoltTackle.TailJumpHeight = 60
	g := voltGame(cfg)
	g.P[1].X = 900 // far away: the hop still happens and the tail bursts the ground on landing
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	peak, bursts := 0.0, 0
	for n := 0; n < 60; n++ {
		for _, ev := range g.Step(dt) {
			if ev.T == "volttail" {
				bursts++
			}
		}
		if g.P[0].Z > peak {
			peak = g.P[0].Z
		}
	}
	if peak < 55 || peak > 60 {
		t.Fatalf("hop peak z=%v, want about tail_jump_height 60", peak)
	}
	if g.P[0].Z != 0 || g.P[0].VoltTailT != 0 {
		t.Fatalf("after landing z=%v tail=%v, want both 0", g.P[0].Z, g.P[0].VoltTailT)
	}
	if bursts != 1 {
		t.Fatalf("volttail events %d, want 1 on landing", bursts)
	}

	cfg.Pichu.VoltTackle.TailJumpHeight = 0 // no hop: it slides along the ground
	g = voltGame(cfg)
	g.P[1].X = 900
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	for n := 0; n < 60; n++ {
		g.Step(dt)
		if g.P[0].Z != 0 {
			t.Fatalf("tail_jump_height 0: z=%v, want it to stay on the ground", g.P[0].Z)
		}
	}
}

func TestParalysisSlowsFromFullStopAndRecoversLinearly(t *testing.T) {
	cfg := DefaultConfig() // paralyze.recovery_time = 2
	g := duel(cfg, pichu, snorlax)
	g.paralyze(&g.P[1])
	if f := g.paralyzeFactor(&g.P[1]); f != 0 {
		t.Fatalf("factor at once = %v, want 0 (100%% slow)", f)
	}
	g.P[1].ParalyzeT = 1 // half recovered
	if f := g.paralyzeFactor(&g.P[1]); f < 0.49 || f > 0.51 {
		t.Fatalf("factor halfway = %v, want about 0.5", f)
	}
	g.P[1].ParalyzeT = 0
	if f := g.paralyzeFactor(&g.P[1]); f != 1 {
		t.Fatalf("factor recovered = %v, want 1", f)
	}
	// Re-paralyzing refreshes to full; recovery_time is configurable, 0 disables.
	g.P[1].ParalyzeT = 1
	g.paralyze(&g.P[1])
	if g.P[1].ParalyzeT != 2 {
		t.Fatalf("refreshed ParalyzeT = %v, want 2", g.P[1].ParalyzeT)
	}
	cfg.Paralyze.RecoveryTime = 0
	g2 := duel(cfg, pichu, snorlax)
	g2.paralyze(&g2.P[1])
	if g2.P[1].ParalyzeT != 0 {
		t.Fatalf("ParalyzeT = %v with recovery_time 0, want 0", g2.P[1].ParalyzeT)
	}
}

// The dash shoves the foe the way Pichu is moving (not away from its body), and the tail step keeps that
// direction instead of turning toward the foe.
func TestVoltTackleKnocksBackAlongDashAndTailKeepsDirection(t *testing.T) {
	cfg := DefaultConfig()
	g := voltGame(cfg)
	g.P[1].Y = g.P[0].Y + 20 // off to one side of the dash line
	x, y := g.P[1].X, g.P[1].Y
	g.P[0].In = Input{DX: 1, Skill: true}
	g.Step(dt)
	g.P[0].In = Input{}
	if p := g.P[1]; p.X != x+cfg.Pichu.VoltTackle.Knockback || p.Y != y {
		t.Fatalf("foe at (%v, %v), want pushed straight along the dash to (%v, %v)", p.X, p.Y, x+cfg.Pichu.VoltTackle.Knockback, y)
	}
	g.P[1].X, g.P[1].Y = 100, 100 // behind: the tail must not turn back for it
	for i := 0; i < 8; i++ {
		g.Step(dt)
	}
	if p := g.P[0]; p.VoltTailT == 0 || p.VoltTailX != 1 || p.VoltTailY != 0 {
		t.Fatalf("tail %v heading (%v, %v), want the dash's (1, 0)", p.VoltTailT, p.VoltTailX, p.VoltTailY)
	}
}

// The Volt Tackle is a plain press like Pikachu's Iron Tail: dragging the button (the right stick,
// CastX/CastY) never aims it. With no foe in sight it goes along the walking (left) stick, and with that
// stick let go, along the last direction it pointed; a foe in sight is locked onto only with the left
// stick let go, so pushing the left stick still dashes that way (sideways out of a threat).
func TestVoltTackleAimsLikePikachusIronTail(t *testing.T) {
	// A foe in sight (to the right) and the left stick let go: locked onto it, the drag ignored.
	g := voltGame(DefaultConfig())
	press(g, 0, Input{Skill: true, CastY: 1})
	if p := g.P[0]; p.DashT == 0 || p.DashX != 1 || p.DashY != 0 {
		t.Fatalf("foe in sight, stick let go: dash %v heading (%v, %v), want it locked onto the foe (1, 0)", p.DashT, p.DashX, p.DashY)
	}

	// A foe in sight but the left stick pushed the other way: the dash goes along the left stick.
	g = voltGame(DefaultConfig())
	press(g, 0, Input{Skill: true, DX: -1, AimX: -1, CastY: 1})
	if p := g.P[0]; p.DashT == 0 || p.DashX != -1 || p.DashY != 0 {
		t.Fatalf("foe in sight, stick pushed: dash %v heading (%v, %v), want along the left stick (-1, 0)", p.DashT, p.DashX, p.DashY)
	}

	// No foe in sight: along the left stick's exact direction, the drag ignored.
	g = voltGame(DefaultConfig())
	g.P[1].Unseen = true
	press(g, 0, Input{Skill: true, DY: 1, AimY: 1, CastX: 1})
	if p := g.P[0]; p.DashT == 0 || p.DashX != 0 || p.DashY != 1 {
		t.Fatalf("no foe in sight: dash %v heading (%v, %v), want along the left stick (0, 1)", p.DashT, p.DashX, p.DashY)
	}

	// No foe in sight and the left stick let go: the last direction it pointed (AimX/AimY), not the drag.
	g = voltGame(DefaultConfig())
	g.P[1].Unseen = true
	g.P[0].AimX, g.P[0].AimY = 0, -1
	press(g, 0, Input{Skill: true, CastX: 1})
	if p := g.P[0]; p.DashT == 0 || p.DashX != 0 || p.DashY != -1 {
		t.Fatalf("stick let go: dash %v heading (%v, %v), want the last stick direction (0, -1)", p.DashT, p.DashX, p.DashY)
	}
}
