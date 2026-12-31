package main

import "math"

// The ultimate (Z): a third skill that starts every round locked and has to be charged (see Ultimate in config.go). Only the
// characters whose ultimate is written have one; the others' pads and keys stay as they were.
//
// Pichu's is Thousand Volt: a ring of bolts that fly out, then chase the foe, push it back where they touch it and all
// explode when terminal_time is up.

// gatheringBall is whether p is in the second half of a big skill's gathering (the black and white ball swelling: Thousand Volt's
// `ball_duration`, the Megaton Punch's): from there to the end it cannot be stunned or frozen.
func (g *Game) gatheringBall(p *Player) bool {
	switch p.Kind {
	case pichu:
		return p.UltT > 0 && p.UltT <= g.cfg.Pichu.ThousandVolt.BallDuration
	case ash:
		return p.MegaT > 0 && p.MegaT <= g.cfg.Ash.MegatonPunch.BallDuration
	case greninja:
		return p.UltT > 0 && p.UltT <= g.cfg.Greninja.GiantShuriken.ChargeDuration
	case golem:
		return p.FallN > 0 // the bounces: only the ring can be broken
	case pikachu:
		return p.FallN > 0 // the Gigantamax Pikachu's bounces, like the Golem's
	case mew:
		return p.PsStormT > 0 // the ball is up: only the ring can be broken
	case rowlet:
		return p.BirdDive || (p.UltT > 0 && p.UltT <= g.cfg.Rowlet.BraveBird.ChargeDuration)
	}
	return false
}

// inRing is whether p is in the `ring_duration` part of its ultimate's gathering: the part a stun, a freeze or a catch can still break.
func (g *Game) inRing(p *Player) bool {
	switch p.Kind {
	case pichu:
		return p.UltT > g.cfg.Pichu.ThousandVolt.BallDuration
	case ash:
		return p.MegaT > g.cfg.Ash.MegatonPunch.BallDuration
	case greninja:
		return p.UltT > g.cfg.Greninja.GiantShuriken.ChargeDuration
	case rowlet:
		return !p.BirdDive && p.UltT > g.cfg.Rowlet.BraveBird.ChargeDuration
	case snorlax, vulpix, chikorita, machamp, charizard, gengar, jigglypuff, gyarados, golem, pikachu, mew: // all their gathering is the ring
		return p.UltT > 0
	}
	return false
}

// refundRing gives slot i back most of its charge when its gathering is broken inside `ring_duration`: (1 - ring_interrupt_loss) x max, and the
// ultimate is not used up. Call it before the gathering state is cleared. With a loss of 1 nothing is given back. Every break is the same, a Surf wave or a Seismic Toss
// included.
func (g *Game) refundRing(i int) {
	p := &g.P[i]
	u, ok := g.cfg.ultimateOf(p.Kind)
	if !ok || !g.inRing(p) {
		return
	}
	if g.cfg.RingInterruptLoss >= 1 {
		return
	}
	p.Charge = u.Max * (1 - g.cfg.RingInterruptLoss)
	g.UltUsed[i] = false
}

// carried is whether slot i is held by a Gyarados's Surf wave or a Charizard's Seismic Toss: the two catches that break an ultimate's ring but not the rest of it.
func (g *Game) carried(i int) bool {
	if g.P[i].SurfBy > 0 || g.P[i].MetBy > 0 {
		return true
	}
	if !g.P[i].Held {
		return false
	}
	for c := range g.P {
		if q := &g.P[c]; q.Kind == charizard && (q.TossPhase == tossRise || q.TossPhase == tossFall) && g.tossVictim(c) == i {
			return true
		}
	}
	return false
}

// freeze and stun keep p frozen or stunned for at least d seconds, unless it is gathering its ball (see gatheringBall): then nothing
// happens. They say whether it took, for the callers that also show the freeze.
func (g *Game) freeze(p *Player, d float64) bool {
	if g.gatheringBall(p) {
		return false
	}
	p.FrozenT = math.Max(p.FrozenT, d)
	return true
}

func (g *Game) stun(p *Player, d float64) bool {
	if g.gatheringBall(p) {
		return false
	}
	p.StunT = math.Max(p.StunT, d)
	return true
}

// maxVoltBolts bounds the bolts of one cast, whatever the config says.
const maxVoltBolts = 40

// setManualAim turns 禁用自動攻擊 off or back on for this game. Only between matches, like setNoUltimate.
func (g *Game) setManualAim(on bool) { g.cfg.ManualAim = on }

// setNoUltimate turns ultimates off or back on for this game, with the full HP that goes with it (`hp_no_ultimate` or `hp`).
// Only between matches: the HP already on the field is not rescaled.
func (g *Game) setNoUltimate(on bool) {
	g.cfg.NoUltimate = on
	g.cfg.applyHPPercents()
}

// ultimateOf is the charge rule of a character's ultimate, and whether that character has one.
func (c Config) ultimateOf(kind int) (Ultimate, bool) {
	if c.NoUltimate { // nobody has one: no charge, no button, and the computer's never fills either
		return Ultimate{}, false
	}
	switch kind {
	case pichu:
		return c.Pichu.Ultimate, true
	case ash:
		return c.Ash.Ultimate, true
	case chikorita:
		return c.Chikorita.Ultimate, true
	case rowlet:
		return c.Rowlet.Ultimate, true
	case machamp:
		return c.Machamp.Ultimate, true
	case charizard:
		return c.Charizard.Ultimate, true
	case vulpix:
		return c.Vulpix.Ultimate, true
	case gengar:
		return c.Gengar.Ultimate, true
	case snorlax:
		return c.Snorlax.Ultimate, true
	case jigglypuff:
		return c.Jigglypuff.Ultimate, true
	case greninja:
		return c.Greninja.Ultimate, true
	case gyarados:
		return c.Gyarados.Ultimate, true
	case golem:
		return c.Golem.Ultimate, true
	case eevee:
		return c.Eevee.Ultimate, true
	case pikachu:
		return c.Pikachu.Ultimate, true
	case mew:
		return c.Mew.Ultimate, true
	}
	return Ultimate{}, false
}

// gainCharge fills every ultimate by what happened over this tick: time passing, the HP each character lost (hp0 is everyone's
// HP when the tick began, so every source of damage counts and none needs to say who dealt it) and the HP its foes lost.
func (g *Game) gainCharge(hp0 [maxSlots]int, dt float64) {
	for i := range hp0 {
		hp0[i] += g.hpAdj[i] // a change of form moved the HP without anyone being hurt
	}
	for i := range g.P {
		p := &g.P[i]
		u, ok := g.cfg.ultimateOf(p.Kind)
		if !ok || p.HP <= 0 || g.UltUsed[i] { // a character that has used its ultimate has no more charge to fill
			continue
		}
		gain := u.GainPerSecond * dt
		if lost := hp0[i] - p.HP; lost > 0 {
			gain += u.GainTaken * float64(lost)
		}
		for _, j := range g.foes(i) {
			if lost := hp0[j] - g.P[j].HP; lost > 0 {
				ult := min(g.ultLost[j], lost) // the part of it an ultimate did
				gain += u.GainDealt*float64(lost-ult) + u.GainUltDealt*float64(ult)
			}
		}
		p.Charge = math.Min(p.Charge+gain, u.Max)
	}
	g.ultLost, g.hpAdj = [maxSlots]int{}, [maxSlots]int{}
}

// stepUltimate runs Z for a character that has an ultimate: with a full charge the press empties the charge and starts the
// gathering, and when that is over the skill itself goes off. It says whether the character is rooted by the gathering.
func (g *Game) stepUltimate(i int, in Input, dt float64) ([]Event, bool) {
	p := &g.P[i]
	u, ok := g.cfg.ultimateOf(p.Kind)
	if ok && p.Kind == chikorita {
		return g.stepGiantCast(i, in, u, dt)
	}
	if ok && p.Kind == rowlet {
		return g.stepBraveBird(i, in, u, dt)
	}
	if ok && p.Kind == vulpix {
		return g.stepGlaciateCast(i, in, u, dt)
	}
	if ok && p.Kind == greninja {
		return g.stepGreninjaUltimate(i, in, u, dt)
	}
	if ok && p.Kind == snorlax {
		return g.stepSleep(i, in, u, dt)
	}
	if ok && p.Kind == mew {
		return g.stepPsystrike(i, in, u, dt)
	}
	if ok && p.Kind == golem {
		return g.stepRockFall(i, in, u, dt)
	}
	if ok && p.Kind == gyarados {
		return g.stepWhirlCast(i, in, u, dt)
	}
	if ok && (p.Kind == machamp || p.Kind == charizard || p.Kind == gengar || p.Kind == eevee || p.Kind == pikachu) {
		return g.stepGigantamax(i, in, u, dt)
	}
	if !ok || p.Kind != pichu { // Ash's is the Megaton Punch, started by stepMachamp
		return nil, false
	}
	if p.VoltRootT > 0 {
		if p.VoltRootT -= dt; p.VoltRootT < 1e-9 {
			p.VoltRootT = 0
		}
	}
	held := p.Kind == pichu && g.voltRooted(i) // the bolts it let go are still out, and channeling_duration is not over
	if p.UltT == 0 && in.Ult && p.Charge >= u.Max {
		p.Charge = 0
		p.UltT = g.cfg.Pichu.ThousandVolt.RingDuration + g.cfg.Pichu.ThousandVolt.BallDuration
		if p.VoltTailT > 0 {
			p.Z = 0 // the Iron Tail hop stops: it drops back to the ground
		}
		p.DashT, p.VoltTailT = 0, 0 // gathering roots Pichu at once
		if p.UltT == 0 {
			return g.thousandVolt(i), false
		}
	}
	if p.UltT <= 0 {
		return nil, held
	}
	if p.UltT -= dt; p.UltT < 1e-9 {
		p.UltT = 0
		return g.thousandVolt(i), true // rooted through the tick it goes off, free from the next
	}
	return nil, true
}

// liftUltimate flips Pichu up to jump_height while it gathers and keeps it there until its bolts are done, then lets it down. The rise and
// the fall each take ring_duration. A Pichu a Charizard holds is moved by the toss instead.
func (g *Game) liftUltimate(i int, dt float64) {
	p, tv := &g.P[i], g.cfg.Pichu.ThousandVolt
	if p.Kind != pichu || p.Held {
		return
	}
	want := 0.0
	if p.UltT > 0 || g.voltRooted(i) {
		want = tv.JumpHeight
		p.Lifted = true
	}
	if !p.Lifted {
		return
	}
	defer func() { p.Lifted = p.Z > 0 }()
	if tv.RingDuration <= 0 {
		p.Z = want
		return
	}
	step := tv.JumpHeight / tv.RingDuration * dt
	p.Z = math.Min(math.Max(want, p.Z-step), p.Z+step)
}

// thousandVolt lets the ring of bolts out round Pichu slot i.
func (g *Game) thousandVolt(i int) []Event {
	p, tv := &g.P[i], g.cfg.Pichu.ThousandVolt
	off := g.radius(i) + tv.Radius
	burst := new([maxSlots]bool) // which foes the explosions have hurt: all the bolts of a cast share it, so each foe is hurt once
	for n := 0; n < tv.Count && n < maxVoltBolts; n++ {
		a := 2 * math.Pi * float64(n) / float64(tv.Count)
		ux, uy := math.Cos(a), math.Sin(a)
		reach := math.Max(off, tv.RingRadius) // where the bolt ends its flight out
		g.Balls = append(g.Balls, Ball{K: ballVolt, Idx: n, Owner: i, Side: i + 1, X: p.X + ux*off, Y: p.Y + uy*off, AnchorX: math.Min(math.Max(p.X+ux*reach, 0), g.court.Length), AnchorY: math.Min(math.Max(p.Y+uy*reach, 0), g.court.Width), DX: ux, DY: uy, Left: math.Max(0, tv.RingRadius-off), HP: tv.HP, Life: tv.TerminalTime, Burst: burst})
	}
	p.VoltRootT = tv.ChannelingDuration // how long it stays rooted from here; with no channeling_duration the bar counts the longest the bolts last
	if p.VoltRootT == 0 {
		p.VoltRootT = tv.TerminalTime
	}
	return []Event{{T: "ult", X: p.X, Y: p.Y, R: tv.RingRadius, K: p.Kind}}
}

// voltRooted is whether Pichu slot i is held in place by its Thousand Volt: its bolts are out (rooted_while_bolts) and, if channeling_duration is set, that many seconds have not passed.
func (g *Game) voltRooted(i int) bool {
	tv := g.cfg.Pichu.ThousandVolt
	return g.P[i].Kind == pichu && tv.RootedWhileBolts && g.voltBoltsOut(i) && (tv.ChannelingDuration <= 0 || g.P[i].VoltRootT > 0)
}

// voltBoltsOut is whether slot i still has a Thousand Volt bolt in the air.
func (g *Game) voltBoltsOut(i int) bool {
	for _, b := range g.Balls {
		if b.K == ballVolt && b.Owner == i && b.HP > 0 {
			return true
		}
	}
	return false
}

// stepVoltBolt moves one Thousand Volt bolt, hurts the foe it touches and blows it up when its time is up. It says whether the bolt
// is still there.
func (g *Game) stepVoltBolt(b *Ball, dt float64) (bool, []Event) {
	defer g.ultimateDamage()()
	if b.HP <= 0 {
		return false, nil
	}
	tv := g.cfg.Pichu.ThousandVolt
	x0, y0 := b.X, b.Y
	if b.Left > 1e-9 { // still flying out
		step := math.Min(tv.SpreadSpeed*dt, b.Left)
		b.X, b.Y, b.Left = b.X+b.DX*step, b.Y+b.DY*step, b.Left-step
		b.X, b.Y = math.Min(math.Max(b.X, 0), g.court.Length), math.Min(math.Max(b.Y, 0), g.court.Width)
	} else { // straight at where the nearest foe is now, without overshooting it (or, with hunt_hp, at a big projectile of the foe's if there is one)
		foe := g.foeNearTo(b.Owner, b.X, b.Y)
		tx, ty := foe.X, foe.Y
		if prey := g.huntedBall(b, tv.HuntHP, tv.HuntRange); prey != nil {
			tx, ty = prey.X, prey.Y
		}
		dx, dy := tx-b.X, ty-b.Y
		if d := math.Hypot(dx, dy); d > 1e-9 {
			step := math.Min(d, tv.FollowSpeed*dt)
			b.DX, b.DY = dx/d, dy/d
			b.X, b.Y = b.X+b.DX*step, b.Y+b.DY*step
		}
	}
	b.FoeCD = hitCDTick(b.FoeCD, dt)
	if b.FoeCD <= 1e-9 && (!b.Hit || tv.RehitInterval > 0) {
		if foe, ok := g.touchedFoe(b.Owner, func(f *Player, rad float64) bool {
			return tv.Reach.hits(f) && segDist(f.X, f.Y, x0, y0, b.X, b.Y) <= tv.Radius+rad
		}); ok {
			b.Hit, b.FoeCD = true, hitCDNext(b.FoeCD, tv.RehitInterval)
			g.hit(foe, tv.ContactDamage)
			g.knockBack(b.X, b.Y, foe, tv.Knockback, b.DX, b.DY)
			b.Hits++
		}
	}
	// A pillar, stone or rock of the foe's it touches loses the bolt's contact damage, and the touch counts toward hits_to_explode like one on a foe; the bolt flies on.
	b.SolidCD = hitCDTick(b.SolidCD, dt)
	if b.SolidCD <= 1e-9 && (!b.SolidHit || tv.RehitInterval > 0) {
		touched := false
		for k := range g.Balls {
			if s := &g.Balls[k]; solid(s.K) && s.HP > 0 && !s.Wait && g.side(s.Owner) != g.side(b.Owner) && segDist(s.X, s.Y, x0, y0, b.X, b.Y) <= tv.Radius+g.ballRadius(s) {
				s.HP -= tv.ContactDamage
				touched = true
			}
		}
		if touched {
			b.SolidHit, b.SolidCD = true, hitCDNext(b.SolidCD, tv.RehitInterval)
			b.Hits++
		}
	}
	if b.Life -= dt; b.Life > 1e-9 && !(tv.HitsToExplode > 0 && b.Hits >= tv.HitsToExplode) {
		return true, nil
	}
	for _, j := range g.foes(b.Owner) {
		if foe := &g.P[j]; !b.Burst[j] && tv.Reach.hits(foe) && math.Hypot(foe.X-b.X, foe.Y-b.Y) <= tv.ExplosionRadius+g.radius(j) {
			b.Burst[j] = true
			g.hit(foe, tv.ExplosionDamage)
		}
	}
	return false, []Event{{T: "voltburst", X: b.X, Y: b.Y, R: tv.ExplosionRadius}}
}

// huntedBall is the projectile of a foe a Thousand Volt bolt goes after before the foe itself: the nearest one with at least minHP HP that is not a standing pillar or stone (nothing
// when minHP is 0, or when none is within rng of the bolt, rng 0 meaning anywhere).
func (g *Game) huntedBall(bolt *Ball, minHP int, rng float64) *Ball {
	if minHP <= 0 {
		return nil
	}
	var best *Ball
	bestD := math.MaxFloat64
	for j := range g.Balls {
		o := &g.Balls[j]
		if o.HP < minHP || o.Wait || solid(o.K) || g.side(o.Owner) == g.side(bolt.Owner) || (o.K == ballFirebird && o.Phase == birdCalled) { // (a bird still being called cannot be hurt)
			continue
		}
		if d := math.Hypot(o.X-bolt.X, o.Y-bolt.Y); d < bestD && (rng <= 0 || d <= rng) {
			best, bestD = o, d
		}
	}
	return best
}
