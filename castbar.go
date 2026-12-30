package main

// The cast bar and the channel bar the page draws over a character. (A channel is also a skill that holds the character for its own duration: Thunder, the Hug's
// stars and sand, Sleep, Fly, the breaths, Bubble Beam, the Rock Tomb's wait, Roll, Shadow Sneak, Devour and the Comet Punch: the skill's own duration is the channel.)
//
// The cast bar (詠唱) is the gathering of a skill before it goes off (every skill's ring_duration, charge_time, charge_duration and the like): it fills from the
// left. The channel bar (引導) is the time a character is held in place after a skill went off (Thousand Volt's, Giant Vines' and Glaciate's channeling_duration, a
// recharge_duration): it runs out from the right. Neither is a state of its own: each reads the timer the skill already counts down, and takes the whole of it from the
// value the timer had when it began, so a skill that changes its own time (the Burst Punch's charge, cut by the combo punches) is drawn right, and a new skill with a
// wind-up only has to be listed here.

const (
	nCastBars = 19
	nChanBars = 21
)

// barTracks remembers, for each timer a bar can read, what it was last tick and what it was when it began.
type barTracks struct {
	cast [2][nCastBars]float64 // [0] the value last tick, [1] the whole of it
	chn  [2][nChanBars]float64
}

// castTimers lists the gathering timers of p that are running as a gathering now (a nil is not one), in a fixed order: that order is what the tracker keys on.
func (p *Player) castTimers() (t [nCastBars]*float64) {
	t = [nCastBars]*float64{&p.UltT, &p.BallT, &p.PunchT, &p.BeamT, &p.TailT, &p.ArrowT, &p.TwistT, &p.VineChargeT, &p.SurfT, &p.InfT, nil, &p.MegaT, &p.LpT, &p.BpT, &p.SlideChargeT, &p.SBallT, nil, &p.PoChargeT, &p.PhT}
	if p.TreePhase == treeSmash {
		t[10] = &p.TreeT // the other phases of the tree are the jump and the swing
	}
	if p.LickPhase == lickCharge {
		t[16] = &p.LickT
	}
	return t
}

// chanTimers lists the timers that hold p in place after the skill went off.
func (g *Game) chanTimers(i int) (t [nChanBars]*float64) {
	p := &g.P[i]
	t = [nChanBars]*float64{&p.GlaRootT, nil, nil, &p.VineRecT, &p.TwistRecT, &p.RechargeT, &p.PunchRecover, nil,
		nil, &p.StarT, &p.SandT, &p.SleepT, &p.FlyT, &p.BreathT, &p.BubbleT, &p.RockWait, &p.GolRollT, &p.SneakT, &p.DevourT, &p.CometT, &p.PsStormT}
	if p.ThunderLeft > 0 { // Thunder: the wait for the next bolt and the bolts after it
		p.thunderT = p.ThunderIn + float64(p.ThunderLeft-1)*g.cfg.Pichu.Thunder.Interval
		t[8] = &p.thunderT
	}
	if g.voltRooted(i) {
		t[1] = &p.VoltRootT
	}
	if g.giantRooted(i) {
		t[2] = &p.GvRootT
	}
	if p.LickPhase == lickRest {
		t[7] = &p.LickT
	}
	return t
}

// track returns the first timer that is running, with what is left and the whole of it. A timer that began (it was 0, or has gone up) takes its value as its whole.
func track(timers []*float64, prev, whole []float64) (left, total float64) {
	for n, t := range timers {
		v := 0.0
		if t != nil {
			v = *t
		}
		if v > prev[n]+1e-9 || prev[n] == 0 {
			whole[n] = v
		}
		prev[n] = v
		if v > 0 && left == 0 {
			left, total = v, whole[n]
		}
	}
	return left, total
}

// stepBars sets what the page draws for every character: the cast bar and the channel bar, each with what is left and the whole. It runs at the end of the tick.
func (g *Game) stepBars() {
	for i := range g.P {
		p := &g.P[i]
		if p.HP <= 0 {
			p.CastT, p.CastD, p.ChanT, p.ChanD = 0, 0, 0, 0
			continue
		}
		ct, nt := p.castTimers(), g.chanTimers(i)
		p.CastT, p.CastD = track(ct[:], p.bars.cast[0][:], p.bars.cast[1][:])
		p.ChanT, p.ChanD = track(nt[:], p.bars.chn[0][:], p.bars.chn[1][:])
	}
}
