package main

import "math"

// Machamp's and Charizard's ultimate (Z): once the charge is full, the press empties it and the character becomes its Gigantamax self for `<character>.gigantamax.duration`
// seconds. It is still the same character (the same Kind, skills and keys), with its own max_hp, walk_speed and radius. Machamp has its own numbers for the Uppercut, the
// Comet Punch and a Lightning Punch (see GigantamaxCfg, brawlerP); Charizard for its three skills, Fly, Fire Breath and Seismic Toss (see CharizardGmaxCfg, charizardP).
// The HP is scaled to the new maximum, and back when it is over.

// gmaxStats is what a Gigantamax form changes about its body.
type gmaxStats struct {
	MaxHP     int
	WalkSpeed float64
	Radius    float64
	Duration  float64
	Charge    float64 // seconds of gathering before the change
}

// gigantamaxOf is the body of a character's Gigantamax form, and whether the character has one.
func (c Config) gigantamaxOf(kind int) (gmaxStats, bool) {
	switch kind {
	case machamp:
		gm := c.Machamp.Gigantamax
		return gmaxStats{gm.MaxHP, gm.WalkSpeed, gm.Radius, gm.Duration, gm.RingDuration}, true
	case charizard:
		gm := c.Charizard.Gigantamax
		return gmaxStats{gm.MaxHP, gm.WalkSpeed, gm.Radius, gm.Duration, gm.RingDuration}, true
	case gengar:
		gm := c.Gengar.Gigantamax
		return gmaxStats{gm.MaxHP, gm.WalkSpeed, gm.Radius, gm.Duration, gm.RingDuration}, true
	case eevee:
		gm := c.Eevee.Gigantamax
		return gmaxStats{gm.MaxHP, gm.WalkSpeed, gm.Radius, gm.Duration, gm.RingDuration}, true
	case pikachu:
		gm := c.Pikachu.Gigantamax
		return gmaxStats{gm.MaxHP, gm.WalkSpeed, gm.Radius, gm.Duration, gm.RingDuration}, true
	}
	return gmaxStats{}, false
}

// CharizardSkills are the numbers Charizard's three skills run on: its own, or the Gigantamax Charizard's.
type CharizardSkills struct {
	Fly         FlyCfg
	FireBreath  FireBreathCfg
	SeismicToss SeismicTossCfg
	Inferno     InfernoCfg // the Gigantamax Charizard's, in place of Fly (the zero value for Charizard itself)
}

// charizardP is the numbers p (a Charizard) plays by right now.
func (g *Game) charizardP(p *Player) CharizardSkills {
	if p.gigantamax() {
		gm := g.cfg.Charizard.Gigantamax
		return CharizardSkills{g.cfg.Charizard.Fly, gm.FireBreath, SeismicTossCfg{}, gm.Inferno} // it does not fly: the main button is the Inferno
	}
	cz := g.cfg.Charizard
	return CharizardSkills{cz.Fly, cz.FireBreath, cz.SeismicToss, InfernoCfg{}}
}

// fireBreathOf is the fire ball numbers of a fire ball: a ball breathed out by a Gigantamax Charizard keeps the Gigantamax numbers after it has changed back.
func (g *Game) fireBreathOf(ult bool) FireBreathCfg {
	if ult {
		return g.cfg.Charizard.Gigantamax.FireBreath
	}
	return g.cfg.Charizard.FireBreath
}

// rescaleHP changes slot i's HP in proportion to a change of its maximum (from `before` to what it is now), keeping at least 1.
func (g *Game) rescaleHP(i, before int) {
	p := &g.P[i]
	was := p.HP
	p.HP = min(g.maxHP(i), max(1, int(math.Round(float64(p.HP)*float64(g.maxHP(i))/float64(before)))))
	g.hpAdj[i] += p.HP - was // not damage and not healing: the charge does not count it (gainCharge)
}

// stepGigantamax runs Z for Machamp and Charizard: it starts the transformation when the charge is full and nothing else is going on, and ends it when its time is up.
func (g *Game) stepGigantamax(i int, in Input, u Ultimate, dt float64) ([]Event, bool) {
	p := &g.P[i]
	if p.GmaxT > 0 {
		before := g.maxHP(i) // taken while it is still Gigantamax: the tick that takes off the last of the time can leave GmaxT at (or a hair under) zero
		if p.GmaxT -= dt; p.GmaxT < 1e-9 {
			p.GmaxT = 0
			g.rescaleHP(i, before)
			if p.Kind == gengar {
				g.endGengarGmax(p) // the tongue and the devouring stop with it
			}
			if p.Kind == eevee {
				g.dropSurf(i) // a hug that is still running lets go (what it carries falls)
				p.EvEmb = false
			}
			if p.Kind == pikachu {
				g.endPikaGmax(i)
			}
			return []Event{{T: "gmaxend", X: p.X, Y: p.Y, R: g.radius(i), K: p.Kind}}, false
		}
		return nil, false
	}
	gm, _ := g.cfg.gigantamaxOf(p.Kind)
	if p.UltT > 0 { // gathering: rooted until the time is up (a stun, a freeze or a catch ends it, see Step), and then it changes
		if p.UltT -= dt; p.UltT >= 1e-9 {
			return nil, true
		}
		p.UltT = 0
		return g.becomeGigantamax(i, gm), false
	}
	busy := p.TreePhase != treeNone || p.CometT > 0 || p.MegaT > 0 || p.MegaJT > 0 || p.KickPhase != kickNone || p.UpPhase != upNone || p.LpT > 0 ||
		p.Z != 0 || p.Held || p.FrozenT > 0 || p.StunT > 0 ||
		p.TossPhase != tossNone || p.FlyT > 0 || p.BreathT > 0 || p.InfT > 0 || // Charizard: in a toss, a flight, a breath or calling its bird
		p.SneakT > 0 || p.SBallT > 0 || p.LickPhase != lickNone || // Gengar: under the ground, charging a Shadow Ball or licking
		p.EvPhase != 0 || p.PoLeft > 0 || p.PoChargeT > 0 || p.surfing() || p.EvFinLeft > 0 || // Eevee: in a leap, a pounce, a ram
		p.Kind == pikachu && (p.TcT > 0 || p.spinning() || p.PkAir) // Pikachu: in a cut, a spin or a jump
	if !in.Ult || p.Charge < u.Max || busy {
		return nil, false
	}
	p.Charge = 0
	if gm.Charge > 0 {
		p.UltT = gm.Charge
		return nil, true
	}
	return g.becomeGigantamax(i, gm), false
}

// becomeGigantamax makes p its Gigantamax self for the whole of its time, scaling its HP to the new maximum.
func (g *Game) becomeGigantamax(i int, gm gmaxStats) []Event {
	p := &g.P[i]
	before := g.maxHP(i)
	if p.Kind == pikachu && p.TcChain {
		p.endTail(g.cfg.Pikachu.Combo.Cooldown)
	}
	p.GmaxT = gm.Duration
	g.rescaleHP(i, before)
	return []Event{{T: "gmax", X: p.X, Y: p.Y, R: g.radius(i), K: p.Kind}}
}
