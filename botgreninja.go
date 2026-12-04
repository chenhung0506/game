package main

// The Greninja bot: it stays a middling way off and throws water shurikens as soon as they are ready, splits when it has few clones (the clones throw and slash with it), slashes through
// the foe when close enough to reach it, and lets the giant shuriken go when it is charged and the foe is within its flight. Anything it cannot walk out of it slashes or splits out of.
func (b *Bot) greninja(c *bctx) Input {
	g, p := c.g, c.p
	gn := g.cfg.Greninja
	if p.FrozenT > 0 || p.StunT > 0 || p.Held || p.ParalyzeT > 0 || p.UltT > 0 || p.GrDash > 0 {
		return c.stay()
	}
	if p.Charge >= gn.Ultimate.Max && c.dist <= 900 { // the giant shurikens fly straight at the foe and burst on it
		in := c.stay()
		in.Ult = true
		return in
	}
	if th := c.th; th.kind != thNone && th.eta <= botHorizon {
		in := c.move(th.ax, th.ay)
		if th.eta <= 0.3 && p.GrSplitCD == 0 {
			in.Clone = true // it lands somewhere else, with clones about it
		}
		return in
	}
	in := c.stay()
	switch {
	case p.GrXCD == 0 && c.dist <= gn.XSlash.Distance*0.75 && b.rng.Float64() < 0.6:
		in = c.move(c.ux, c.uy) // the slash goes the way the stick points (8 ways): through the foe
		in.Skill = true
		return in
	case p.GrStarCD == 0 && c.dist <= 900:
		in.Star = true
		return in
	case p.GrSplitCD == 0 && g.clonesOf(c.me) < 2 && c.dist <= 700:
		in.Clone = true
		return in
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case c.dist > 520:
		return c.move(c.ux+tx*0.2, c.uy+ty*0.2)
	case c.dist < 220 && p.GrXCD > 0:
		return c.move(-c.ux+tx*0.5, -c.uy+ty*0.5)
	}
	return c.move(tx, ty)
}
