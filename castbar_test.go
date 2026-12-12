package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestThousandVoltCastBarFillsThenTheChannelBarRunsOut(t *testing.T) {
	cfg := DefaultConfig()
	tv := &cfg.Pikachu.ThousandVolt
	tv.RingDuration, tv.BallDuration, tv.RootedWhileBolts, tv.ChannelingDuration = 0.6, 0.4, true, 1.5
	g := duel(cfg, pikachu, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].Charge = cfg.Pikachu.Ultimate.Max
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	p := &g.P[0]
	if math.Abs(p.CastD-1) > dt+1e-9 || p.CastT <= 0 || p.CastT > p.CastD {
		t.Fatalf("cast bar %v of %v, want a gathering of the whole 1s", p.CastT, p.CastD)
	}
	was := p.CastT
	steps(g, 5)
	if p.CastT >= was || p.CastD != 1 && math.Abs(p.CastD-1) > dt+1e-9 {
		t.Fatalf("cast bar should drain toward the cast: %v then %v of %v", was, p.CastT, p.CastD)
	}
	steps(g, secs(1)) // the gathering is over: the channel begins
	if p.CastT != 0 || p.ChanT <= 0 || math.Abs(p.ChanD-1.5) > 1e-6 {
		t.Fatalf("cast %v channel %v of %v, want no cast and a channel of channeling_duration", p.CastT, p.ChanT, p.ChanD)
	}
	x := p.X
	g.P[0].In = Input{DX: 1}
	steps(g, secs(1))
	if p.X != x {
		t.Fatal("Pikachu walked inside channeling_duration")
	}
	steps(g, secs(0.7)) // 1.7s after the bolts went out: channeling_duration (1.5s) is over, though the bolts live 3s
	if p.ChanT != 0 || !g.voltBoltsOut(0) {
		t.Fatalf("channel %v, bolts out %v: want the bar gone with the bolts still flying", p.ChanT, g.voltBoltsOut(0))
	}
	if g.P[0].In = (Input{DX: 1}); true {
		steps(g, 3)
	}
	if p.X == x {
		t.Fatal("Pikachu is still rooted after channeling_duration")
	}
}

func TestThousandVoltWithoutChannelingDurationIsRootedUntilTheBoltsAreGone(t *testing.T) {
	cfg := DefaultConfig()
	tv := &cfg.Pikachu.ThousandVolt
	tv.RingDuration, tv.BallDuration, tv.RootedWhileBolts, tv.ChannelingDuration = 0.1, 0.1, true, 0
	g := duel(cfg, pikachu, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].Charge = cfg.Pikachu.Ultimate.Max
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	steps(g, secs(0.4))
	if !g.voltRooted(0) || g.P[0].ChanD != tv.TerminalTime {
		t.Fatalf("rooted %v channel of %v, want rooted with a bar of terminal_time", g.voltRooted(0), g.P[0].ChanD)
	}
}

func TestGiantVinesChannelingDurationFreesChikoritaWhileTheVinesStillFall(t *testing.T) {
	cfg := DefaultConfig()
	gv := &cfg.Chikorita.GiantVines
	gv.RingDuration, gv.ChannelingDuration = 0.5, 1
	g := duel(cfg, chikorita, snorlax)
	g.P[1].X, g.P[1].Y = 1900, 900
	g.P[0].Charge = cfg.Chikorita.Ultimate.Max
	g.P[0].In = Input{Ult: true}
	g.Step(dt)
	g.P[0].In = Input{}
	if p := &g.P[0]; p.CastT <= 0 || math.Abs(p.CastD-0.5) > dt+1e-9 {
		t.Fatalf("cast %v of %v, want the ring_duration gathering", p.CastT, p.CastD)
	}
	steps(g, secs(0.6))
	p := &g.P[0]
	if p.ChanT <= 0 || math.Abs(p.ChanD-1) > 1e-6 || !g.giantRooted(0) {
		t.Fatalf("channel %v of %v rooted %v, want a channel of channeling_duration", p.ChanT, p.ChanD, g.giantRooted(0))
	}
	steps(g, secs(1.1))
	if !g.giantOut(0) || g.giantRooted(0) || p.ChanT != 0 {
		t.Fatalf("vines out %v rooted %v channel %v, want it free with the vines still coming", g.giantOut(0), g.giantRooted(0), p.ChanT)
	}
	x := p.X
	g.P[0].In = Input{DX: 1}
	steps(g, 3)
	if p.X == x {
		t.Fatal("Chikorita could not walk after channeling_duration")
	}
}

func TestGlaciateShowsItsGatheringAndItsRootTime(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Vulpix.Glaciate.RingDuration, cfg.Vulpix.Glaciate.ChannelingDuration = 0.5, 2
	g := glaGame(cfg)
	g.P[0].Charge = cfg.Vulpix.Ultimate.Max
	gpress(g, Input{Ult: true})
	p := &g.P[0]
	if p.CastT <= 0 || math.Abs(p.CastD-0.5) > dt+1e-9 {
		t.Fatalf("cast %v of %v", p.CastT, p.CastD)
	}
	steps(g, secs(0.6))
	if p.CastT != 0 || p.ChanT <= 0 || math.Abs(p.ChanD-1.5) > dt+1e-9 {
		t.Fatalf("cast %v channel %v of %v, want the rest of channeling_duration (2 - 0.5)", p.CastT, p.ChanT, p.ChanD)
	}
	steps(g, secs(2))
	if p.ChanT != 0 {
		t.Fatalf("channel %v left after channeling_duration", p.ChanT)
	}
}

func TestCastBarFollowsATimerThatChangesItsWholeAndIsGoneWhenItIsBroken(t *testing.T) {
	g := duel(DefaultConfig(), pikachu, snorlax)
	g.P[0].BallT = 0.9 // an Electro Ball gathering
	g.Step(dt)
	if g.P[0].CastD < 0.85 || g.P[0].CastD > 0.95 {
		t.Fatalf("whole %v", g.P[0].CastD)
	}
	g.P[0].BallT = 0
	g.Step(dt)
	if g.P[0].CastT != 0 || g.P[0].CastD != 0 {
		t.Fatalf("bar %v of %v after the gathering ended", g.P[0].CastT, g.P[0].CastD)
	}
}

func TestSnapshotCarriesTheBars(t *testing.T) {
	g := duel(DefaultConfig(), pikachu, snorlax)
	g.P[0].CastT, g.P[0].CastD, g.P[0].ChanT, g.P[0].ChanD = 1, 2, 3, 4
	b, _ := json.Marshal(g.P)
	for _, k := range []string{`"cst":`, `"csd":`, `"cht":`, `"chd":`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("snapshot lacks %s", k)
		}
	}
}

func TestChannelingDurationsAreChecked(t *testing.T) {
	for name, f := range map[string]func(*Config){
		"volt":  func(c *Config) { c.Pikachu.ThousandVolt.ChannelingDuration = -1 },
		"vines": func(c *Config) { c.Chikorita.GiantVines.ChannelingDuration = -1 },
	} {
		c := DefaultConfig()
		f(&c)
		if c.validate() == nil {
			t.Errorf("%s: a negative channeling_duration should be refused", name)
		}
	}
}

func TestSkillsThatRunForTheirOwnDurationAreChannels(t *testing.T) {
	cfg := DefaultConfig()
	for name, tc := range map[string]struct {
		kind int
		set  func(p *Player)
		want float64
	}{
		"sleep":     {snorlax, func(p *Player) { p.SleepT = 3 }, 3},
		"fly":       {charizard, func(p *Player) { p.FlyT = 2 }, 2},
		"breath":    {charizard, func(p *Player) { p.BreathT = 1.5 }, 1.5},
		"bubble":    {magikarp, func(p *Player) { p.BubbleT = 1.2 }, 1.2},
		"rock tomb": {golem, func(p *Player) { p.RockWait = 0.8 }, 0.8},
		"roll":      {golem, func(p *Player) { p.GolRollT = 2.5 }, 2.5},
		"sneak":     {gengar, func(p *Player) { p.SneakT = 2 }, 2},
		"devour":    {gengar, func(p *Player) { p.DevourT = 4 }, 4},
		"comet":     {machamp, func(p *Player) { p.CometT = 1 }, 1},
		"stars":     {eevee, func(p *Player) { p.StarT = 1.6 }, 1.6},
		"sand":      {eevee, func(p *Player) { p.SandT = 1.1 }, 1.1},
	} {
		g := duel(cfg, tc.kind, snorlax)
		tc.set(&g.P[0])
		g.stepBars()
		if p := g.P[0]; math.Abs(p.ChanD-tc.want) > 1e-9 || p.ChanT != tc.want || p.CastT != 0 {
			t.Errorf("%s: channel %v of %v, cast %v, want a channel of %v", name, p.ChanT, p.ChanD, p.CastT, tc.want)
		}
	}
	g := duel(cfg, pikachu, snorlax)
	th := cfg.Pikachu.Thunder
	g.P[0].ThunderLeft, g.P[0].ThunderIn = th.Strikes, th.Delay
	g.stepBars()
	if want := th.Delay + float64(th.Strikes-1)*th.Interval; math.Abs(g.P[0].ChanD-want) > 1e-9 {
		t.Errorf("thunder: channel of %v, want %v (the delay and the gaps between the bolts)", g.P[0].ChanD, want)
	}
}
