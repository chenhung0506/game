package main

import "math"

// gravity_scale (Config.GravityScale) is how strong gravity is, for everything that falls or is jumped by a parabola: 1 = as designed, lower = floatier.
// Jumps and flights keep their heights and distances and only take longer (by 1 / sqrt(scale)). Jigglypuff is left out: its skills, and the foes they
// throw, fly by jigglypuff.gravity / self_gravity and its own jump's numbers.

// fallTime is the seconds a body thrown up (or let go by a tornado) takes to come down: twirlFallTime at a scale of 1.
func (c Config) fallTime() float64 { return twirlFallTime / math.Sqrt(c.GravityScale) }

// pounceCfg is Eevee's Pounce with the gravity of the foes it kicks scaled.
func (g *Game) pounceNow() pounceCfg {
	po := g.cfg.Eevee.Pounce
	po.FoeGravity *= g.cfg.GravityScale
	return po
}
