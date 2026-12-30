package main

// The Mew bot. It keeps a middle distance and looks for the mark: Photon Geyser at where the foe is going, then Teleport to the marked foe for the black balls. Zen Headbutt
// goes straight at a foe within reach of it. A full charge with the foe near goes to Psystrike. When something is about to land it teleports out of the way, if it can.
func (b *Bot) mew(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	cfg := g.cfg.Mew
	if p.FrozenT > 0 || p.StunT > 0 || p.Held || p.ZenPhase != 0 || p.surfing() || p.UltT > 0 || p.PhT > 0 {
		return c.stay()
	}
	if p.PsStormT > 0 { // channelling Psystrike: it can only walk, so out of harm's way, else round the foe
		if c.th.kind != thNone {
			return c.move(c.th.ax, c.th.ay)
		}
		return c.move(-c.uy*b.strafe, c.ux*b.strafe)
	}
	if p.Charge >= cfg.Ultimate.Max && !p.airborne() && !p.JpFly && c.dist <= 600 && (c.th.kind == thNone || c.th.eta > cfg.Psystrike.RingDuration) {
		in := c.stay()
		in.Ult = true
		return in
	}
	marked := f.PsyT > 0 && f.PsyBy == c.me+1
	free := !p.airborne() && !p.JpFly
	if marked && p.MwCD == 0 && free { // the mark is the point of it all: go while it lasts
		in := c.stay()
		in.Skill = true
		return in
	}
	if th := c.th; th.kind != thNone && th.eta <= 0.5 {
		in := c.move(th.ax, th.ay)
		in.Skill = p.MwCD == 0 && free && (in.DX != 0 || in.DY != 0) // a hop along the way out
		return in
	}
	danger := f.Kind == rowlet && f.ArrowT > 0
	switch {
	case p.PhCD == 0 && free && !danger && c.dist <= 550 && b.rng.Float64() < 0.7:
		in := c.stay()
		in.Photon = true
		in.CastX, in.CastY = c.lead(cfg.Photon.ChargeTime + c.dist/cfg.Photon.Speed)
		return in
	case p.WaveCD == 0 && free && !danger && c.dist <= cfg.Headbutt.WaveLength*0.9 && b.rng.Float64() < 0.5:
		in := c.stay() // no stick: it charges straight at the foe
		in.Headbutt = true
		return in
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case c.dist > 420:
		return c.move(c.ux+tx*0.3, c.uy+ty*0.3)
	case c.dist < 200:
		return c.move(-c.ux+tx*0.5, -c.uy+ty*0.5)
	}
	return c.move(tx, ty)
}
