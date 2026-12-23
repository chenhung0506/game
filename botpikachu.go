package main

// The Pikachu bot: it closes in and cuts in a chain, jumps out of the ground chain after the third cut (the foe is floating) to carry on with the air chain, spins when the foe is
// close and the chain is cooling down, and in the air comes down with the spin's slam. It jumps out of the way of what is about to hit it.
func (b *Bot) pikachu(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	pk := g.cfg.Pikachu
	gr, ar, sp := pk.Combo.Ground, pk.Combo.Air, pk.Spin
	if p.FrozenT > 0 || p.StunT > 0 || p.Held {
		return c.stay()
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
		if th.eta <= 0.35 && th.kind != thChase && canJump {
			in.Jump = true
		}
		return in
	}
	if p.Z > 0 { // in the air: a chain if the foe is in its band, the slam if the foe is under it
		in := c.move(c.ux, c.uy)
		switch {
		case p.TcCD == 0 && c.dist <= ar.Length*0.8+c.fr && f.Z >= p.Z+ar.MinHeight && f.Z <= p.Z+ar.MaxHeight:
			in.Skill = true
		case p.SpinCD == 0 && c.dist <= sp.Air.Radius+c.fr+sp.Air.Speed*(sp.Air.HopDuration+sp.Air.RollDuration)*0.5:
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
	case p.SpinCD == 0 && f.Z <= sp.Ground.MaxHeight && c.dist <= sp.Ground.Radius+c.fr+40:
		in := c.move(c.ux, c.uy)
		in.Spin = true
		return in
	case canJump && p.SpinCD == 0 && c.dist > meleeR && c.dist <= sp.Air.Radius+c.fr+150 && b.rng.Float64() < 0.15: // jump in for the slam
		in := c.move(c.ux, c.uy)
		in.Jump = true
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
