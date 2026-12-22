package main

// The Eevee bot. On the ground: it closes in and runs the Quick Attack chain (a press for each blow), rams from a distance and raises Pounce's pillars when the foe stands where the
// first of them would. Once its ultimate is charged and the foe is near it turns Gigantamax, and then it hugs the foe from a distance, calls the stars down and kicks the sand up when
// the foe is in reach of the fans. It steps out of what it cannot stand in, and does nothing while a skill of its own has it rooted.
func (b *Bot) eevee(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	ev := g.cfg.Eevee
	if p.FrozenT > 0 || p.StunT > 0 || p.Held {
		return c.stay()
	}
	gm := p.gigantamax()
	if p.EvChain && p.EvPhase != 0 { // in a blow: a blow is already queued once a press is waiting; otherwise the next press is queued now
		in := c.stay()
		in.Skill = !p.EvQ && !gm
		return in
	}
	if p.PoChargeT > 0 || p.PoLeft > 0 || p.surfing() || p.SandT > 0 || p.StarT > 0 || p.UltT > 0 || p.EvFinLeft > 0 {
		return c.stay()
	}
	danger := f.Kind == rowlet && f.ArrowT > 0
	if p.GmaxT == 0 && p.Charge >= ev.Ultimate.Max && !danger && c.dist <= 700 && p.Z == 0 {
		in := c.stay()
		in.Ult = true
		return in
	}
	if th := c.th; th.kind != thNone && th.eta <= 0.5 { // it dodges only what is about to land: it has to be close to do anything
		return c.move(th.ax, th.ay)
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	if gm {
		gx := ev.Gigantamax
		in := c.stay()
		switch {
		case p.WaveCD == 0 && c.dist <= gx.Embrace.Distance*0.8 && c.dist >= 150 && !danger:
			in.Skill = true // Embrace first whenever it can reach: heavy damage and silence
		case p.WaveCD == 0 && !danger:
			return c.move(c.ux+tx*0.2, c.uy+ty*0.2) // close in (or back off) into Embrace range instead of spending the others
		case p.SandCD == 0 && c.dist <= gx.Sand.Length*0.9 && b.rng.Float64() < 0.4:
			in.Ram = true
		case p.StarCD == 0 && b.rng.Float64() < 0.6:
			in.Pounce = true
		default:
			return c.move(c.ux+tx*0.3, c.uy+ty*0.3)
		}
		return in
	}
	// Attack order: Quick Attack first (closing in for it rather than spending the others), then Pounce, then Ram.
	// The combo: Quick Attack's fourth blow paralyzes for 2s, so Pounce is guaranteed; Pounce pins the foe, so Ram lands too.
	pillars := ev.Pounce.PillarDistance - 40
	foePinned := f.ParalyzeT > 0.5 || f.BoundT > 0 || f.StunT > 0 || f.FrozenT > 0
	switch {
	case foePinned && p.PoCD == 0 && c.dist <= ev.Pounce.PillarDistance+2*ev.Pounce.PillarSpacing && !danger:
		in := c.stay()
		in.Pounce = true
		return in
	case foePinned && p.WaveCD == 0 && c.dist <= ev.Ram.Distance && !danger:
		in := c.stay()
		in.Ram = true
		return in
	case p.EvCD == 0 && !danger:
		if c.dist <= ev.Combo.LeapDistance[0]+ev.Combo.SideDistance[0] {
			in := c.stay()
			in.Skill = true
			return in
		}
		return c.move(c.ux+tx*0.2, c.uy+ty*0.2) // close in until Quick Attack can reach
	case p.PoCD == 0 && c.dist >= pillars && c.dist <= ev.Pounce.PillarDistance+2*ev.Pounce.PillarSpacing && !danger:
		in := c.stay()
		in.Pounce = true
		return in
	case p.WaveCD == 0 && c.dist <= ev.Ram.Distance*0.8 && c.dist >= 120 && !danger:
		in := c.stay()
		in.Ram = true
		return in
	case c.dist > ev.Combo.LeapDistance[0]:
		return c.move(c.ux+tx*0.2, c.uy+ty*0.2)
	}
	return c.move(tx, ty)
}
