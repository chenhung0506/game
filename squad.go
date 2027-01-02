package main

import (
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// A squad is a team room, 2v2 or 3v3. People sit in the seats of the two teams, which are the slots of the game (a slot's team is its
// number mod 2), move to any free seat while nobody has started, and choose a character. "開始對戰" (start) fills every seat still empty
// with a computer of a random character. A match that ends is shown and then played again with the same line-up until someone chooses
// again. It is a room of its own beside the duels, so nothing about those changes. The "1v2" is the same room with one person in it:
// slot 2 stays empty, the computers are slots 1 and 3, and the match starts as soon as the person has chosen.
type squad struct {
	views   [2][]byte // this tick's snapshot for a side that cannot see someone in the grass; nil = the common one (set by step)
	id      string    // "q" and the number it was opened as (never shown to players)
	n       int
	mode    string
	mu      sync.Mutex
	g       *Game
	size    int               // seats per team: 2 or 3; the game has 2*size slots
	c       [maxSlots]*client // the people, by the game slot they sit in
	pick    [maxSlots]int     // what each person chose; -1 until they do
	bots    [maxSlots]*Bot    // the computers of the match that is on, by slot
	started bool              // someone pressed start: the match and its replays are on (not used by a 1v2)
	running bool
	overAt  time.Time // zero while a match is in progress
	winner  int
	wait    int       // ticks of countdown left before the bout starts
	since   time.Time // since when it has been open
	bonus   int       // a solo squad's extra HP for its person, in percent (0 to boostMax, a multiple of easeStep)
	solo    bool      // one person alone against the two computers ("1v2"): slot 2 stays empty (fallen from the start) and nobody else joins
}

// seatOrder is the order newcomers are seated in: the host's team first, so whoever joins is a teammate until they move.
var seatOrder = [maxSlots]int{0, 2, 4, 1, 3, 5}

var noPicks = [maxSlots]int{-1, -1, -1, -1, -1, -1}

// people is how many persons are in the squad.
func (s *squad) people() int {
	n := 0
	for _, c := range s.c {
		if c != nil {
			n++
		}
	}
	return n
}

// joinable is whether a newcomer can take a seat: someone is waiting in it, a seat is free and no match is on.
func (s *squad) joinable() bool {
	n := s.people()
	return !s.solo && !s.started && n > 0 && n < 2*s.size
}

func (s *squad) playing() bool {
	if s.solo {
		return s.c[0] != nil && s.pick[0] >= 0
	}
	return s.started
}

// reset starts the match over with the same characters; in a solo squad the empty slot is down from the start and the person
// stands in the middle.
func (s *squad) reset() {
	s.g.Reset()
	if s.solo {
		s.g.P[2].HP = 0
		s.g.P[0].Y = s.g.court.Width / 2
	}
}

// openSquad makes a squad room of size seats a team with c in its first seat. Must be called with h.mu held; nil when there are too
// many rooms.
func (h *hub) openSquad(mode string, size int, c *client, solo bool) (*squad, int, bool) {
	if len(h.rooms)+len(h.squads) >= maxRooms {
		return nil, 0, false
	}
	h.seq++
	s := &squad{id: "q" + strconv.Itoa(h.seq), n: h.seq, mode: mode, size: size, g: NewTeamGame(h.cfg, mode, 2*size), winner: -1, pick: noPicks, since: time.Now(), solo: solo}
	s.c[0] = c
	h.squads[s.id] = s
	return s, 0, true
}

// joinSquad seats c in the squad the player picked from the menu, if it can still be joined; it returns the slot.
func (h *hub) joinSquad(id string, c *client) (*squad, int, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.squads[id]
	if s == nil {
		return nil, 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.joinable() {
		return nil, 0, false
	}
	for _, slot := range seatOrder {
		if slot < 2*s.size && s.c[slot] == nil {
			s.c[slot], s.pick[slot] = c, -1
			return s, slot, true
		}
	}
	return nil, 0, false
}

// leaveSquad removes c. The others stay; if a match was on, it is called off and they all go back to choose again.
func (h *hub) leaveSquad(s *squad, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	slot := c.squadIdx
	if s.c[slot] != c {
		return
	}
	close(c.send) // only closed under s.mu, which is also held while broadcasting
	s.c[slot], s.pick[slot] = nil, -1
	if s.people() == 0 {
		delete(h.squads, s.id)
		return
	}
	if s.playing() {
		s.started, s.pick = false, noPicks
		s.overAt, s.winner = time.Time{}, -1
	}
	s.broadcastLobby()
}

// move takes c to another seat, with what it chose. It is refused once a match is on, and for a seat that is taken or not there.
// Must be called with s.mu held.
func (s *squad) move(c *client, slot int) bool {
	if s.solo || s.playing() || slot < 0 || slot >= 2*s.size || s.c[slot] != nil {
		return false
	}
	old := c.squadIdx
	s.c[slot], s.pick[slot] = c, s.pick[old]
	s.c[old], s.pick[old] = nil, -1
	c.squadIdx = slot
	return true
}

// choose records the pick of the person in slot; a 1v2 starts at once. Must be called with s.mu held.
func (s *squad) choose(slot, kind int) bool {
	if s.playing() || kind < 0 || kind >= kinds || s.g.bans(kind) {
		return false
	}
	s.pick[slot] = kind
	if s.solo {
		s.begin()
	}
	return true
}

// setScene changes the ground between matches, letting go of a pick the new ground rules out. The pages get a new
// greeting, since the grass grounds carry their own base HP. Must be called with s.mu held.
func (s *squad) setScene(scene string) {
	if s.playing() {
		return
	}
	s.g.setScene(scene)
	for slot, c := range s.c {
		if c != nil {
			select {
			case c.send <- hiMessage(s.g.cfg, s.mode, s.g.court, slot):
			default:
			}
		}
	}
	for slot, k := range s.pick {
		if s.g.bans(k) {
			s.pick[slot] = -1
		}
	}
}

// start is the button of a team room: it is refused until everyone in the room has chosen. Must be called with s.mu held.
func (s *squad) start() bool {
	if s.solo || s.playing() || s.people() == 0 {
		return false
	}
	for slot, c := range s.c {
		if c != nil && s.pick[slot] < 0 {
			return false
		}
	}
	s.started = true
	s.begin()
	return true
}

// setBonus records the extra HP percent of a solo squad's person, which counts from the next match. It is refused in any other squad,
// while a match is on, and unless it is a multiple of easeStep up to boostMax. Must be called with s.mu held.
func (s *squad) setBonus(pct int) bool {
	if !s.solo || s.playing() || pct < 0 || pct > boostMax || pct%easeStep != 0 {
		return false
	}
	s.bonus = pct
	return true
}

// repick sends everyone back to the lobby once the result of a match is showing. Must be called with s.mu held.
func (s *squad) repick() bool {
	if s.overAt.IsZero() {
		return false
	}
	s.started, s.pick = false, noPicks
	s.overAt, s.winner = time.Time{}, -1
	return true
}

// begin starts the match: a computer of a random character in every seat without a person. Must be called with s.mu held.
func (s *squad) begin() {
	if !s.playing() {
		return
	}
	s.bots = [maxSlots]*Bot{}
	for slot := range s.g.P {
		switch {
		case s.c[slot] != nil:
			s.g.P[slot].Kind = s.pick[slot]
		case s.solo && slot == 2:
			s.g.P[slot].Kind = pichu // the empty slot never fights, but it needs a kind that exists
		default:
			s.bots[slot] = newBot(s.g.botKind(), uint64(time.Now().UnixNano())+uint64(slot))
			s.g.P[slot].Kind = s.bots[slot].kind
		}
	}
	s.g.Boost[0] = s.bonus
	s.reset()
	s.wait = s.g.cfg.countdownTicks()
	s.overAt, s.winner = time.Time{}, -1
	if !s.running {
		s.running = true
		go s.loop()
	}
}

// setManualAim is the room's setManualAim for a squad. Must be called with s.mu held.
func (s *squad) setManualAim(on bool) {
	if s.playing() || s.g.cfg.ManualAim == on {
		return
	}
	s.g.setManualAim(on)
}

// broadcastLobby tells each person who sits where, what they chose, and which seat is their own. Must be called with s.mu held.
// setNoUltimate is the room's setNoUltimate for a squad. Must be called with s.mu held.
func (s *squad) setNoUltimate(on bool) {
	if s.playing() || s.g.cfg.NoUltimate == on {
		return
	}
	s.g.setNoUltimate(on)
	for slot, c := range s.c {
		if c != nil {
			select {
			case c.send <- hiMessage(s.g.cfg, s.mode, s.g.court, slot):
			default:
			}
		}
	}
}

func (s *squad) broadcastLobby() {
	here := make([]bool, 2*s.size)
	for slot := range here {
		here[slot] = s.c[slot] != nil
	}
	for slot, c := range s.c {
		if c == nil {
			continue
		}
		msg, _ := json.Marshal(map[string]any{"t": "lobby", "squad": true, "solo": s.solo, "bonus": s.bonus, "on": s.playing(), "size": s.size, "you": slot, "picks": s.pick[:2*s.size], "here": here, "noult": s.g.cfg.NoUltimate, "manual": s.g.cfg.ManualAim, "scene": s.g.cfg.Scene})
		select {
		case c.send <- msg:
		default:
		}
	}
}

// broadcast must be called with s.mu held.
func (s *squad) broadcast(msg []byte) {
	for _, c := range s.c {
		if c == nil {
			continue
		}
		select {
		case c.send <- msg:
		default:
		}
	}
}

func (s *squad) loop() {
	t := time.NewTicker(time.Second / tickRate)
	defer t.Stop()
	var p pace
	for range t.C {
		start := time.Now()
		s.mu.Lock()
		if !s.playing() {
			s.running = false
			s.mu.Unlock()
			return
		}
		msg := s.step(time.Now())
		for slot, c := range s.c {
			if c == nil {
				continue
			}
			m := msg
			if v := s.views[slot%2]; v != nil {
				m = v
			}
			c.push(m)
		}
		s.mu.Unlock()
		p.tick(start, s.id)
	}
}

// step advances the match by one tick and returns the snapshot to send. Must be called with s.mu held while a match is on.
func (s *squad) step(now time.Time) []byte {
	var events []Event
	if s.wait > 0 {
		s.wait--
	} else if s.overAt.IsZero() {
		for slot, b := range s.bots {
			s.g.bot[slot] = b != nil // 禁用自動攻擊 never touches the computer
			if b != nil && s.g.P[slot].HP > 0 {
				s.g.P[slot].In = b.Decide(s.g, slot)
			}
		}
		events = s.g.Step(1.0 / tickRate)
		if w := s.g.Winner(); w >= 0 {
			s.overAt, s.winner = now, w
		}
	} else if now.Sub(s.overAt) > resultHold { // the same characters play again
		s.reset()
		s.wait = s.g.cfg.countdownTicks()
		for _, b := range s.bots {
			if b != nil {
				b.reset()
			}
		}
		s.overAt, s.winner = time.Time{}, -1
	}
	mx := make([]int, len(s.g.P))
	for i := range mx {
		mx[i] = s.g.maxHP(i)
	}
	snap := struct {
		T  string      `json:"t"`
		P  []Player    `json:"p"`
		E  []Event     `json:"e,omitempty"`
		B  []Ball      `json:"b,omitempty"`
		F  []Frost     `json:"f,omitempty"`
		FZ []FireZone  `json:"fz,omitempty"`
		SD []rockShard `json:"sd,omitempty"`
		RK []rockBall  `json:"rk,omitempty"`
		IC []icicle    `json:"ic,omitempty"`
		W  int         `json:"w"`
		EZ [2]int      `json:"ez"`
		MX []int       `json:"mx"` // each slot's full HP, which the page draws the bars against
		TR *Terrain    `json:"tr,omitempty"`
		CN float64     `json:"cn,omitempty"`
	}{"s", s.g.P, events, s.g.Balls, s.g.Frost, s.g.Fires, s.g.Shards, s.g.Rocks, s.g.Icicles, s.winner, s.g.Ease, mx, s.g.Terrain, float64(s.wait) / tickRate}
	msg, _ := json.Marshal(snap)
	for side := range s.views { // a side that cannot see a foe in the grass gets its own copy
		s.views[side] = nil
		if p, hidden := s.g.viewFor(side); hidden {
			snap.P = p
			s.views[side], _ = json.Marshal(snap)
		}
	}
	return msg
}

// serveSquad is the conversation with one person of a squad, from the greeting until the page goes. c.squad says which squad and
// c.squadIdx which seat (it changes when the person moves, so it is read under s.mu).
func (h *hub) serveSquad(c *client, conn *websocket.Conn) {
	s := c.squad
	s.mu.Lock()
	c.send <- hiMessage(s.g.cfg, s.mode, s.g.court, c.squadIdx)
	s.broadcastLobby()
	s.mu.Unlock()

	defer h.leaveSquad(s, c)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			c.readErr = err
			return
		}
		c.touch()
		var m struct {
			Pick   *int    `json:"pick"`
			Bonus  *int    `json:"bonus"`
			Repick bool    `json:"repick"`
			Seat   *int    `json:"seat"`
			Start  bool    `json:"start"`
			NoUlt  *bool   `json:"noult"`
			Manual *bool   `json:"manual"`
			Scene  *string `json:"scene"`
			Input
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		s.mu.Lock()
		if m.Pick != nil || m.Bonus != nil || m.Repick || m.Seat != nil || m.Start || m.NoUlt != nil || m.Manual != nil || m.Scene != nil {
			switch {
			case m.Pick != nil:
				s.choose(c.squadIdx, *m.Pick)
			case m.Seat != nil:
				s.move(c, *m.Seat)
			case m.Start:
				s.start()
			case m.NoUlt != nil:
				s.setNoUltimate(*m.NoUlt)
			case m.Manual != nil:
				s.setManualAim(*m.Manual)
			case m.Scene != nil:
				s.setScene(*m.Scene)
			case m.Bonus != nil:
				s.setBonus(*m.Bonus)
			default:
				s.repick()
			}
			s.broadcastLobby() // also when refused, so the page learns what is taken
			s.mu.Unlock()
			continue
		}
		in := m.Input
		in.DX, in.DY = clampDir(in.DX), clampDir(in.DY)
		in.Kick = false
		slot := c.squadIdx
		if s.g.P[slot].Kind == ash {
			in.Comet = false
		}
		s.g.P[slot].In = in
		s.mu.Unlock()
	}
}
