package main

import (
	"math"
	"math/rand/v2"
)

// A Bot plays one slot the way a player would: every tick it is asked for the keys it holds, and the room puts
// them in that slot's Input, so the game cannot tell it from a person and it can do nothing a person cannot.
//
// It is meant to be beatable, not clever, so it plays with a human's handicaps:
//   - it looks at the opponent and its projectiles as they were botReact ticks ago;
//   - it decides only every botEvery ticks and holds the stick in between (a skill key is pressed for one tick);
//   - it takes a chance on some moves instead of always making the best one.
//
// Everything about how a character plays is in its own function (pichu, snorlax, chikorita, ash and machamp, charizard, vulpix, gengar); the rest here is shared: what
// threatens the bot, where to stand, and the 8-way stick.
const (
	botEvery = 4 // ticks between decisions
	botReact = 5 // ticks the bot's view of the opponent lags behind
)

// botKinds are the characters a Bot can play so far.
var botKinds = []int{pichu, snorlax, chikorita, ash, machamp, charizard, vulpix, gengar, rowlet, jigglypuff, greninja, magikarp, golem, eevee, pikachu, mew} // a magikarp bot goes on as the Gyarados it evolves into

func botCanPlay(kind int) bool {
	for _, k := range botKinds {
		if k == kind {
			return true
		}
	}
	return false
}

type botSnap struct {
	foe   Player   // the nearest foe, as the bot saw it
	all   []Player // everyone, by slot: in a 2v2 the foe it goes for is chosen from these when it decides
	balls []Ball
}

type Bot struct {
	searched int // how many places it has looked for a foe lost in the grass (search)
	kind     int
	rng      *rand.Rand
	hist     []botSnap // the last botReact+1 ticks, newest last
	ticks    int
	held     Input   // the stick and aim, kept between decisions
	strafe   float64 // +1 / -1: which way it circles
	strafeT  float64 // seconds before it may change its mind
	comboT   float64 // Snorlax: seconds left to follow a landing with the punch
	voltT    float64 // Pichu: seconds left to follow a finished Volt Tackle chain with Thunder or an Electro Ball
	wasAir   bool

	// Vulpix walling the foe in (steerBeam): how far round the inner ring this cast has gone, the angle it was at
	// (ringOn says it has one) and the beam time left, which tells a new cast from the one going on.
	ringTurn, ringAt, ringLeft float64
	ringOn                     bool
}

func newBot(kind int, seed uint64) *Bot {
	return &Bot{kind: kind, rng: rand.New(rand.NewPCG(seed, 7)), strafe: 1}
}

// reset forgets the round that just ended.
func (b *Bot) reset() {
	b.hist, b.ticks, b.held, b.comboT, b.voltT, b.wasAir = b.hist[:0], 0, Input{}, 0, 0, false
}

// Decide is the bot's keys for the coming tick in slot me. It must be called once every tick.
func (b *Bot) Decide(g *Game, me int) Input {
	in := b.decide(g, me)
	if in.Skill && !dragged(in) { // a person aims these with the stick or by dragging; the computer says where
		switch g.P[me].Kind {
		case pichu: // the way it pushes the stick is the way of the Volt Tackle, at a hidden foe too
			in.CastX, in.CastY = float64(in.DX), float64(in.DY)
		case gyarados: // the Surf no longer turns to the foe on its own
			if in.DX == 0 && in.DY == 0 {
				if dx, dy, ok := g.seenAim(me, Input{}); ok {
					in.CastX, in.CastY = dx, dy
				}
			}
		}
	}
	return in
}

func (b *Bot) decide(g *Game, me int) Input {
	b.observe(g, me)
	b.ticks++
	if b.kind == vulpix && g.P[me].FBeamT > 0 {
		return b.steerBeam(g, me) // the beam's end is chased on every tick, not every botEvery: a sidestep is only a few ticks long
	}
	if b.kind == golem && g.P[me].RockPh == 1 {
		return b.steerTomb(g, me) // the ring is walked over the foe on every tick, like the freeze beam's end
	}
	if b.ticks%botEvery != 0 {
		return b.held // the skill keys are not held: they were pressed once, on the tick they were decided
	}
	if b.strafeT -= botEvery * dtBot; b.strafeT <= 0 {
		b.strafe, b.strafeT = []float64{-1, 1}[b.rng.IntN(2)], 0.8+1.2*b.rng.Float64()
	}
	c := b.look(g, me)
	if esc, ok := b.escapeBySkill(c); ok { // what threatens it cannot be walked out of: use the skill that moves the body
		b.held = Input{DX: esc.DX, DY: esc.DY, AimX: esc.AimX, AimY: esc.AimY}
		return esc
	}
	if c.th.kind == thLane && c.th.eta <= botHorizon { // a lane painted on the ground: every bot leaves it before doing anything else
		in := c.move(c.th.ax, c.th.ay)
		b.held = in
		return in
	}
	if blk, ok := c.walledIn(); ok { // every way out is shut by a foe's pillars or stones: they have HP, so break them
		in := b.breakOut(c, blk)
		b.held = Input{DX: in.DX, DY: in.DY, AimX: in.AimX, AimY: in.AimY}
		return in
	}
	var in Input
	switch b.kind {
	case pichu:
		in = b.pichu(c)
	case snorlax:
		in = b.snorlax(c)
	case chikorita:
		in = b.chikorita(c)
	case ash, machamp:
		in = b.ash(c)
	case charizard:
		in = b.charizard(c)
	case vulpix:
		in = b.vulpix(c)
	case gengar:
		in = b.gengar(c)
	case rowlet:
		in = b.rowlet(c)
	case jigglypuff:
		in = b.jigglypuff(c)
	case greninja:
		in = b.greninja(c)
	case golem:
		in = b.golem(c)
	case eevee:
		in = b.eevee(c)
	case pikachu:
		in = b.pikachu(c)
	case mew:
		in = b.mew(c)
	case magikarp:
		in = b.magikarp(c) // and the Gyarados it turns into
	}
	if (in.DX != 0 || in.DY != 0) && !in.Skill && !in.Kick && c.th.kind == thNone && c.walksIntoFlames(in) {
		in.DX, in.DY = 0, 0 // no threat where it stands, but where it is going there is: let the flames pass
	}
	b.held = Input{DX: in.DX, DY: in.DY, AimX: in.AimX, AimY: in.AimY}
	return in
}

const dtBot = 1.0 / tickRate

// steerBeam is the stick of a Vulpix casting the Freeze Beam: it pushes the end of the beam, in the exact direction (not the 8
// ways), to where the nearest foe will be when the end gets there, judging its speed from the last few ticks. While the foe
// holds the beam the stick rests; a foe that steps aside is followed, so the hits go on.
func (b *Bot) steerBeam(g *Game, me int) Input {
	p, fb := &g.P[me], g.cfg.Vulpix.FreezeBeam
	seen, _ := g.viewFor(g.side(me))
	f := seen[g.nearestFoe(me)]
	in := Input{AimX: p.AimX, AimY: p.AimY}
	var vx, vy float64
	if n := len(b.hist); n >= 4 {
		old := b.hist[n-4].foe
		vx, vy = (f.X-old.X)/(3*dtBot), (f.Y-old.Y)/(3*dtBot)
	}
	if gl, u := g.cfg.Vulpix.Glaciate, g.cfg.Vulpix.Ultimate; gl.BotPreparePercent > 0 && p.Charge >= u.Max*gl.BotPreparePercent {
		// Preparing Glaciate: the end of the beam walks a ring round the foe, so the pillars it raises box the foe in
		// and it cannot simply walk out of the icicles. The target is a step further round the ring from where the
		// end is now (the ring follows the foe as it moves).
		// One ring is not enough to hold a foe, so once it has gone right round the inner one it walks a second outside it.
		if p.FBeamT > b.ringLeft { // a new cast
			b.ringTurn, b.ringOn = 0, false
		}
		b.ringLeft = p.FBeamT
		ring := botRingRadius(g, g.radius(g.nearestFoe(me)))
		at := math.Atan2(p.FBeamY-f.Y, p.FBeamX-f.X)
		if on := math.Abs(math.Hypot(p.FBeamX-f.X, p.FBeamY-f.Y)-ring) < fb.PillarRadius; on {
			if b.ringOn {
				b.ringTurn += math.Max(0, math.Remainder(at-b.ringAt, 2*math.Pi))
			}
			b.ringAt, b.ringOn = at, true
		} else {
			b.ringOn = false
		}
		if b.ringTurn >= 2*math.Pi {
			ring = botOuterRingRadius(g, g.radius(g.nearestFoe(me)))
		}
		a := at + 0.6
		tx, ty := f.X+ring*math.Cos(a), f.Y+ring*math.Sin(a)
		if dx, dy := tx-p.FBeamX, ty-p.FBeamY; math.Hypot(dx, dy) > 6 {
			in.AimX, in.AimY = unit(dx, dy)
			in.DX, in.DY = dir8(dx, dy)
		}
		b.held = Input{DX: in.DX, DY: in.DY, AimX: in.AimX, AimY: in.AimY}
		return in
	}
	tx, ty := f.X, f.Y
	for k := 0; k < 2; k++ { // the time the end needs to get there, with the foe moved on by then
		t := math.Min(math.Hypot(tx-p.FBeamX, ty-p.FBeamY)/fb.Speed, 0.4)
		tx, ty = f.X+vx*t, f.Y+vy*t
	}
	// The beam already on the foe (inside its width, with a margin): the stick rests, because every step of the end raises a pillar,
	// and pillars shove the foe out of the beam. A foe that has stepped out of it is followed again.
	if segDist(f.X, f.Y, p.X, p.Y, p.FBeamX, p.FBeamY) > fb.Width/2+g.radius(g.nearestFoe(me))-4 {
		if dx, dy := tx-p.FBeamX, ty-p.FBeamY; math.Hypot(dx, dy) > 6 {
			in.AimX, in.AimY = unit(dx, dy)
			in.DX, in.DY = dir8(dx, dy) // the 8-way keys only say "the stick is pushed"; the beam goes the exact way
		}
	}
	b.held = Input{DX: in.DX, DY: in.DY, AimX: in.AimX, AimY: in.AimY}
	return in
}

// search moves a foe it has lost in the grass on in the bot's own picture: first where it was last seen, then, finding nobody
// there, the middle of one patch of grass after another, so that it does not stand waiting at an empty spot.
func (b *Bot) search(g *Game, me int, seen []Player) {
	f := &seen[g.nearestFoe(me)] // a copy whenever it is gone (viewFor), so it may be changed
	if !f.Gone || g.Terrain == nil || len(g.Terrain.Grass) == 0 {
		b.searched = 0
		return
	}
	at := func() (float64, float64) {
		if b.searched == 0 {
			return f.SeenX, f.SeenY
		}
		r := g.Terrain.Grass[(b.searched-1)%len(g.Terrain.Grass)]
		return r.X + r.L/2, r.Y + r.W/2
	}
	if x, y := at(); math.Hypot(x-g.P[me].X, y-g.P[me].Y) < botSearched {
		b.searched++
	}
	f.X, f.Y = at()
}

// botSearched is how near a spot the bot comes before it has looked there.
const botSearched = 120.0

func (b *Bot) observe(g *Game, me int) {
	if len(b.hist) == botReact+1 {
		s := b.hist[0] // its balls buffer is reused for the newest tick
		copy(b.hist, b.hist[1:])
		b.hist[botReact] = s
	} else {
		b.hist = append(b.hist, botSnap{})
	}
	s := &b.hist[len(b.hist)-1]
	seen, _ := g.viewFor(g.side(me)) // a foe in the grass is only where it was last seen
	b.search(g, me, seen)
	s.foe = seen[g.nearestFoe(me)]
	s.all = append(s.all[:0], seen...)
	s.balls = append(s.balls[:0], g.Balls...)
}

// bctx is what one decision looks at: itself as it is, the opponent and the projectiles as they were botReact
// ticks ago.
type bctx struct {
	g      *Game
	b      *Bot
	me     int
	fs     int // the slot of f
	p, f   *Player
	balls  []Ball
	pr, fr float64 // body radii
	dist   float64
	ux, uy float64 // unit vector from the bot to the opponent
	vx, vy float64 // how fast the opponent was moving
	th     threat
	cant   bool // walking cannot get out of th in time: a skill that moves the body is the way out (escapeBySkill)
}

func (b *Bot) look(g *Game, me int) *bctx {
	old := &b.hist[0]
	fs := g.nearestFoe(me) // the foe it goes for, as it stood botReact ticks ago: the nearest to where the bot is now
	if len(g.P) > 2 {
		best := math.Inf(1)
		for _, j := range g.foes(me) {
			if d := math.Hypot(old.all[j].X-g.P[me].X, old.all[j].Y-g.P[me].Y); d < best {
				fs, best = j, d
			}
		}
	}
	c := &bctx{g: g, b: b, me: me, fs: fs, p: &g.P[me], f: &old.all[fs], balls: old.balls}
	c.pr, c.fr = g.bodyRadius(c.p), g.bodyRadius(c.f)
	dx, dy := c.f.X-c.p.X, c.f.Y-c.p.Y
	c.dist = math.Hypot(dx, dy)
	if c.dist > 1e-9 {
		c.ux, c.uy = dx/c.dist, dy/c.dist
	} else {
		c.ux = float64(c.p.FX)
	}
	if len(b.hist) > 1 {
		n := &b.hist[1].all[fs] // the tick after the one it is looking at
		c.vx, c.vy = (n.X-c.f.X)/dtBot, (n.Y-c.f.Y)/dtBot
	}
	c.th = c.findThreat()
	for _, j := range g.foes(me) { // every foe's attack counts as a threat, not only the one it goes for
		if j == fs {
			continue
		}
		cc := *c
		cc.f, cc.fr = &old.all[j], g.bodyRadius(&old.all[j])
		if t := cc.findThreat(); t.eta < c.th.eta {
			c.th, c.cant = t, cc.cant
		}
	}
	return c
}

// ---- what threatens the bot ----

// The kinds of threat. The direction in threat.a* is a unit step that gets out of the way.
const (
	thNone   = iota
	thBall   // a projectile on a course that touches the bot (Snorlax can jump over it)
	thChase  // something that follows the bot: a tornado, an ice storm
	thBeam   // inside the fan of a Hyper Beam that is charging or sweeping
	thPunch  // on the line of an Ice Punch
	thLand   // near where a jumping Snorlax will come down
	thShadow // under a Thunder shadow
	thRush   // Pichu is in the middle of a Volt Tackle chain (only Snorlax minds it)
	thFire   // standing on ground a Seismic Toss set alight
	thTree   // inside the shape (trunk and canopy) of a tree that is held up or coming down
	thLane   // on the lane of a Zen Headbutt (its wave or its charge): walk off it, whatever else the bot would do
)

type threat struct {
	kind   int
	eta    float64 // seconds until it arrives (can be 0: already here)
	ax, ay float64
}

func unit(x, y float64) (float64, float64) {
	n := math.Hypot(x, y)
	if n < 1e-9 {
		return 0, 0
	}
	return x / n, y / n
}

// sideOf is the unit vector at right angles to the line from (ox, oy) along (ux, uy) that points to where
// (px, py) is, so stepping along it leaves the line. On the line it takes the bot's current circling side.
func (c *bctx) sideOf(ox, oy, ux, uy, px, py float64) (float64, float64) {
	rx, ry := px-ox, py-oy
	nx, ny := -uy, ux
	switch s := rx*nx + ry*ny; {
	case s < 0:
		return -nx, -ny
	case s == 0:
		return nx * c.b.strafe, ny * c.b.strafe
	}
	return nx, ny
}

func (c *bctx) findThreat() threat {
	g, p, f := c.g, c.p, c.f
	cfg := &g.cfg
	best, bestCant := threat{kind: thNone, eta: math.Inf(1)}, false
	consider := func(t threat) {
		if t.eta < best.eta {
			best, bestCant = t, false
		}
	}
	// considerBig is consider for a threat that may be too big to walk out of: cant says it is (see bctx.cant).
	considerBig := func(t threat, cant bool) {
		if t.eta < best.eta {
			best, bestCant = t, cant
		}
	}
	lag := botReact * dtBot

	hz := c.hazards()
	var safe *[2]float64 // the way to go, worked out once for whatever of them is coming
	for _, h := range hz {
		hx, hy := h.x+h.vx*lag, h.y+h.vy*lag // where it is now, as far as the bot can tell
		rx, ry := p.X-hx, p.Y-hy
		v2 := h.vx*h.vx + h.vy*h.vy
		if v2 < 1e-9 {
			continue
		}
		if h.kind == thChase { // it never gives up, so stay out of its way for as long as it is near, not only when it is about to arrive
			if math.Hypot(rx, ry)-h.r-c.pr <= botChaseZone {
				if safe == nil {
					ax, ay := c.safeDir(hz)
					safe = &[2]float64{ax, ay}
				}
				// faster than the bot walks and already at its heels: no walking gets away from it
				gap := math.Hypot(rx, ry) - h.r - c.pr
				considerBig(threat{thChase, 0.3, safe[0], safe[1]}, math.Hypot(h.vx, h.vy) >= c.g.walkSpeedOf(p)*0.95 && gap <= 80)
			}
			continue
		}
		t := (rx*h.vx + ry*h.vy) / v2
		if t < 0 || t > botHorizon {
			continue // it is going away, or it is still far
		}
		if math.Hypot(rx-h.vx*t, ry-h.vy*t) > h.r+c.pr+25 {
			continue
		}
		if safe == nil {
			ax, ay := c.safeDir(hz)
			safe = &[2]float64{ax, ay}
		}
		consider(threat{h.kind, t, safe[0], safe[1]})
	}

	if isBrawler(f.Kind) && f.CometT > 0 { // a Comet Punch: it runs at the bot throwing fists ahead of it. Dodging fist by fist is no use; get out of its reach, away from it
		cp := g.brawlerP(f).CometPunch
		if cp.Duration > 0 {
			sp := cp.Distance / cp.Duration // how fast it closes in
			reach := c.fr + cp.ScatterMaxDistance + cp.Radius + c.pr + 15
			if c.dist-sp*f.CometT < reach { // by the end it can be near enough to have a fist land on the bot
				ax, ay := unit(p.X-f.X, p.Y-f.Y)
				if ax == 0 && ay == 0 {
					ax, ay = -c.ux, -c.uy
				}
				// walking straight away for as long as it lasts: it gets away only if the gap is still wider than its reach by then
				considerBig(threat{thChase, 0.3, ax, ay}, c.dist+(g.walkSpeedOf(p)-sp)*f.CometT < reach)
			}
		}
	}

	if (f.Kind == snorlax || f.Kind == gyarados) && (f.BeamT > 0 || f.SweepT > 0) {
		hb := cfg.beamOf(f.Kind)
		rx, ry := p.X-f.X, p.Y-f.Y
		d := math.Hypot(rx, ry)
		if d < hb.Length+c.pr {
			cos := (rx*f.BeamX + ry*f.BeamY) / math.Max(d, 1e-9)
			if cos > 0 && math.Acos(math.Min(cos, 1))*180/math.Pi < hb.SweepAngle+8 {
				ax, ay := c.sideOf(f.X, f.Y, f.BeamX, f.BeamY, p.X, p.Y)
				consider(threat{thBeam, f.BeamT, ax, ay})
			}
		}
	}

	if f.Kind == snorlax && (f.PunchT > 0 || f.PunchLeft > 0) {
		ip := cfg.Snorlax.IcePunch
		dx, dy := f.PunchDX, f.PunchDY
		if f.PunchT > 0 { // the fist goes where the aim is when the charge ends
			dx, dy = f.AimX, f.AimY
		}
		if segDist(p.X, p.Y, f.X, f.Y, f.X+dx*ip.Distance, f.Y+dy*ip.Distance) < ip.Radius+c.pr+15 {
			ax, ay := c.sideOf(f.X, f.Y, dx, dy, p.X, p.Y)
			consider(threat{thPunch, f.PunchT, ax, ay})
		}
	}

	if f.Kind == gyarados && f.TailT > 0 { // a tail whip winding up: its fan is where it was warned to be
		tw := cfg.Gyarados.TailWhip
		dx, dy := p.X-f.X, p.Y-f.Y
		if d := math.Hypot(dx, dy); d <= tw.Length+c.pr && (d < 1e-9 || (dx*f.TailX+dy*f.TailY)/d >= math.Cos((tw.Angle/2+8)*math.Pi/180)) {
			ax, ay := unit(dx, dy) // out of reach is the way out; a jump goes over it (it hits at the ground)
			consider(threat{thPunch, f.TailT, ax, ay})
		}
	}

	for _, s := range g.Showers { // a Meteor Shower's lane: step out of it
		if ms := cfg.Charizard.Gigantamax.MeteorShower; g.side(s.Owner) != g.side(c.me) && ms.Reach.hits(p) {
			dx, dy := p.X-s.X, p.Y-s.Y
			along, across := dx*s.DX+dy*s.DY, dy*s.DX-dx*s.DY
			if along > -c.pr && along < ms.Distance+c.pr && math.Abs(across) < ms.Width/2+c.pr+15 {
				side := 1.0
				if across < 0 {
					side = -1
				}
				consider(threat{thFire, math.Max(0, ms.FallDuration+along/ms.Distance*ms.Duration-s.T), -s.DY * side, s.DX * side})
			}
		}
	}
	if f.Kind == gyarados && f.surfing() && cfg.Gyarados.Wave.Reach.hits(p) {
		// a Surf wave being called up or ridden: its lane is on the ground for everyone to see. Off it, sideways, before the front gets there.
		wv := cfg.Gyarados.Wave
		inLane := func(x, y float64) bool { return g.surfLane(f, x, y, c.pr+15) }
		if inLane(p.X, p.Y) {
			along := (p.X-f.X)*f.SurfX + (p.Y-f.Y)*f.SurfY
			eta := math.Max(0, f.SurfT+math.Max(0, along-c.fr-c.pr)/wv.Speed-lag)
			ax, ay, out := c.wayOutT(inLane)
			considerBig(threat{thPunch, eta, ax, ay}, out > eta)
		}
	}

	if hb := cfg.Mew.Headbutt; f.Kind == mew { // whatever the height now: a bot in the air comes down again
		// Zen Headbutt: the pink wave's lane is on the ground from the wind-up until it is home, and whoever steps into it is caught.
		if f.ZenPhase == zenSummon || f.ZenWave != 0 {
			dx, dy := p.X-f.ZenX, p.Y-f.ZenY
			along, across := dx*f.SurfX+dy*f.SurfY, math.Abs(dy*f.SurfX-dx*f.SurfY)
			inLane := func(x, y float64) bool {
				dx, dy := x-f.ZenX, y-f.ZenY
				a := dx*f.SurfX + dy*f.SurfY
				return a >= -c.pr && a <= hb.WaveLength+c.pr && math.Abs(dy*f.SurfX-dx*f.SurfY) <= hb.WaveWidth/2+c.pr+15
			}
			near := 75.0
			if p.GolRollT > 0 {
				near = 200 // a rolling Golem covers ground fast
			}
			if along >= -c.pr && along <= hb.WaveLength+c.pr && across <= hb.WaveWidth/2+c.pr+near {
				eta := 0.0
				switch {
				case f.ZenPhase == zenSummon:
					eta = f.ZenT + along/hb.WaveSpeed
				case f.ZenWave == zenOut:
					eta = (along - f.ZenFront) / hb.WaveSpeed
				case f.ZenWave == zenBack: // the whole lane from the front to its end catches, and the front is still coming
					eta = (f.ZenFront - along) / math.Max(hb.ReturnSpeed, hb.WaveSpeed)
				}
				eta = math.Max(0, eta-lag)
				if inLane(p.X, p.Y) {
					ax, ay, out := c.wayOutT(inLane)
					considerBig(threat{thLane, eta, ax, ay}, out > eta+lag && f.ZenWave != zenBack) // a skill commits: only when walking really will not do
				} else { // just off it: stay there, do not wander back on
					ax, ay := 0.0, 0.0
					if p.GolRollT > 0 { // it cannot stand still: keep steering away
						ax, ay = c.sideOf(f.ZenX, f.ZenY, f.SurfX, f.SurfY, p.X, p.Y)
					}
					consider(threat{thLane, eta, ax, ay})
				}
			}
		}
		if f.surfing() { // and the charge after it
			inPath := func(x, y float64) bool { return g.surfLane(f, x, y, c.pr+15) }
			if inPath(p.X, p.Y) {
				ax, ay, out := c.wayOutT(inPath)
				considerBig(threat{thLane, 0, ax, ay}, out > 0.3)
			}
		}
	}

	if (f.Kind == ash || f.Kind == machamp) && (f.TreePhase == treeSmash || f.TreePhase == treeSwing) {
		// The whole shape is on the ground for everyone to see: the trunk and the canopy. Leave all of it, by the way out that is soonest.
		ts := c.g.brawlerP(f).TreeSlam
		eta := f.TreeT
		if f.TreePhase == treeSmash {
			eta += ts.SwingDuration
		}
		hits := func(x, y float64) bool {
			return treeHits(f.X, f.Y, f.TreeX, f.TreeY, x, y, c.pr+15, ts.TrunkLength, ts.TrunkWidth, ts.LeafRadius, ts.LeafAngle)
		}
		if hits(p.X, p.Y) {
			ax, ay := c.wayOutOf(hits)
			consider(threat{thTree, math.Max(0, eta-lag), ax, ay})
		}
	}

	if gv := cfg.Chikorita.GiantVines; f.Kind == chikorita { // Giant Vines: every vine that is up or coming down has its shape on the ground; leave all of them, by the soonest way out
		eta, shapes := math.Inf(1), 0
		hits := func(x, y float64) bool {
			for i := range c.balls {
				if b := &c.balls[i]; b.K == ballGiantVine && c.g.side(b.Owner) != c.g.side(c.me) && (b.Phase == vineUp || b.Phase == vineSwing) &&
					vineHits(b.X, b.Y, b.DX, b.DY, x, y, c.pr+15, gv.TrunkLength, gv.TrunkWidth, gv.TipWidth) {
					return true
				}
			}
			return false
		}
		for i := range c.balls {
			if b := &c.balls[i]; b.K == ballGiantVine && c.g.side(b.Owner) != c.g.side(c.me) && (b.Phase == vineUp || b.Phase == vineSwing) {
				shapes++
				e := b.Life
				if b.Phase == vineUp {
					e += gv.SwingDuration
				}
				if vineHits(b.X, b.Y, b.DX, b.DY, p.X, p.Y, c.pr+15, gv.TrunkLength, gv.TrunkWidth, gv.TipWidth) {
					eta = math.Min(eta, e)
				}
			}
		}
		if shapes > 0 && !math.IsInf(eta, 1) {
			ax, ay := c.wayOutOf(hits)
			consider(threat{thTree, math.Max(0, eta-lag), ax, ay})
		}
	}

	if isBrawler(f.Kind) && f.KickPhase != kickNone { // a High Jump Kick: the line it flies along is fixed once the slide ends, at where the bot stands now
		hk := c.g.brawlerP(f).HighJumpKick
		sx, sy, kx, ky, left, eta := f.X, f.Y, f.KickX, f.KickY, hk.KickDistance-f.KickD, 0.0
		if f.KickPhase == kickSlide || f.KickPhase == kickWait { // not yet aimed: it will kick from where the slide ends, straight at the bot
			if f.KickPhase == kickSlide && hk.SlideDuration > 0 {
				sx, sy = sx+f.KickX*hk.SlideDistance*f.KickT/hk.SlideDuration, sy+f.KickY*hk.SlideDistance*f.KickT/hk.SlideDuration
			}
			kx, ky = unit(p.X-sx, p.Y-sy)
			left, eta = hk.KickDistance, f.KickT
			if f.KickPhase == kickSlide {
				eta += hk.KickDelay
			}
		}
		if d := math.Hypot(p.X-sx, p.Y-sy); (kx != 0 || ky != 0) && d > 0 && eta+d/hk.KickSpeed >= 0 &&
			segDist(p.X, p.Y, sx, sy, sx+kx*left, sy+ky*left) < hk.Radius+c.pr+c.fr+15 {
			ax, ay := c.sideOf(sx, sy, kx, ky, p.X, p.Y)
			consider(threat{thPunch, eta + d/hk.KickSpeed, ax, ay})
		}
	}

	if f.Kind == machamp && f.UpPhase != upNone { // an Uppercut: the line it rushes along is fixed once the slide ends, at where the bot stands now
		uc := c.g.brawlerP(f).Uppercut
		sx, sy, kx, ky, left, eta := f.X, f.Y, f.UpX, f.UpY, uc.RushDistance-f.UpD, 0.0
		if f.UpPhase == upSlide || f.UpPhase == upWait { // not yet aimed
			if f.UpPhase == upSlide && uc.SlideDuration > 0 {
				sx, sy = sx+f.UpX*uc.SlideDistance*f.UpT/uc.SlideDuration, sy+f.UpY*uc.SlideDistance*f.UpT/uc.SlideDuration
			}
			kx, ky = unit(p.X-sx, p.Y-sy)
			left, eta = uc.RushDistance, f.UpT
			if f.UpPhase == upSlide {
				eta += uc.RushDelay
			}
		}
		if d := math.Hypot(p.X-sx, p.Y-sy); (kx != 0 || ky != 0) && d > 0 && eta+d/uc.RushSpeed >= 0 &&
			segDist(p.X, p.Y, sx, sy, sx+kx*left, sy+ky*left) < uc.Radius+c.pr+c.fr+15 {
			ax, ay := c.sideOf(sx, sy, kx, ky, p.X, p.Y)
			consider(threat{thPunch, eta + d/uc.RushSpeed, ax, ay})
		}
	}

	if (f.gigantamax() && f.Kind == machamp) || f.Kind == ash { // a Burst Punch: the cylinder it will burst in (as it gathers: round where the fist will be, which follows its target; once it is out: round the fist) is no place to be
		bp := c.g.burstCfg(f.Kind)
		reach := bp.Radius + bp.ExplosionRadius + c.pr + 15
		if f.BpT > 0 {
			if hx, hy := f.X+f.BpX*f.BpD, f.Y+f.BpY*f.BpD; math.Hypot(p.X-hx, p.Y-hy) < reach {
				ax, ay := unit(p.X-hx, p.Y-hy)
				if ax == 0 && ay == 0 { // dead on the middle: away from whoever throws it
					ax, ay = unit(p.X-f.X, p.Y-f.Y)
				}
				consider(threat{thPunch, f.BpT, ax, ay})
			}
		}
	}
	for _, bc := range c.g.Bursts { // the explosions still to come of a Burst Punch that is out
		if &c.g.P[bc.Owner] != f {
			continue
		}
		bp := c.g.burstCfg(f.Kind)
		if math.Hypot(p.X-bc.X, p.Y-bc.Y) < bp.Radius+bp.ExplosionRadius+c.pr+15 {
			ax, ay := unit(p.X-bc.X, p.Y-bc.Y)
			if ax == 0 && ay == 0 {
				ax, ay = unit(p.X-f.X, p.Y-f.Y)
			}
			consider(threat{thPunch, 0.3, ax, ay})
		}
	}

	if f.gigantamax() && f.LpT > 0 { // a Lightning Punch gathering: the line of the fist is on the ground and follows its target, so only getting out of its reach helps
		lp := cfg.Machamp.Gigantamax.LightningPunch
		if segDist(p.X, p.Y, f.X, f.Y, f.X+f.LpX*lp.Distance, f.Y+f.LpY*lp.Distance) < lp.Radius+c.pr+15 {
			ax, ay := unit(p.X-f.X, p.Y-f.Y)
			consider(threat{thPunch, f.LpT, ax, ay})
		}
	}

	if f.Kind == ash && f.MegaT > 0 { // a Megaton Punch gathering: the line it will fly along is on the ground and follows the target (or the stick of a person), so it is read afresh every tick
		mp := cfg.Ash.MegatonPunch
		if segDist(p.X, p.Y, f.X, f.Y, f.X+f.MegaX*mp.Distance, f.Y+f.MegaY*mp.Distance) < mp.Radius+c.pr+15 {
			ax, ay := unit(p.X-f.X, p.Y-f.Y) // the fist follows its target unless a person steers it away: stepping aside is no use, only getting out of its reach is
			consider(threat{thPunch, f.MegaT, ax, ay})
		}
	}

	if fl := c.flames(); len(fl) > 0 { // Ghost Fire: the first moment one of them reaches where the bot stands
	soon:
		for t := 0.0; t <= botHorizon+1e-9; t += 0.05 {
			for _, bl := range fl {
				if x, y := c.flameAt(bl, t+lag); math.Hypot(p.X-x, p.Y-y) <= g.ghostFireOf(bl.Ult).Radius+c.pr+25 {
					ax, ay := c.safeDir(hz)
					consider(threat{thBall, t, ax, ay})
					break soon
				}
			}
		}
	}

	for _, bl := range g.Balls { // a bird of fire coming down: leave the place it is aimed at (it keeps following the foe until it is near, so it is the way out of its burst that counts)
		if bl.K != ballFirebird || g.side(bl.Owner) == g.side(c.me) {
			continue
		}
		in := cfg.Charizard.Gigantamax.Inferno
		if bl.Phase == birdDiving && math.Hypot(p.X-bl.AnchorX, p.Y-bl.AnchorY) <= in.ExplosionRadius+c.pr+60 {
			bx, by := bl.AnchorX, bl.AnchorY
			ax, ay, out := c.wayOutT(func(x, y float64) bool { return math.Hypot(x-bx, y-by) <= in.ExplosionRadius+c.pr+60 })
			eta := math.Max(0.3, math.Hypot(math.Hypot(bx-bl.X, by-bl.Y), bl.Z)/in.DiveSpeed)
			considerBig(threat{thFire, eta, ax, ay}, out > eta)
		}
	}
	if f.Kind == rowlet && f.BirdDive { // Brave Bird coming down: leave the place it is aimed at (it follows the foe until it is lock_distance away, so only the way out of its burst counts)
		bb := cfg.Rowlet.BraveBird
		bx, by := f.BirdTX, f.BirdTY
		if bb.Reach.hits(p) && math.Hypot(p.X-bx, p.Y-by) <= bb.ExplosionRadius+c.pr+60 {
			ax, ay, out := c.wayOutT(func(x, y float64) bool { return math.Hypot(x-bx, y-by) <= bb.ExplosionRadius+c.pr+60 })
			eta := math.Max(0, math.Hypot(math.Hypot(bx-f.X, by-f.Y), f.Z)/bb.DiveSpeed-lag)
			considerBig(threat{thFire, eta, ax, ay}, out > eta)
		}
	}
	for _, w := range g.Wells { // the pull Brave Bird leaves where it landed (Juggled marks it: a Shadow Ball's is not dodged): keep out of its reach
		if !w.Juggled || g.side(w.Owner) == g.side(c.me) {
			continue
		}
		if math.Hypot(p.X-w.X, p.Y-w.Y) <= w.R+c.pr+30 {
			wx, wy, wr := w.X, w.Y, w.R+c.pr+30
			ax, ay := c.wayOutOf(func(x, y float64) bool { return math.Hypot(x-wx, y-wy) <= wr })
			consider(threat{thFire, 0.2, ax, ay})
		}
	}
	for _, ic := range g.Icicles { // an icicle coming down: it shows where, so leave that place before it lands
		gl := cfg.Vulpix.Glaciate
		dr := gl.Icicle.DamageRadius
		if ic.M {
			dr = gl.Meteor.Radius
		}
		if g.side(ic.Owner) != g.side(c.me) && ic.T-lag <= botHorizon && math.Hypot(p.X-ic.X, p.Y-ic.Y) <= dr+c.pr+20 {
			ix, iy, ir := ic.X, ic.Y, dr+c.pr+20
			ax, ay, out := c.wayOutT(func(x, y float64) bool { return math.Hypot(x-ix, y-iy) <= ir })
			eta := math.Max(0, ic.T-lag)
			considerBig(threat{thFire, eta, ax, ay}, out > eta)
		}
	}
	for _, q := range g.Quakes { // ground that is shaking: it hurts and slows whoever stands in it, so get out of it
		if jp := cfg.Snorlax.Jump; g.side(q.Owner) != g.side(c.me) && jp.Reach.hits(p) && math.Hypot(p.X-q.X, p.Y-q.Y) <= jp.EarthquakeRadius+c.pr+10 {
			qq := q
			ax, ay := c.wayOutOf(func(x, y float64) bool { return math.Hypot(x-qq.X, y-qq.Y) <= jp.EarthquakeRadius+c.pr+10 })
			consider(threat{thFire, 0.2, ax, ay})
		}
	}
	for _, z := range g.Fires { // burning ground: it burns whoever stands in it every half second, so get out of it
		fmh := cfg.Charizard.SeismicToss.FireMaxHeight
		if z.Inf { // ... the bird of fire's by its own
			fmh = cfg.Charizard.Gigantamax.Inferno.FireMaxHeight
		}
		if g.side(z.Owner) != g.side(c.me) && p.Z <= fmh && math.Hypot(p.X-z.X, p.Y-z.Y) <= z.R+c.pr+10 {
			zz := z
			ax, ay := c.wayOutOf(func(x, y float64) bool { return math.Hypot(x-zz.X, y-zz.Y) <= zz.R+c.pr+10 })
			consider(threat{thFire, 0.2, ax, ay})
		}
	}

	if f.Kind == snorlax && f.Z > 0 && !f.Held { // a Snorlax floated or thrown (Held) is not coming down on a jump of its own
		jp := cfg.Snorlax.Jump
		if d := math.Hypot(p.X-f.X, p.Y-f.Y); d < jp.SlamRadius+c.pr+60 { // it steers in the air, so leave a margin
			gr := cfg.gravity()
			eta := (f.VZ + math.Sqrt(f.VZ*f.VZ+2*gr*f.Z)) / gr
			ax, ay := unit(p.X-f.X, p.Y-f.Y)
			consider(threat{thLand, math.Max(0, eta-lag), ax, ay})
		}
	}

	if f.Kind == pichu && f.ThunderLeft > 0 {
		if math.Hypot(p.X-f.ShadowX, p.Y-f.ShadowY) < cfg.Pichu.Thunder.Radius+c.pr+50 {
			ax, ay := unit(p.X-f.ShadowX, p.Y-f.ShadowY)
			consider(threat{thShadow, f.ThunderIn, ax, ay})
		}
	}

	if f.Kind == pichu && p.Kind == snorlax && (f.DashT > 0 || f.VoltLeft > 0) && c.rootedFor() == 0 {
		ax, ay := unit(p.X-f.X, p.Y-f.Y) // a chain is on: the next dash is coming
		consider(threat{thRush, 0.3, ax, ay})
	}
	c.cant = bestCant
	return best
}

// flames is the opponent's Ghost Fire flames that can still hurt the bot.
func (c *bctx) flames() []*Ball {
	var fl []*Ball
	for i := range c.balls {
		if bl := &c.balls[i]; bl.K == ballGhost && c.g.side(bl.Owner) != c.g.side(c.me) && bl.HP > 0 && !bl.Hit {
			fl = append(fl, bl)
		}
	}
	return fl
}

// flameAt is where a Ghost Fire flame will be t seconds on: straight out until it has flown its distance, then straight
// at its owner, taken to stay where it is.
func (c *bctx) flameAt(bl *Ball, t float64) (float64, float64) {
	gf := c.g.ghostFireOf(bl.Ult)
	x, y := bl.X, bl.Y
	if !bl.Back {
		out := math.Min(gf.SpreadSpeed*t, bl.Left)
		x, y = x+bl.DX*out, y+bl.DY*out
		t -= out / gf.SpreadSpeed
		if t <= 0 {
			return x, y
		}
	}
	ux, uy := unit(c.f.X-x, c.f.Y-y)
	back := math.Min(gf.ConvergenceSpeed*t, math.Hypot(c.f.X-x, c.f.Y-y))
	return x + ux*back, y + uy*back
}

// walksIntoFlames is whether walking the way the stick says puts the bot in the way of a Ghost Fire flame within the next
// half second.
func (c *bctx) walksIntoFlames(in Input) bool {
	fl := c.flames()
	if len(fl) == 0 {
		return false
	}
	ux, uy := unit(float64(in.DX), float64(in.DY))
	speed := c.g.walkSpeedOf(c.p)
	lag := botReact * dtBot
	for t := 0.0; t <= 0.5+1e-9; t += 0.05 {
		x := math.Min(math.Max(c.p.X+ux*speed*t, 0), c.g.court.Length)
		y := math.Min(math.Max(c.p.Y+uy*speed*t, 0), c.g.court.Width)
		for _, bl := range fl {
			if fx, fy := c.flameAt(bl, t+lag); math.Hypot(x-fx, y-fy) <= c.g.ghostFireOf(bl.Ult).Radius+c.pr+25 {
				return true
			}
		}
	}
	return false
}

// wayOutOf is the 8-way stick step that gets the bot out of an area soonest (inside(x, y) says where it is), walking at
// its own speed; none of them does it in time then it is the one that gets nearest to being out (the last it tries).
func (c *bctx) wayOutOf(inside func(x, y float64) bool) (float64, float64) {
	ax, ay, _ := c.wayOutT(inside)
	return ax, ay
}

// wayOutT is wayOutOf with the time (seconds, +Inf when there is no way out within two) the walk takes to be out of `inside`.
func (c *bctx) wayOutT(inside func(x, y float64) bool) (float64, float64, float64) {
	const step = 0.05
	speed := c.g.walkSpeedOf(c.p)
	bestT, bx, by := math.Inf(1), 0.0, 0.0
	for k := 0; k < 8; k++ {
		ux, uy := unit(float64(stickX[k]), float64(stickY[k]))
		for t := step; t <= 2+1e-9 && t < bestT; t += step {
			x := math.Min(math.Max(c.p.X+ux*speed*t, 0), c.g.court.Length)
			y := math.Min(math.Max(c.p.Y+uy*speed*t, 0), c.g.court.Width)
			if !inside(x, y) {
				bestT, bx, by = t, ux, uy
				break
			}
		}
	}
	if math.IsInf(bestT, 1) {
		ax, ay := unit(-c.ux, -c.uy) // walled in: away from the opponent
		return ax, ay, bestT
	}
	return bx, by, bestT
}

// botHorizon is how far ahead (seconds) the bot looks for things coming at it.
const botHorizon = 1.2

// botChaseZone is how close (between the bodies' edges) a chaser may get before the bot walks away from it.
const botChaseZone = 220.0

// A hazard is something that hurts what it touches and moves: a projectile flies straight, a chaser (thChase)
// heads for the bot.
type hazard struct {
	kind         int
	x, y, vx, vy float64 // where the bot last saw it, and its velocity
	r            float64
}

func (c *bctx) hazards() []hazard {
	cfg, p, f := &c.g.cfg, c.p, c.f
	var hz []hazard
	chase := func(x, y, speed, r float64) {
		ux, uy := unit(p.X-x, p.Y-y)
		hz = append(hz, hazard{thChase, x, y, ux * speed, uy * speed, r})
	}
	for i := range c.balls {
		bl := &c.balls[i]
		if c.g.side(bl.Owner) == c.g.side(c.me) || bl.Wait || bl.HP <= 0 {
			continue
		}
		switch bl.K {
		case ballPillar, ballRock, ballGhost: // a ghost flame turns round, so a straight line is wrong for it: see flames
		case ballFist: // a fist hangs where it appeared: it flies nowhere, and the thing to avoid is the one throwing them (see findThreat)
		case ballOrb: // lying on the ground it hurts nobody; recalled and off, it flies straight
			if (bl.Phase == orbRecall || bl.Phase == orbArc) && bl.Delay == 0 {
				sp := cfg.Mew.Orb.Speed
				if bl.Phase == orbArc { // on its half circle: straight on for the moment, as far as the bot can tell
					sp = cfg.Mew.Psystrike.Speed
				}
				hz = append(hz, hazard{x: bl.X, y: bl.Y, vx: bl.DX * sp, vy: bl.DY * sp, r: cfg.Mew.Orb.Radius, kind: thBall})
			}
		case ballFirebird: // its landing is a threat of its own (see the bird of fire's)
		case ballVolt: // a bolt flies out and then chases, like a tornado
			chase(bl.X, bl.Y, cfg.Pichu.ThousandVolt.FollowSpeed, cfg.Pichu.ThousandVolt.Radius)
		case ballTornado:
			if !bl.Caught {
				chase(bl.X, bl.Y, cfg.Rowlet.Tornado.Speed, cfg.Rowlet.Tornado.Radius)
			}
		default:
			sp := cfg.ballSpeed(bl.K)
			if bl.K == ballFire {
				sp = c.g.fireBreathOf(bl.Ult).Speed // a Gigantamax Charizard's fire balls may fly at their own speed
			}
			hz = append(hz, hazard{thBall, bl.X, bl.Y, bl.DX * sp, bl.DY * sp, c.g.ballRadius(bl)})
		}
	}
	if f.Kind == vulpix && f.StormLeft > 0 {
		chase(f.StormX, f.StormY, cfg.Vulpix.IceStorm.FollowSpeed, cfg.Vulpix.IceStorm.Radius)
	}
	return hz
}

// safeDir is the unit step (or none) that keeps the bot farthest from every hazard over the next botHorizon
// seconds, walking at its own speed: each of the eight stick positions is played forward, with projectiles
// flying straight and chasers heading for wherever the bot is then. That finds the gap in a volley, which one
// "step aside" from the nearest arrow does not.
func (c *bctx) safeDir(hz []hazard) (float64, float64) {
	const step = 0.1
	p := c.p
	speed := c.g.walkSpeedOf(p)
	lag := botReact * dtBot
	bestScore, bx, by := math.Inf(-1), 0.0, 0.0
	pos := make([][2]float64, len(hz))
	fl := c.flames()
	for k := -1; k < 8; k++ {
		var ux, uy float64
		if k >= 0 {
			ux, uy = unit(float64(stickX[k]), float64(stickY[k]))
		}
		for i, h := range hz {
			pos[i] = [2]float64{h.x + h.vx*lag, h.y + h.vy*lag}
		}
		x, y, score := p.X, p.Y, math.Inf(1)
		for t := step; t <= botHorizon+1e-9; t += step {
			x = math.Min(math.Max(x+ux*speed*step, 0), c.g.court.Length)
			y = math.Min(math.Max(y+uy*speed*step, 0), c.g.court.Width)
			for i, h := range hz {
				nx, ny := pos[i][0]+h.vx*step, pos[i][1]+h.vy*step
				if h.kind == thChase {
					dx, dy := unit(x-pos[i][0], y-pos[i][1])
					nx, ny = pos[i][0]+dx*math.Hypot(h.vx, h.vy)*step, pos[i][1]+dy*math.Hypot(h.vx, h.vy)*step
				}
				// the nearest they get during the step, so a fast projectile cannot jump over the bot between two samples
				cx, cy := closestOnSegment(x, y, pos[i][0], pos[i][1], nx, ny)
				score = math.Min(score, math.Hypot(x-cx, y-cy)-h.r-c.pr)
				pos[i] = [2]float64{nx, ny}
			}
			for _, bl := range fl {
				x0, y0 := c.flameAt(bl, t-step+lag)
				x1, y1 := c.flameAt(bl, t+lag)
				cx, cy := closestOnSegment(x, y, x0, y0, x1, y1)
				score = math.Min(score, math.Hypot(x-cx, y-cy)-c.g.ghostFireOf(bl.Ult).Radius-c.pr)
			}
		}
		if k < 0 {
			score -= 1 // standing still only if nothing else is any better
		}
		if score > bestScore {
			bestScore, bx, by = score, ux, uy
		}
	}
	return bx, by
}

// ballSpeed is how fast a projectile of this kind flies.
func (c Config) ballSpeed(kind int) float64 {
	switch kind {
	case ballFire:
		return c.Charizard.FireBreath.Speed
	case ballLeaf:
		return c.Chikorita.RazorLeaf.Speed
	case ballArrow:
		return c.Rowlet.Arrows.Speed
	case ballPhoton:
		return c.Mew.Photon.Speed
	case ballShade:
		return c.Mew.Teleport.Speed
	case ballSlash:
		return c.Rowlet.Tailwind.Slash.Speed
	case ballShadow:
		return c.Gengar.ShadowBall.Speed
	}
	return c.Pichu.ElectroBall.Speed
}

// lead is the unit direction from the bot to where the opponent will be in t seconds if it keeps going as it was.
func (c *bctx) lead(t float64) (float64, float64) {
	x := math.Min(math.Max(c.f.X+c.vx*t, 0), c.g.court.Length)
	y := math.Min(math.Max(c.f.Y+c.vy*t, 0), c.g.court.Width)
	if ux, uy := unit(x-c.p.X, y-c.p.Y); ux != 0 || uy != 0 {
		return ux, uy
	}
	return c.ux, c.uy
}

// rootedFor is how many more seconds the opponent is known to be unable to walk away.
func (c *bctx) rootedFor() float64 {
	f := c.f
	t := math.Max(math.Max(f.ParalyzeT, f.FrozenT), f.StunT)
	if f.Kind == snorlax || f.Kind == gyarados {
		t = math.Max(t, f.BeamT+f.SweepT+f.RechargeT)
	}
	if f.Kind == pichu { // charging a ball or casting Thunder roots it too
		t = math.Max(t, f.BallT)
		if f.ThunderLeft > 0 {
			t = math.Max(t, f.ThunderIn+float64(f.ThunderLeft-1)*c.g.cfg.Pichu.Thunder.Interval)
		}
	}
	if f.Held {
		t = math.Max(t, 1)
	}
	return t
}

// ---- the stick ----

var (
	stickX = [8]int{1, 1, 0, -1, -1, -1, 0, 1}
	stickY = [8]int{0, 1, 1, 1, 0, -1, -1, -1}
)

// dir8 is the 8-way stick position closest to the direction (vx, vy); (0, 0) if there is none.
func dir8(vx, vy float64) (int, int) {
	if math.Hypot(vx, vy) < 1e-9 {
		return 0, 0
	}
	k := (int(math.Round(math.Atan2(vy, vx)/(math.Pi/4))) + 8) % 8
	return stickX[k], stickY[k]
}

// inward pushes away from the walls, harder the closer it is to one.
func (c *bctx) inward() (float64, float64) {
	const m = 100.0
	push := func(v, hi float64) float64 {
		switch {
		case v < m:
			return 1 - v/m
		case v > hi-m:
			return -(1 - (hi-v)/m)
		}
		return 0
	}
	return push(c.p.X, c.g.court.Length), push(c.p.Y, c.g.court.Width)
}

// move is an Input that walks along (vx, vy), bent away from the walls, and aims at the opponent.
func (c *bctx) move(vx, vy float64) Input {
	ix, iy := c.inward()
	in := Input{AimX: c.ux, AimY: c.uy}
	in.DX, in.DY = dir8(vx+ix*1.5, vy+iy*1.5)
	return in
}

func (c *bctx) stay() Input { return Input{AimX: c.ux, AimY: c.uy} }

// ---- Pichu ----

// Pichu keeps out of the opponent's reach and throws Electro Balls. A Volt Tackle is its way out of danger,
// and the two uses it has left then go at the opponent; a paralyzed (or otherwise rooted) opponent gets Thunder.
func (b *Bot) pichu(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	vt, bc := g.cfg.Pichu.VoltTackle, g.cfg.Pichu.ElectroBall
	if p.ThunderLeft > 0 || p.BallT > 0 || p.UltT > 0 || p.FrozenT > 0 || p.Held {
		return c.stay() // rooted: nothing to decide
	}
	th := c.th
	if p.Charge >= g.cfg.Pichu.Ultimate.Max && g.cfg.Pichu.ThousandVolt.Reach.hits(f) { // the ultimate is charged: the bolts find the opponent wherever it goes
		in := c.stay()
		in.Ult = true
		return in
	}
	volley := f.Kind == rowlet && f.ArrowT > 0 // the arrows go where it stands when they leave: do not be rooted
	canDash := p.DashT == 0 && p.VoltTailT == 0 && (p.VoltLeft > 0 || p.DashCD == 0)
	// aligned reports whether a dash along the best 8-way direction would touch the opponent.
	aligned := func() (int, int, bool) {
		dx, dy := dir8(c.ux, c.uy)
		if dx == 0 && dy == 0 || !vt.Reach.hits(f) {
			return 0, 0, false
		}
		ux, uy := unit(float64(dx), float64(dy))
		hit := segDist(f.X, f.Y, p.X, p.Y, p.X+ux*vt.Distance, p.Y+uy*vt.Distance) <= vt.Radius+c.fr-3
		return dx, dy, hit
	}

	// An opponent that cannot walk away is the time for Thunder, unless something is coming at the bot: the cast
	// roots it for seconds.
	if p.VoltLeft == 0 && c.rootedFor() >= 0.6 && th.kind == thNone && !volley && p.ThunderCD == 0 && g.cfg.Pichu.Thunder.Reach.hits(f) { // never interrupt a running chain for Thunder: finish all three dashes first
		in := c.stay()
		in.Thunder = true
		return in
	}

	if th.kind != thNone && th.eta <= botHorizon {
		if canDash && th.eta <= 0.5 && th.kind != thShadow && th.kind != thChase {
			in := c.stay()
			in.Skill = true
			in.DX, in.DY = dir8(th.ax, th.ay)
			return in
		}
		return c.move(th.ax, th.ay)
	}

	// A running chain is always finished: all three dashes go at the opponent before anything else is cast,
	// so the uses are never left to expire. Closing in counts too, however far the opponent ran.
	if p.VoltLeft > 0 {
		b.voltT = 2 // and whatever follows the chain is a combo, below
		if p.DashT == 0 && p.VoltTailT == 0 {
			if dx, dy, ok := aligned(); ok {
				in := c.stay()
				in.Skill, in.DX, in.DY = true, dx, dy
				return in
			}
			return c.move(c.ux, c.uy) // close in until a dash can reach
		}
		return c.stay() // mid-dash or mid-slap: hold still, the next use comes the moment it ends
	}
	// The chain is done: combo into Thunder on someone who cannot walk away, else an Electro Ball.
	if b.voltT > 0 {
		b.voltT -= botEvery * dtBot
		if p.DashT == 0 && p.VoltTailT == 0 && th.kind == thNone && !volley {
			if c.rootedFor() >= 0.6 && p.ThunderCD == 0 && g.cfg.Pichu.Thunder.Reach.hits(f) {
				b.voltT = 0
				in := c.stay()
				in.Thunder = true
				return in
			}
			if p.BallCD == 0 && bc.Reach.hits(f) {
				b.voltT = 0
				in := c.stay()
				in.Ball = true
				return in
			}
		}
	}
	if canDash && p.VoltLeft == 0 && b.rng.Float64() < 0.5 {
		if dx, dy, ok := aligned(); ok {
			in := c.stay()
			in.Skill, in.DX, in.DY = true, dx, dy
			return in
		}
	}

	// Stand where the opponent cannot reach and circle: outside its longest attack, if it has a long one. The
	// ball roots Pichu while it charges, so it is only thrown from out there (or at someone who cannot move).
	lo := 260.0
	if f.Kind == snorlax {
		lo = g.cfg.Snorlax.IcePunch.Distance + g.cfg.Snorlax.IcePunch.Radius + c.fr + 30
	}
	if p.BallCD == 0 && !volley && bc.Reach.hits(f) && (c.dist >= lo || c.rootedFor() > 0.6 && c.dist >= 100) {
		in := c.stay()
		in.Ball = true
		return in
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case c.dist < lo:
		return c.move(-c.ux+tx*0.6, -c.uy+ty*0.6)
	case c.dist > lo+150:
		return c.move(c.ux+tx*0.4, c.uy+ty*0.4)
	}
	return c.move(tx, ty)
}

// ---- Snorlax ----

// Snorlax walks slowly, so its Jump is what it answers danger with and what it attacks with: it goes over what
// runs along the ground and comes down on the opponent, then follows the landing with an Ice Punch. A frozen
// opponent gets the Hyper Beam at point-blank range, where it is hit the most times.
func (b *Bot) snorlax(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	jp, ip, hb := g.cfg.Snorlax.Jump, g.cfg.Snorlax.IcePunch, g.cfg.Snorlax.HyperBeam
	busy := p.BeamT > 0 || p.SweepT > 0 || p.RechargeT > 0 || p.PunchT > 0 || p.PunchLeft > 0 || p.PunchRecover > 0
	air := p.Z > 0 || p.VZ > 0
	if b.wasAir && !air {
		b.comboT = 1.0
	}
	b.wasAir = air
	b.comboT = math.Max(0, b.comboT-botEvery*dtBot)

	if p.SleepT > 0 || p.FrozenT > 0 || p.Held || busy { // asleep it can do nothing (paralysis only slows walking, skills still work)
		return c.stay()
	}
	if air {
		return c.move(c.ux, c.uy) // steer the landing onto the opponent
	}
	if p.Charge >= g.cfg.Snorlax.Ultimate.Max && float64(p.HP) <= 0.5*float64(g.maxHP(c.me)) && c.dist > 350 && c.th.kind == thNone { // hurt, charged, and nothing close or on its way: sleep it off
		in := c.stay()
		in.Ult = true
		return in
	}
	canJump := p.JumpCD == 0
	th := c.th
	toward := func() Input { return c.move(c.ux, c.uy) }

	if th.kind != thNone && th.eta <= botHorizon {
		jump := false
		switch th.kind {
		case thBall: // it has to still be coming when Snorlax is at the top, and not be there yet
			jump = canJump && th.eta >= 0.25 && th.eta <= 0.9
		case thPunch:
			jump = canJump && th.eta <= 0.5
		case thRush:
			jump = canJump
		}
		switch {
		case jump:
			in := toward()
			in.Skill = true
			return in
		case th.kind == thBall && canJump && th.eta > 0.9: // the moment to jump is coming: do not start anything slow
		case th.kind != thRush:
			return c.move(th.ax, th.ay)
		}
	}
	// Anything slow (a punch, a beam) is held back while projectiles are on their way or a volley is being aimed.
	danger := th.kind == thBall || f.Kind == rowlet && f.ArrowT > 0

	punchReady := p.PunchCD == 0 && ip.Reach.hits(f)
	punchRange := ip.Distance + ip.Radius + c.fr - 40

	// An opponent the punch froze (or that cannot walk for a good while) gets the beam whatever the distance: the
	// nearer it is the longer it stays in the beam, so Snorlax walks up to it if it can be there before the
	// opponent is free, and beams from where it stands if it cannot.
	rooted := c.rootedFor()
	if (f.FrozenT > 0 || rooted >= 0.8) && p.BeamCD == 0 && hb.Reach.hits(f) && !danger {
		walk := (c.dist - 150) / g.cfg.walkSpeedOf(snorlax)
		switch {
		case c.dist <= 150, c.dist <= hb.Length-50 && walk > rooted-0.3:
			in := c.stay()
			in.Beam = true
			return in
		}
		return toward()
	}

	if punchReady && !danger && c.dist <= punchRange && (b.comboT > 0 || c.rootedFor() > 0 || b.rng.Float64() < 0.5) {
		in := c.stay()
		in.AimX, in.AimY = c.lead(ip.ChargeDuration + c.dist/ip.Speed)
		in.Punch = true
		return in
	}

	// The beam needs no punch to land first: the further the opponent is, the longer the way round the fan, so it can hardly walk out of it, and a bot that waits for a punch
	// that cannot reach (or a foe that is out of reach of it) just stands there. Whatever is in the beam's length gets it.
	if p.BeamCD == 0 && hb.Reach.hits(f) && !danger && c.dist <= hb.Length-50 {
		in := c.stay()
		in.Beam = true
		return in
	}

	if canJump && !danger && c.dist >= 60 && c.dist <= 330 && f.Z <= jp.Reach.MaxHeight && b.rng.Float64() < 0.25 {
		in := toward()
		in.Skill = true
		return in
	}

	if c.dist > 120 {
		return toward()
	}
	return c.stay()
}

// ---- Chikorita ----

// Chikorita keeps a middle distance and scatters Razor Leaves, which fly at the opponent on their own; close in, it
// hops at it with the Leaf Slash or catches it in the Vine Whip, which roots it while the vines unfurl, so that is
// kept for when nothing is coming.
func (b *Bot) chikorita(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	ls, rl, vw := g.cfg.Chikorita.LeafSlash, g.cfg.Chikorita.RazorLeaf, g.cfg.Chikorita.VineWhip
	if p.LeafPhase == leafSlash && p.FrozenT == 0 && !p.Held {
		return c.move(c.ux, c.uy) // each swing carries it the way the stick is held: at the opponent
	}
	if p.FrozenT > 0 || p.Held || p.vineBusy() || p.LeafPhase != leafNone || g.giantRooted(c.me) {
		return c.stay() // rooted (the Giant Vines root it too), or the leaf hop is moving it
	}
	th := c.th
	if th.kind != thNone && th.eta <= botHorizon {
		return c.move(th.ax, th.ay)
	}
	danger := f.Kind == rowlet && f.ArrowT > 0
	if gv := g.cfg.Chikorita.GiantVines; p.Charge >= g.cfg.Chikorita.Ultimate.Max && gv.Reach.hits(f) && !danger && c.dist <= gv.FollowSpeed*gv.TerminalTime*0.7 {
		in := c.stay()
		in.Ult = true // the head runs out and the vines come up where it catches the opponent
		return in
	}
	vineRange := vw.Length + c.fr - 20
	if p.VineCD == 0 && vw.Reach.hits(f) && c.dist <= vineRange && !danger && (c.rootedFor() > 0.4 || b.rng.Float64() < 0.5) {
		in := c.stay()
		in.Vine = true // a tap: straight at the opponent
		return in
	}
	if p.LeafCD == 0 && p.BoundT == 0 && ls.Reach.hits(f) && c.dist >= 60 && c.dist <= ls.JumpDistance+ls.SlashStep*2 && !danger && b.rng.Float64() < 0.3 {
		in := c.move(c.ux, c.uy)
		in.Skill = true
		return in
	}
	if p.RazorCD == 0 && rl.Reach.hits(f) && c.dist >= 180 && !danger && b.rng.Float64() < 0.8 {
		in := c.stay()
		in.Razor = true
		return in
	}
	const lo = 230.0
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case c.dist < 130:
		return c.move(-c.ux+tx*0.6, -c.uy+ty*0.6)
	case c.dist > lo+120:
		return c.move(c.ux+tx*0.3, c.uy+ty*0.3)
	}
	return c.move(tx, ty)
}

// ---- Ash ----

// Ash (and Machamp, who has the same skills) is a brawler: it punches, smashes and kicks whenever it has the chance.
func (b *Bot) ash(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	bc := g.brawler(c.me)
	ts, cp := bc.TreeSlam, bc.CometPunch
	if p.FrozenT > 0 || p.Held || p.StunT > 0 || p.TreePhase != treeNone || p.CometT > 0 || p.MegaT > 0 || p.MegaJT > 0 || p.KickPhase != kickNone || p.UpPhase != upNone || p.LpT > 0 || p.BpT > 0 || p.BpS > 0 {
		return c.stay() // rooted, or it moves itself
	}
	if p.CvT > 0 || p.CvLeft > 0 || p.BurstQ {
		return c.move(c.ux, c.uy) // a volley slides along the stick: keep it on the opponent for the next punch
	}
	th := c.th
	if th.kind != thNone && th.eta <= botHorizon {
		return c.move(th.ax, th.ay)
	}
	danger := f.Kind == rowlet && f.ArrowT > 0 || f.TreePhase == treeSmash || f.TreePhase == treeSwing                                                         // arrows, or a tree about to come down: nothing that closes in
	if lp := g.cfg.Machamp.Gigantamax.LightningPunch; p.gigantamax() && p.LpCD == 0 && p.Z == 0 && lp.Reach.hits(f) && c.dist <= lp.Distance*0.85 && !danger { // the Lightning Punch: it gathers on the spot with the fist on the foe
		in := c.stay()
		in.Kick = true
		return in
	}
	if bp := g.cfg.Machamp.Gigantamax.BurstPunch; p.gigantamax() && p.BpCD == 0 && p.Z == 0 && !danger && c.burstGap(bp) <= bp.Distance+bp.Radius*0.7 && (p.LpCD > 0 || c.rootedFor() >= bp.SlideDuration+bp.ChargeDuration) && b.rng.Float64() < 0.6 { // the Burst Punch (with the Lightning Punch ready it waits until that has pinned the foe down): the foe will be inside the cylinder it bursts in once the slide has taken it as near as it goes
		in := c.stay()
		if bp.SlideDistance > 0 && bp.SlideDuration > 0 {
			in = c.move(c.ux, c.uy) // the slide goes along the stick: at the foe, not away from it
		}
		in.Skill = true
		return in
	}
	if p.Kind == machamp && p.GmaxT == 0 && p.Charge >= g.cfg.Machamp.Ultimate.Max && !danger && c.dist <= 600 { // the ultimate, as soon as it is charged and the opponent is in reach
		in := c.stay()
		in.Ult = true
		return in
	}

	// The Megaton Punch goes where the opponent is as it starts: it is for one that cannot move out of the way, and now and then for one that may not.
	mp := bc.MegatonPunch
	mega := p.Kind == ash && p.MegaCD == 0 && p.Charge >= g.cfg.Ash.Ultimate.Max && mp.Reach.hits(f) && c.dist <= mp.Distance*0.8 && !danger &&
		(c.rootedFor() >= (mp.RingDuration+mp.BallDuration)*0.8 || b.rng.Float64() < 0.15)
	if mega {
		return Input{Mega: true}
	}
	punch := p.Kind != ash && p.CometCD == 0 && cp.Reach.hits(f) && c.dist <= cp.Distance*0.45+c.fr // only up close, else the fists fall short // Machamp's Comet Punch; Ash's main button is the volley
	vp := g.cfg.Ash.CometPunchV2
	volley := p.Kind == ash && p.CvCD == 0 && p.Z == 0 && vp.Reach.hits(f) && c.dist <= vp.Length+vp.StepDistance+c.fr // each volley that hits is a level, and the last is followed by the Burst Punch
	volleyIn := func() Input {
		in := c.move(c.ux, c.uy) // the punches slide along the stick
		in.Volley = true
		return in
	}
	smash := p.Kind == ash && p.TreeCD == 0 && p.Z == 0 && ts.Reach.hits(f) && c.dist <= ts.JumpDistance+ts.TrunkLength*0.8 // Machamp has no tree
	hk := bc.HighJumpKick
	kick := p.KickCD == 0 && p.Z == 0 && hk.Reach.hits(f) && c.dist <= hk.SlideDistance+hk.KickDistance*0.8 && !p.gigantamax()
	kickIn := func() Input { // slides at the opponent, then kicks it
		in := c.move(c.ux, c.uy)
		in.Kick = true
		return in
	}
	uc := bc.Uppercut // Machamp's main skill: slides at the opponent and rushes in to throw it up
	upper := p.Kind == machamp && !p.gigantamax() && p.UpCD == 0 && p.Z == 0 && uc.Reach.hits(f) && c.dist <= uc.SlideDistance+uc.RushDistance*0.8
	upperIn := func() Input {
		in := c.move(c.ux, c.uy)
		in.Skill = true
		return in
	}
	if volley && !danger && b.rng.Float64() < 0.6 {
		return volleyIn()
	}
	if smash && !danger && c.dist <= ts.JumpDistance+ts.TrunkLength*0.5 && b.rng.Float64() < 0.25 {
		in := c.move(c.ux, c.uy)
		in.Skill = true
		return in
	}
	if p.Kind == machamp && upper && (f.Kind == snorlax || f.Kind == charizard) {
		if keep := c.closeDanger(); keep > 0 && c.dist <= keep {
			// Inside Ice Punch / Seismic Toss reach while it is ready: Uppercut out sideways instead of
			// walking into it — the slide carries Machamp out of the punish line.
			in := c.move(-c.uy*b.strafe, c.ux*b.strafe)
			in.Skill = true
			return in
		}
	}
	// Machamp combo: Uppercut > Comet Punch (up close) > High Jump Kick.
	if upper && !danger && c.dist > 100 {
		return upperIn()
	}
	if punch && !danger {
		in := c.stay()
		in.Comet = true
		return in
	}
	if kick && !danger && c.dist > 150 {
		return kickIn()
	}
	if c.dist > 110 {
		return c.move(c.ux, c.uy)
	}
	return c.stay()
}

// ---- Charizard ----

// Charizard breathes fire while it walks, which costs it nothing, so it does that from a distance; its Seismic Toss
// is the big hit and has to run into the opponent, so it closes in for it when it is ready. A flight is a fast way
// to cross the court, and ends in a ring of fire balls, so it is taken now and then, not only to run.
func (b *Bot) charizard(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	cz := g.charizardP(p) // the Gigantamax Charizard plays by its own numbers
	ts, fb, fly := cz.SeismicToss, cz.FireBreath, cz.Fly
	if p.gigantamax() { // the Meteor Shower is on the toss's button: fire it down the lane at a foe it reaches
		ms := g.cfg.Charizard.Gigantamax.MeteorShower
		ts = SeismicTossCfg{Reach: ms.Reach, Length: ms.Distance * 0.9, Speed: math.MaxFloat64} // no lead: it is aimed where the foe is
	}
	if p.FrozenT > 0 || p.Held || p.TossPhase != tossNone || p.InfT > 0 || p.MetT > 0 {
		return c.stay() // rooted (calling its bird too), or the run (and the lift) moves it
	}
	th := c.th
	danger := f.Kind == rowlet && f.ArrowT > 0
	if p.GmaxT == 0 && p.Charge >= g.cfg.Charizard.Ultimate.Max && !danger && p.FlyT == 0 && p.BreathT == 0 && p.Z == 0 && c.dist <= 600 { // the ultimate, as soon as it is charged and the opponent is in reach
		in := c.stay()
		in.Ult = true
		return in
	}
	var in Input
	if th.kind != thNone && th.eta <= botHorizon {
		in = c.move(th.ax, th.ay)
	} else {
		tossRange := ts.Length + g.radius(c.fs) - 30
		tx, ty := -c.uy*b.strafe, c.ux*b.strafe
		switch {
		case p.TossCD == 0 && ts.Reach.hits(f) && c.dist <= tossRange && !danger && (c.rootedFor() > 0.3 || b.rng.Float64() < 0.6):
			in = c.stay()
			in.Toss = true
			in.AimX, in.AimY = c.lead(c.dist / ts.Speed)
			return in
		case p.TossCD == 0 && ts.Reach.hits(f):
			in = c.move(c.ux+tx*0.3, c.uy+ty*0.3) // close in for the toss
		case c.dist < 200:
			in = c.move(-c.ux+tx*0.6, -c.uy+ty*0.6)
		case c.dist > 450:
			in = c.move(c.ux+tx*0.3, c.uy+ty*0.3)
		default:
			in = c.move(tx, ty)
		}
	}
	if p.gigantamax() { // the main button calls the bird of fire: it needs the foe on the ground (the burst is a ground attack) and in sight
		if p.FlyCD == 0 && p.InfT == 0 && p.Z == 0 && cz.Inferno.Reach.hits(f) && th.kind == thNone && b.rng.Float64() < 0.2 {
			in = c.stay()
			in.Skill = true
		}
	} else if p.FlyCD == 0 && p.FlyT == 0 && p.Z == 0 && p.TossCD == 0 && ts.Reach.hits(f) && c.dist > ts.Length+g.radius(c.fs)-30 && th.kind == thNone && !danger {
		in.Skill = true // the toss is ready but the foe is out of its reach: fly in first (the toss can start in the air), the flight is faster than walking
	} else if p.FlyCD == 0 && p.FlyT == 0 && p.Z == 0 && fly.RingCount > 0 && th.kind == thNone && c.dist < fly.RingLength*0.7 && b.rng.Float64() < 0.15 {
		in.Skill = true // up, and a ring of fire where it comes down
	}
	if p.BreathCD == 0 && p.BreathT == 0 && fb.Reach.hits(f) && c.dist >= 150 && b.rng.Float64() < 0.7 {
		in.Fire = true // it walks while it breathes
	}
	return in
}

// ---- Vulpix ----

// closeDanger is the reach of a foe's close-range punish that is ready to use (Snorlax's Ice Punch, Charizard's
// Seismic Toss, the Gigantamax one's included): riding or walking inside it while the skill is off cooldown is
// suicide, so a bot keeps outside it and only closes in while the skill cools down. 0: no such skill is ready.
func (c *bctx) closeDanger() float64 {
	g, f := c.g, c.f
	switch f.Kind {
	case snorlax:
		if ip := g.cfg.Snorlax.IcePunch; f.PunchCD == 0 && ip.Reach.hits(c.p) {
			return ip.Distance + ip.Radius + c.pr
		}
	case charizard:
		ts := g.cfg.Charizard.SeismicToss
		if f.GmaxT > 0 {
			ms := g.cfg.Charizard.Gigantamax.MeteorShower
			ts = SeismicTossCfg{Reach: ms.Reach, Length: ms.Distance, Radius: ms.Width / 2}
		}
		if f.TossCD == 0 && ts.Reach.hits(c.p) {
			return ts.Length + ts.Radius + c.pr
		}
	case jigglypuff:
		// Jigglypuff is kept at a distance whatever is on cooldown: the roll into its kick covers the most ground
		// of its close skills (the slap combo and the stomp reach less), and Sing's notes are easier to dodge far off.
		jp := g.cfg.Jigglypuff
		return math.Max(jp.RollKick.RollDistance+jp.RollKick.KickRadius, jp.Combo.Ground.LungeDistance+jp.Combo.Ground.Length) + c.pr
	}
	return 0
}

// botRingRadius is how far from the foe's centre the Vulpix bot walks the Freeze Beam's end when it walls the foe in
// before Glaciate: far enough that the pillars (and the foe inside them) do not shove each other, near enough that
// the ring of them has no gap.
func botRingRadius(g *Game, fr float64) float64 {
	return math.Max(90, fr+g.cfg.Vulpix.FreezeBeam.PillarRadius*2.2)
}

// botOuterRingRadius is the second ring of the wall, far enough outside the first that its pillars grow too (a pillar
// does not come up within 1.5 radii of another).
func botOuterRingRadius(g *Game, fr float64) float64 {
	return botRingRadius(g, fr) + g.cfg.Vulpix.FreezeBeam.PillarRadius*2.5
}

// foeBoxed says whether the bot's own pillars stand round the foe in most directions, so it cannot simply walk out
// of Glaciate's circle: of the eight ways out, at least six have a pillar standing on the ring the beam walks.
func (c *bctx) foeBoxed() bool {
	ring := botRingRadius(c.g, c.fr)
	tol := c.g.cfg.Vulpix.FreezeBeam.PillarRadius * 1.6
	var shut [8]bool
	for i := range c.balls {
		b := &c.balls[i]
		if b.K != ballPillar || b.HP <= 0 || c.g.side(b.Owner) != c.g.side(c.me) {
			continue
		}
		dx, dy := b.X-c.f.X, b.Y-c.f.Y
		if math.Abs(math.Hypot(dx, dy)-ring) > tol {
			continue
		}
		shut[int(math.Round(math.Atan2(dy, dx)/(math.Pi/4)))&7] = true
	}
	n := 0
	for _, v := range shut {
		if v {
			n++
		}
	}
	return n >= 6
}

// Vulpix opens with the Ice Storm, which chases the opponent and strikes where it stands, and keeps its distance while that works. The
// Frost Field is its way in: it rides the iceberg at the opponent, which bursts on it. The Freeze Beam raises a wall of pillars
// in the way of an opponent that is within the beam's length (it roots Vulpix while it runs, so it is only tried now and then).
// Against a foe whose close-range punish is ready (closeDanger) it does not ride in at all: it keeps outside that
// reach, and if the foe gets inside it, the iceberg is its way out, ridden away to make distance. Only while that
// skill is on cooldown does it close in and ride at the foe as usual.
func (b *Bot) vulpix(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	fs, is, fb := g.cfg.Vulpix.FrostField, g.cfg.Vulpix.IceStorm, g.cfg.Vulpix.FreezeBeam
	if p.FrozenT > 0 || p.Held || p.StunT > 0 {
		return c.stay()
	}
	keep := c.closeDanger() // stay outside this while the foe's close punish is ready
	if keep > 0 {
		keep += fs.BotKeepMargin
	}
	if p.FrostT > 0 {
		if keep > 0 && c.dist < keep {
			return c.move(-c.ux-c.uy*b.strafe*0.4, -c.uy+c.ux*b.strafe*0.4) // ride away: the punish is ready
		}
		if keep > 0 {
			return c.move(-c.uy*b.strafe, c.ux*b.strafe) // out of reach already: circle, do not ride back in
		}
		return c.move(c.ux, c.uy) // the ride cannot stop: it is aimed at the opponent
	}
	th := c.th
	if th.kind != thNone && th.eta <= botHorizon {
		return c.move(th.ax, th.ay)
	}
	danger := f.Kind == rowlet && f.ArrowT > 0
	gl, u := g.cfg.Vulpix.Glaciate, g.cfg.Vulpix.Ultimate
	// From bot_prepare_percent of the charge (95% by default) it prepares Glaciate instead of saving the beam for
	// later: the Freeze Beam walls the foe in first (steerBeam walks the ring), and the ultimate is only cast once
	// the foe is boxed in by the pillars, or rooted where it stands -- cast at a foe free to walk, it just walks out.
	prep := gl.BotPreparePercent > 0 && p.Charge >= u.Max*gl.BotPreparePercent && p.UltT == 0
	if p.Charge >= u.Max && p.UltT == 0 && !danger && gl.Reach.hits(f) && c.dist <= gl.Distance+gl.Radius*0.8 && (!prep || c.foeBoxed() || c.rootedFor() > 1) {
		in := c.stay() // the ultimate is charged and the foe is where the icicles will come down: Glaciate
		in.Ult = true
		return in
	}
	if prep && p.FBeamCD == 0 && !danger && c.rootedFor() == 0 && c.dist >= 120 && c.dist >= keep && c.dist <= fb.Length-botOuterRingRadius(g, c.fr) {
		in := c.stay()
		in.Freeze = true // wall the foe in for the ultimate: steerBeam walks the end of the beam round it
		return in
	}
	stormReach := is.FollowSpeed*float64(is.Strikes)*is.Interval + is.Radius + c.fr
	if p.StormCD == 0 && p.StormLeft == 0 && is.Reach.hits(f) && c.dist <= stormReach && !danger && b.rng.Float64() < 0.7 {
		in := c.stay()
		in.Storm = true
		return in
	}
	if keep > 0 && c.dist < keep && p.FrostCD == 0 && !danger {
		in := c.move(-c.ux-c.uy*b.strafe*0.4, -c.uy+c.ux*b.strafe*0.4)
		in.Skill = true // the iceberg is the way out: ride away and make distance
		return in
	}
	if keep == 0 && !prep && p.FrostCD == 0 && fs.Reach.hits(f) && c.dist >= 120 && c.dist <= fs.SlideSpeed*fs.SprayDuration*0.85 && !danger && b.rng.Float64() < 0.35 {
		in := c.move(c.ux, c.uy)
		in.Skill = true
		return in
	}
	chance := 0.25 // a wall of pillars, now and then
	if fb.Damage > 0 && fb.Reach.hits(f) {
		chance = 0.5 // the beam itself hurts and freezes: it is an attack
	}
	if p.FBeamCD == 0 && c.dist >= 120 && c.dist >= keep && c.dist <= fb.Length*0.8 && !danger && c.rootedFor() == 0 && b.rng.Float64() < chance {
		in := c.stay()
		in.Freeze = true // aimed at the opponent: the beam starts toward it
		return in
	}
	lo := 260.0
	if keep > lo {
		lo = keep
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case c.dist < 170 || c.dist < keep:
		return c.move(-c.ux+tx*0.6, -c.uy+ty*0.6)
	case prep && c.dist > fb.Length-botOuterRingRadius(g, c.fr):
		return c.move(c.ux+tx*0.3, c.uy+ty*0.3) // preparing: close to where the beam can walk its ring round the foe
	case c.dist > lo+160:
		return c.move(c.ux+tx*0.3, c.uy+ty*0.3)
	}
	return c.move(tx, ty)
}

// ---- Gengar ----

// Gengar keeps a middle distance and shoots Shadow Balls where the opponent is going to be, with Ghost Fire when it
// comes close. Shadow Sneak is both its way out (nothing at height 0 can touch it under the ground) and its way in: it
// slips towards the opponent so that its shadow, which keeps the opponent from starting a skill, falls on it, and comes
// up beside it to cast.
func (b *Bot) gengar(c *bctx) Input {
	g, p, f := c.g, c.p, c.f
	ss, gf, sb := g.cfg.Gengar.ShadowSneak, g.cfg.Gengar.GhostFire, g.cfg.Gengar.ShadowBall
	if p.FrozenT > 0 || p.Held || p.StunT > 0 {
		return c.stay()
	}
	if p.SneakT > 0 { // under the ground: it can only walk, and walks at the opponent to put its shadow on it
		in := c.move(-c.uy*b.strafe, c.ux*b.strafe)
		if c.dist > ss.ShadowRadius*0.5 {
			in = c.move(c.ux, c.uy)
		}
		// Ghost Fire works under the ground too, and nothing at height 0 can answer it there: fire as soon as it is ready and the opponent is in the ring
		if p.GFireCD == 0 && gf.Reach.hits(f) && c.dist <= gf.RingRadius*0.8 {
			in.GFire = true
		}
		return in
	}
	danger := f.Kind == rowlet && f.ArrowT > 0
	if p.GmaxT == 0 && p.Charge >= g.cfg.Gengar.Ultimate.Max && !danger && p.Z == 0 && p.SBallT == 0 && c.dist <= 600 { // the ultimate, as soon as it is charged and the opponent is in reach
		in := c.stay()
		in.Ult = true
		return in
	}
	if p.gigantamax() {
		return b.gengarGmax(c, danger)
	}
	th := c.th
	if th.kind != thNone && th.eta <= botHorizon {
		in := c.move(th.ax, th.ay)
		if th.eta <= 0.5 && p.SneakCD == 0 && p.Z == 0 {
			in.Skill = true // under the ground it is out of reach
		}
		return in
	}
	reach := sb.Speed * 1.5 // a straight ball keeps its aim for about this far
	if p.GFireCD == 0 && gf.Reach.hits(f) && c.dist <= gf.RingRadius*0.8 && !danger && b.rng.Float64() < 0.6 {
		in := c.stay()
		in.GFire = true
		return in
	}
	if p.SBallCD == 0 && sb.Reach.hits(f) && c.dist <= reach && c.dist >= sb.SlamRadius*0.5 && !danger && (c.rootedFor() > 0.3 || b.rng.Float64() < 0.5) {
		// at where the opponent will be when the ball, which is still to be charged, reaches it: only the way matters
		flight := sb.ChargeTime + c.dist/sb.Speed
		x := math.Min(math.Max(c.f.X+c.vx*flight, 0), g.court.Length)
		y := math.Min(math.Max(c.f.Y+c.vy*flight, 0), g.court.Width)
		in := c.stay()
		if dx, dy := x-p.X, y-p.Y; math.Hypot(dx, dy) > 1e-9 {
			n := math.Hypot(dx, dy)
			in.SBall, in.CastX, in.CastY = true, dx/n, dy/n
			return in
		}
	}
	if p.SneakCD == 0 && p.Z == 0 && c.dist > 280 && !danger && b.rng.Float64() < 0.2 {
		in := c.move(c.ux, c.uy)
		in.Skill = true // in under the ground to silence it
		return in
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	switch {
	case c.dist < 160:
		return c.move(-c.ux+tx*0.6, -c.uy+ty*0.6)
	case c.dist > 400:
		return c.move(c.ux+tx*0.3, c.uy+ty*0.3)
	}
	return c.move(tx, ty)
}

// gengarGmax plays the Gigantamax Gengar: it licks a foe in reach of the tongue (the tongue is aimed as it gathers and a foe that walks off the line
// escapes it, so the bot only tries when the foe is well inside the length), devours one that is inside the pull but not yet close, breathes its fan of fire at one within the flames' ring,
// and otherwise closes in to the length of the tongue.
func (b *Bot) gengarGmax(c *bctx, danger bool) Input {
	g, p, f := c.g, c.p, c.f
	gg := g.cfg.Gengar.Gigantamax
	gf := gg.GhostFire
	if p.LickPhase != lickNone || p.Z != 0 {
		return c.stay() // the lick roots it
	}
	if p.LickCD == 0 && gg.Lick.Reach.hits(f) && !f.Held && c.dist <= gg.Lick.Length*0.8 && !danger {
		in := c.stay()
		in.Skill = true
		return in
	}
	if p.DevourCD == 0 && gg.Devour.Reach.hits(f) && c.dist <= gg.Devour.GravityRadius && c.dist > gg.Devour.SilenceRadius && !danger && b.rng.Float64() < 0.5 {
		in := c.stay()
		in.SBall = true
		return in
	}
	if p.GFireCD == 0 && gf.Reach.hits(f) && c.dist <= gf.RingRadius*0.8 && !danger && b.rng.Float64() < 0.6 {
		in := c.stay()
		in.GFire = true
		return in
	}
	tx, ty := -c.uy*b.strafe, c.ux*b.strafe
	if c.dist > gg.Lick.Length*0.6 {
		return c.move(c.ux+tx*0.3, c.uy+ty*0.3)
	}
	return c.move(tx, ty)
}

// burstGap is how far the foe is from the Burst Punch's caster once its slide (toward the foe, a fixed distance) is over.
func (c *bctx) burstGap(bp BurstPunchCfg) float64 {
	if bp.SlideDistance > 0 && bp.SlideDuration > 0 {
		return math.Abs(c.dist - bp.SlideDistance)
	}
	return c.dist
}
