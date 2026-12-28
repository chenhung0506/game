package main

// The Pikachu bot: it closes in and cuts in a chain, jumps out of the ground chain after the third cut (the foe is floating) to carry on with the air chain, and follows the
// five air cuts with the air spin's slam. The air chain hangs Pikachu at the height it was started from (or at the top of the jump, if it was still rising), so it waits to have
// come down to where the tail reaches the foe. The spin is kept for that combo; on the ground it is only used to knock a projectile away. It jumps out of the way of what is
// about to hit it.
func (b *Bot) pikachu(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	pk := g.cfg.Pikachu
	gr, ar, sp := pk.Combo.Ground, pk.Combo.Air, pk.Spin
	if p.FrozenT > 0 || p.StunT > 0 || p.Held {
		return c.stay()
	}
	if p.UltT > 0 {
		return c.stay()
	}
	if p.gigantamax() {
		return b.pikachuGmax(c)
	}
	// the change needs no range, and a broken gathering gives most of the charge back: only what is about to hit holds it off
	if _, has := g.cfg.ultimateOf(pikachu); has && p.GmaxT == 0 && p.Charge >= g.cfg.Pikachu.Ultimate.Max && (c.th.kind == thNone || c.th.eta > 0.35) && p.Z == 0 && !p.PkAir && p.TcT == 0 {
		in := c.stay()
		in.Ult = true
		return in
	}
	if p.spinning() { // only the steering is left: the top, or the fall, goes where the foe is
		return c.move(c.ux, c.uy)
	}
	canJump := p.PkJumpCD == 0 && p.Z == 0 && p.BoundT == 0
	if p.TcChain {
		in := c.stay() // no CastX/CastY: the cut goes at the nearest foe
		switch {
		case !p.TcAir && p.TcN == len(gr.Duration)-2 && p.TcT > 0 && canJump: // the third cut is under way: nothing is queued, so there is room to jump after it
		case !p.TcAir && p.TcN == len(gr.Duration)-1 && p.TcT == 0 && canJump && c.dist <= ar.Length+c.fr: // the foe floats: follow it up
			in.Jump = true
		case !p.TcQ: // the next cut
			in.Skill = true
		}
		return in
	}
	if th := c.th; th.kind != thNone && th.eta <= botHorizon {
		in := c.move(th.ax, th.ay)
		switch {
		case th.eta <= 0.35 && th.kind == thBall && p.Z == 0 && p.SpinCD == 0: // the top knocks it away
			in.Spin = true
		case th.eta <= 0.35 && th.kind != thChase && canJump:
			in.Jump = true
		}
		return in
	}
	if p.Z > 0 { // in the air: a chain if the foe is in its band, the slam if the foe is under it
		in := c.move(c.ux, c.uy)
		switch {
		case p.TcCD == 0 && c.dist <= ar.Length*0.8+c.fr && tailReaches(g, p, f):
			in.Skill = true
		case p.TcCD > 0 && p.SpinCD == 0 && c.dist <= sp.Air.Radius+c.fr+sp.Air.Speed*(sp.Air.HopDuration+sp.Air.RollDuration)*0.5:
			in.Spin = true
		}
		return in
	}
	// on the ground
	high := f.Z > gr.MaxHeight // out of reach of the ground cuts
	meleeR := gr.Length*0.8 + c.fr + gr.StepDistance[0]*0.5
	switch {
	case high && canJump && c.dist <= ar.Length+c.fr+100:
		in := c.move(c.ux, c.uy)
		in.Jump = true
		return in
	case !high && c.dist <= meleeR && p.TcCD == 0:
		in := c.stay()
		in.Skill = true
		return in
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case p.TcCD > 0 && c.dist < meleeR+100: // the chain is cooling down: not in the foe's face meanwhile
		return c.move(-c.ux+tx*0.5, -c.uy+ty*0.5)
	case c.dist > meleeR*0.8:
		return c.move(c.ux+tx*0.15, c.uy+ty*0.15)
	}
	return c.move(tx, ty)
}

// pikachuGmax plays the Gigantamax Pikachu: it spins when the foe is close, bounces onto one that is near, and rolls at one further off (or while the others cool down).
func (b *Bot) pikachuGmax(c *bctx) Input {
	gm := c.g.cfg.Pikachu.Gigantamax
	p := c.p
	in := c.move(c.ux, c.uy)
	switch {
	case p.spinning() || p.FallN > 0 || p.PkWindT > 0 || p.GolRollT > 0 || p.Z != 0:
	case p.SpinCD == 0 && c.dist <= gm.Spin.Ground.Radius+c.fr:
		in.Spin = true
	case p.PkJumpCD == 0 && c.dist <= gm.Jump.Radius[0]*3:
		in.Jump = true
	case p.GolRollCD == 0:
		in.Skill = true // the roll sets off along the stick, which points at the foe, and is steered at it from there
	}
	return in
}

// tailReaches says whether an air chain started now would reach f: the chain hangs Pikachu where it is (at the top of the jump if it is still rising). A foe no higher than the
// ground cuts reach is taken to be on the floor by the time the cut lands (the float of the third cut does not last).
func tailReaches(g *Game, p, f *Player) bool {
	combo := g.cfg.Pikachu.Combo
	hang := p.Z
	if p.VZ > 0 {
		hang += p.VZ * p.VZ / (2 * g.cfg.pikaGravity())
	}
	at := 0.0
	if f.Z > combo.Ground.MaxHeight {
		at = f.Z
	}
	return hang+combo.Air.MinHeight <= at-5 && at <= hang+combo.Air.MaxHeight
}
