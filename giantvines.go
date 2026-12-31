package main

import "math"

// Chikorita's ultimate, Giant Vines (see GiantVines in config.go): a thick vine runs underground after the foe, and where it surfaces
// a ring of giant vines bursts out of the ground and brings itself down on the foe one after another, like a ring of Tree Slams that
// are all trunk and no canopy.

// maxGiantVines bounds the vines of one cast, whatever the config says.
const maxGiantVines = 40

// What a giant vine is doing (Ball.Phase).
const (
	vineWait  = iota // still underground, waiting for its turn (Ball.Delay)
	vineUp           // standing up, locked on the foe, its shape on the ground
	vineSwing        // coming down
	vineLie          // lying where it landed, until it is gone
)

// giantOut is whether slot i is still in the middle of a Giant Vines: its head is running or a vine has yet to land. It cannot move meanwhile.
func (g *Game) giantOut(i int) bool {
	for _, b := range g.Balls {
		if b.Owner == i && (b.K == ballGiantHead || (b.K == ballGiantVine && b.Phase != vineLie)) {
			return true
		}
	}
	return false
}

// giantRooted is whether slot i is held in place by its Giant Vines: they are out and, if channeling_duration is set, that many seconds have not passed since the head went out.
func (g *Game) giantRooted(i int) bool {
	return g.giantOut(i) && (g.cfg.Chikorita.GiantVines.ChannelingDuration <= 0 || g.P[i].GvRootT > 0)
}

// slow slows p by the share k of its walking speed for at least d seconds (nothing happens for d <= 0). Slows do not add up: while it lasts
// the strongest of them counts.
func (g *Game) slow(p *Player, d, k float64) {
	if d <= 0 {
		return
	}
	p.SlowT, p.SlowK = math.Max(p.SlowT, d), math.Max(p.SlowK, k)
}

// vineHits is whether a body of radius r at (bx, by) touches a giant vine standing at (x, y) and pointing along the unit vector (ux, uy): the
// shape of a root, `w0` wide where it comes out of the ground and `w1` wide at its tip, `length` away.
func vineHits(x, y, ux, uy, bx, by, r, length, w0, w1 float64) bool {
	t, s := (bx-x)*ux+(by-y)*uy, -(bx-x)*uy+(by-y)*ux // along the root, and across it
	if t >= 0 && t <= length && math.Abs(s) <= (w0+(w1-w0)*t/length)/2 {
		return true
	}
	a, b, c, d := [2]float64{0, -w0 / 2}, [2]float64{length, -w1 / 2}, [2]float64{length, w1 / 2}, [2]float64{0, w0 / 2}
	for _, e := range [4][2][2]float64{{a, b}, {b, c}, {c, d}, {d, a}} {
		if segDist(t, s, e[0][0], e[0][1], e[1][0], e[1][1]) <= r {
			return true
		}
	}
	return false
}

// stepGiantCast is Chikorita's Z: with a full charge, and nothing else going on, the press empties the charge, Chikorita stands rooted gathering for
// `ring_duration` (Player.UltT; a stun, a freeze or a catch ends it, see Step) and then the head goes out. It says whether Chikorita is rooted by the skill this tick.
func (g *Game) stepGiantCast(i int, in Input, u Ultimate, dt float64) ([]Event, bool) {
	p := &g.P[i]
	if p.GvRootT > 0 {
		if p.GvRootT -= dt; p.GvRootT < 1e-9 {
			p.GvRootT = 0
		}
	}
	if p.UltT > 0 {
		if p.UltT -= dt; p.UltT >= 1e-9 {
			return nil, true
		}
		p.UltT = 0
		return g.sendGiantHead(i), true
	}
	out := g.giantOut(i)
	if out || !in.Ult || p.Charge < u.Max || p.LeafPhase != leafNone || p.vineBusy() || p.Z != 0 || p.Held {
		return nil, g.giantRooted(i)
	}
	if !g.spotCast(i, in, g.cfg.Chikorita.GiantVines.AimRange) { // a foe hidden in grass has to be aimed at by hand
		return nil, false
	}
	p.Charge = 0
	if rd := g.cfg.Chikorita.GiantVines.RingDuration; rd > 0 {
		p.UltT = rd
		return nil, true
	}
	return g.sendGiantHead(i), true
}

// sendGiantHead sends the thick vine out under the ground, toward the nearest foe.
func (g *Game) sendGiantHead(i int) []Event {
	p := &g.P[i]
	tx, ty, _ := g.homeOn(i, p.X, p.Y)
	if p.UltSpotted {
		tx, ty = p.UltSpotX, p.UltSpotY
	}
	dx, dy := unit(tx-p.X, ty-p.Y)
	if dx == 0 && dy == 0 {
		dx, dy = float64(p.FX), float64(p.FY)
		dx, dy = unit(dx, dy)
	}
	gv := g.cfg.Chikorita.GiantVines
	if p.GvRootT = gv.ChannelingDuration; p.GvRootT == 0 { // no channeling_duration: the bar counts the longest the whole thing can take
		p.GvRootT = gv.TerminalTime + gv.SpreadTime + float64(max(gv.Count-1, 0))*gv.Interval + gv.ChargeDuration + gv.SwingDuration
	}
	g.Balls = append(g.Balls, Ball{K: ballGiantHead, Owner: i, Side: i + 1, X: p.X, Y: p.Y, DX: dx, DY: dy, Life: g.cfg.Chikorita.GiantVines.TerminalTime, Aimed: p.UltSpotted, Chase: p.UltChase, AnchorX: tx, AnchorY: ty})
	return []Event{{T: "gvcast", X: p.X, Y: p.Y, K: p.Kind}}
}

// stepGiantHead runs the thick vine under the ground: straight at the nearest foe, never past it. It surfaces at the foe, once it touches it,
// or where it is when its time is up; then the vines are born (the second result) and the head is gone.
func (g *Game) stepGiantHead(b *Ball, dt float64) (alive bool, born []Ball, events []Event) {
	gv := g.cfg.Chikorita.GiantVines
	tx, ty, foe := g.homeOn(b.Owner, b.X, b.Y)
	if b.Aimed && !b.Chase { // to the spot chosen, whoever is where (under 禁用自動攻擊 the spot is only where it starts, and it hunts from there)
		tx, ty = b.AnchorX, b.AnchorY
	}
	dx, dy := tx-b.X, ty-b.Y
	d := math.Hypot(dx, dy)
	if d > 1e-9 {
		step := math.Min(d, gv.FollowSpeed*dt)
		b.DX, b.DY = dx/d, dy/d
		b.X, b.Y = b.X+b.DX*step, b.Y+b.DY*step
	}
	cx, cy := b.X, b.Y
	touched := (!b.Aimed || b.Chase) && gv.Reach.hits(foe) && math.Hypot(foe.X-b.X, foe.Y-b.Y) <= gv.HeadRadius+g.radius(g.slotOf(foe))
	arrived := ((b.Aimed && !b.Chase) || foe.Unseen) && math.Hypot(tx-b.X, ty-b.Y) < 1e-9 // at the spot, or where the hidden foe was last seen
	if b.Life -= dt; !touched && !arrived && b.Life > 1e-9 {
		return true, nil, nil
	}
	if touched {
		cx, cy = foe.X, foe.Y // it comes up under the foe, which the ring then closes round
	}
	start := math.Atan2(b.DY, b.DX) + math.Pi // the vines are spread round the ring from where the head came from, and come out in any order
	strikes := new([maxSlots]int)             // the hits of this cast, counted for each foe
	turn := g.rng.Perm(gv.Count)              // the n-th place on the ring comes out turn[n]-th
	for n := 0; n < gv.Count && n < maxGiantVines; n++ {
		a := start + 2*math.Pi*float64(n)/float64(gv.Count)
		wait := gv.SpreadTime + float64(turn[n])*gv.Interval // the first has the spread time to get to its place, each later one a little longer
		born = append(born, Ball{
			K: ballGiantVine, Owner: b.Owner, Side: b.Side, Strikes: strikes, Idx: n, Phase: vineWait, Delay: wait, Life: wait, // Life is the whole wait, for the page to spread it out at the right speed
			AnchorX: cx, AnchorY: cy,
			X: math.Min(math.Max(cx+math.Cos(a)*gv.RingRadius, 0), g.court.Length),
			Y: math.Min(math.Max(cy+math.Sin(a)*gv.RingRadius, 0), g.court.Width),
		})
	}
	return false, born, []Event{{T: "gvplant", X: cx, Y: cy, R: gv.RingRadius, K: b.Side}}
}

// stepGiantVine runs one giant vine through its turns: it comes up and locks on the nearest foe as it is then, stands up with its shape on show,
// comes down, hits whoever is in the shape when it lands, lies there and goes. A turn of no length is passed in the same tick.
func (g *Game) stepGiantVine(b *Ball, dt float64) (alive bool, events []Event) {
	defer g.ultimateDamage()()
	gv := g.cfg.Chikorita.GiantVines
	left := dt
	for {
		timer := &b.Life
		if b.Phase == vineWait {
			timer = &b.Delay
		}
		take := math.Min(left, *timer)
		*timer, left = *timer-take, left-take
		if *timer > 1e-9 {
			return true, events
		}
		switch b.Phase {
		case vineWait:
			tx, ty := b.AnchorX, b.AnchorY // with nobody in sight, in toward the middle of the ring
			if f := g.seenFoeNearTo(b.Owner, b.X, b.Y); f != nil {
				tx, ty = f.X, f.Y
			}
			if ux, uy := unit(tx-b.X, ty-b.Y); ux != 0 || uy != 0 {
				b.DX, b.DY = ux, uy
			} else {
				b.DX = 1
			}
			b.Phase, b.Life = vineUp, gv.ChargeDuration
			events = append(events, Event{T: "gvrise", X: b.X, Y: b.Y, DX: b.DX, DY: b.DY, R: gv.TrunkLength})
		case vineUp:
			b.Phase, b.Life = vineSwing, gv.SwingDuration
		case vineSwing:
			for _, j := range g.foes(b.Owner) {
				if foe := &g.P[j]; gv.Reach.hits(foe) && vineHits(b.X, b.Y, b.DX, b.DY, foe.X, foe.Y, g.radius(j), gv.TrunkLength, gv.TrunkWidth, gv.TipWidth) {
					g.hit(foe, gv.Damage)
					g.slow(foe, gv.SlowDuration, gv.Slow)
					if b.Strikes[j]++; gv.StunHits > 0 && b.Strikes[j]%gv.StunHits == 0 { // every N-th vine that hits it stuns it
						g.stun(foe, gv.StunDuration)
					}
				}
			}
			g.hurtClones(b.Owner, gv.Reach, gv.Damage, func(x, y, r float64) bool {
				return vineHits(b.X, b.Y, b.DX, b.DY, x, y, r, gv.TrunkLength, gv.TrunkWidth, gv.TipWidth)
			})
			b.Phase, b.Life = vineLie, gv.Linger
			events = append(events, Event{T: "gvslam", X: b.X, Y: b.Y, DX: b.DX, DY: b.DY, R: gv.TrunkLength})
		default:
			return false, events
		}
	}
}
