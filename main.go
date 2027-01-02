package main

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	tickRate   = 30
	maxRooms   = 1000             // rooms live in memory and every player nobody can be matched with opens one
	roundReset = 2 * time.Second  // between two bouts of a team match
	resultHold = 6 * time.Second  // how long the result stays up before the next match starts by itself; the repick button works meanwhile
	pongWait   = 10 * time.Second // a connection that never answers a ping is dropped this long after the last answer; it holds a seat (and pairs with newcomers) until then
	pingEvery  = 3 * time.Second
	staleAfter = 2 * pingEvery // the menu marks a waiting player who has been quiet this long as probably gone
)

// CheckOrigin is left nil: gorilla then only accepts same-origin browsers.
var upgrader = websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024}

type client struct {
	conn *websocket.Conn
	send chan []byte
	seen atomic.Int64 // unix nanoseconds of the last pong or message from the page

	sid      string                 // the page's own id for this socket, to join its report with the server's lines (netlog.go)
	drops    atomic.Int64           // snapshots thrown away because the page was not draining them
	lastSnap atomic.Int64           // unix nanoseconds of the last snapshot, to tell a drop in a match from one in the lobby
	writeErr atomic.Pointer[string] // why the writer gave up, if it did
	readErr  error                  // why the reader stopped; owned by the handler's goroutine

	squad    *squad // set when this connection plays in a team room (see squad.go): which one, and the seat (game slot) it sits in
	squadIdx int
}

func (c *client) touch() { c.seen.Store(time.Now().UnixNano()) }

type room struct {
	views   [2][]byte // this tick's snapshot for a side that cannot see someone in the grass; nil = the common one (set by step)
	id      string    // the server's own number for it (never shown to players)
	n       int       // counts the rooms opened, so the longest-waiting one is the lowest
	mode    string    // the view it was opened from
	full    bool      // the practice room's option: every ultimate is always fully charged (setFull)
	dummy   bool      // opened for practice: the computer is a dummy that stays; nobody else is let in, and a person may play Ash here
	mu      sync.Mutex
	g       *Game
	c       [2]*client
	bot     [2]*Bot // a slot a computer plays instead of a client (single-player); never in a team match
	pick    [2]int  // the character each slot chose; -1 until it does
	running bool
	overAt  time.Time // zero while a round is in progress
	winner  int
	wait    int       // ticks of countdown left before the bout starts
	aloneAt time.Time // since when one person has been in it alone

	// Team match: both players send the order they field `teamN()` characters in (3 or 6 of the `kinds`); when one is knocked out the
	// next in order steps in, and the match is over when a side has run out. A survivor keeps its HP.
	team        bool
	size        int // characters per side in a team match: teamSize3 or teamSize6; 0 is teamSize6
	order       [2][teamSize6]int
	botPicked   [2]bool // a computer the person chose (the "換對手" list): it stays; the others are drawn again each time the character is picked again
	ease        [2]int  // each slot's handicap in percent, chosen in the lobby
	cur         [2]int  // index into order of the character each side is fielding
	matchOver   bool
	matchWinner int
}

type hub struct {
	mu     sync.Mutex
	rooms  map[string]*room
	squads map[string]*squad // the team rooms (2v2, 3v3 and the 1v2)
	arena  *arena            // the one match of two computers everybody watches (watch.go)
	cfg    Config
	seq    int // rooms opened so far
}

func newHub(cfg Config) *hub {
	return &hub{rooms: map[string]*room{}, squads: map[string]*squad{}, arena: newArena(cfg), cfg: cfg}
}

// waiting is the room a newcomer is put in: one with a single person in it (who may be playing the computer),
// the one that has waited longest, preferring one opened from the newcomer's own view. Must be called with h.mu held.
func (h *hub) waiting(mode string) *room {
	var best *room
	better := func(r *room) bool {
		switch {
		case best == nil:
			return true
		case (r.mode == mode) != (best.mode == mode):
			return r.mode == mode
		}
		return r.n < best.n
	}
	for _, r := range h.rooms {
		r.mu.Lock()
		single := r.alone() && !r.dummy
		r.mu.Unlock()
		if single && better(r) {
			best = r
		}
	}
	return best
}

// alone is whether exactly one person is in the room (who may be playing the computer). Must be called with r.mu held.
func (r *room) alone() bool { return (r.c[0] == nil) != (r.c[1] == nil) }

// open makes a room for c's view. Must be called with h.mu held; nil when there are too many rooms.
func (h *hub) open(mode string) *room {
	if len(h.rooms)+len(h.squads) >= maxRooms {
		return nil
	}
	h.seq++
	r := &room{id: strconv.Itoa(h.seq), n: h.seq, mode: mode, g: NewGameFor(h.cfg, mode), winner: -1, pick: [2]int{-1, -1}, aloneAt: time.Now()}
	h.rooms[r.id] = r
	return r
}

// sit puts c in a free slot of r; a person takes the place of a computer when there is no other. Must be called with h.mu held.
func sit(r *room, c *client) (idx int, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.c {
		if r.c[i] == nil && r.bot[i] == nil {
			r.c[i] = c
			r.pick[i] = -1
			r.ease[i] = 0
			return i, true
		}
	}
	for i := range r.c { // no free slot: a person takes the place of the computer
		if r.c[i] == nil {
			r.c[i], r.bot[i], r.botPicked[i] = c, nil, false
			r.pick[i], r.ease[i] = -1, 0
			r.overAt, r.winner, r.matchOver = time.Time{}, -1, false
			return i, true
		}
	}
	return 0, false
}

// join seats a newcomer who did not ask to choose: whoever is alone in a room is matched with the newcomer, which ends
// any game that person was playing against the computer; with nobody waiting the newcomer opens a room.
// Lock order is always hub.mu -> room.mu.
func (h *hub) join(mode string, c *client) (r *room, idx int, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r = h.waiting(mode); r == nil {
		if r = h.open(mode); r == nil {
			return nil, 0, false
		}
	}
	if idx, ok = sit(r, c); !ok {
		return nil, 0, false
	}
	return r, idx, true
}

// joinRoom seats c in the room the player picked from the menu, if someone is still alone in it.
func (h *hub) joinRoom(id string, c *client) (r *room, idx int, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r = h.rooms[id]; r == nil {
		return nil, 0, false
	}
	r.mu.Lock()
	alone := r.alone() && !r.dummy
	r.mu.Unlock()
	if !alone {
		return nil, 0, false
	}
	if idx, ok = sit(r, c); !ok {
		return nil, 0, false
	}
	return r, idx, true
}

// openRoom seats c in a room of its own that others can then pick from the menu.
func (h *hub) openRoom(mode string, c *client) (r *room, idx int, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r = h.open(mode); r == nil {
		return nil, 0, false
	}
	idx, ok = sit(r, c)
	return r, idx, ok
}

// roomInfo is one line of the menu: a room with one person in it.
type roomInfo struct {
	ID     string `json:"id"`
	Wait   int    `json:"wait"`  // seconds the person has been alone
	Stale  bool   `json:"stale"` // quiet for so long that they have probably dropped off
	Pick   int    `json:"pick"`  // the character they chose, -1 if none yet
	Bot    bool   `json:"bot"`   // they are playing the computer
	Team   bool   `json:"team"`
	Squad  bool   `json:"squad,omitempty"` // a team room: joining it takes a free seat, on the host's team at first
	Size   int    `json:"size,omitempty"`  // a team room's seats per team: 2 or 3
	People int    `json:"people,omitempty"`
}

// waitingRooms lists the rooms someone is alone in: those still answering first, then the longest waiting.
func (h *hub) waitingRooms() []roomInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	type row struct {
		roomInfo
		n int
	}
	var rows []row
	for _, r := range h.rooms {
		r.mu.Lock()
		if r.alone() && !r.dummy {
			i := 0
			if r.c[0] == nil {
				i = 1
			}
			o := 1 - i
			rows = append(rows, row{roomInfo{
				ID: r.id, Wait: int(now.Sub(r.aloneAt).Seconds()), Pick: r.pick[i], Bot: r.bot[o] != nil, Team: r.team,
				Stale: now.UnixNano()-r.c[i].seen.Load() > int64(staleAfter),
			}, r.n})
		}
		r.mu.Unlock()
	}
	for _, s := range h.squads {
		s.mu.Lock()
		if s.joinable() {
			pick, stale := -1, true
			for slot := len(s.c) - 1; slot >= 0; slot-- {
				if c := s.c[slot]; c != nil {
					pick = s.pick[slot] // the lowest seat's: the host's, unless they moved
					stale = stale && now.UnixNano()-c.seen.Load() > int64(staleAfter)
				}
			}
			rows = append(rows, row{roomInfo{ID: s.id, Wait: int(now.Sub(s.since).Seconds()), Pick: pick, Squad: true, Size: s.size, People: s.people(), Stale: stale}, s.n})
		}
		s.mu.Unlock()
	}
	sort.Slice(rows, func(a, b int) bool {
		if rows[a].Stale != rows[b].Stale {
			return !rows[a].Stale
		}
		return rows[a].n < rows[b].n
	})
	out := make([]roomInfo, len(rows))
	for i, w := range rows {
		out[i] = w.roomInfo
	}
	return out
}

// seat puts c in a room. A page that asked for the menu and finds people waiting is shown them and chooses
// (or opens a room of its own); everyone else is paired with whoever has waited longest. ok is false when the
// connection is over: the server is full, or the page left while choosing.
func (h *hub) seat(c *client, mode string, menu bool) (r *room, idx int, ok bool) {
	return h.seatFor(c, mode, menu, playPlayer)
}

// The three ways to play, chosen by the page when it connects (its own default is the computer): the player gets a room of their own with a computer in
// it (which anyone looking for a person to fight can take the place of); "player" is the room menu and the auto-pairing there has always been;
// "dummy" is a room of their own with a practice dummy, which nobody else is let into.
const (
	playComputer = "computer"
	playPlayer   = "player"
	playDummy    = "dummy"
	playVs2      = "vs2"    // 1v2: the person alone against two computers, in a squad room nobody else joins
	playSquad    = "squad"  // a 2v2 room: people join from the menu and pick a seat; computers fill the empty ones at the start
	playSquad3   = "squad3" // the same with three seats a team: 3v3
)

// seatFor is seat for a way of playing.
func (h *hub) seatFor(c *client, mode string, menu bool, play string) (r *room, idx int, ok bool) {
	if play == playVs2 {
		h.mu.Lock()
		defer h.mu.Unlock()
		if c.squad, c.squadIdx, ok = h.openSquad(mode, 2, c, true); !ok {
			return nil, 0, false
		}
		return nil, 0, true
	}
	if play == playSquad || play == playSquad3 { // the connection is a squad's: c.squad says which, and there is no duel room
		size := 2
		if play == playSquad3 {
			size = 3
		}
		for {
			var list []roomInfo // the squads of this size with a seat free, when the page asked for the menu
			if menu {
				for _, ri := range h.waitingRooms() {
					if ri.Squad && ri.Size == size {
						list = append(list, ri)
					}
				}
			}
			if len(list) > 0 {
				msg, _ := json.Marshal(map[string]any{"t": "rooms", "rooms": list})
				select {
				case c.send <- msg:
				default:
				}
				_, data, err := c.conn.ReadMessage()
				if err != nil {
					return nil, 0, false
				}
				c.touch()
				var m struct {
					Join string `json:"join"`
					New  bool   `json:"new"`
				}
				if json.Unmarshal(data, &m) != nil {
					continue
				}
				switch {
				case strings.HasPrefix(m.Join, "q"):
					if c.squad, c.squadIdx, ok = h.joinSquad(m.Join, c); ok {
						return nil, 0, true
					}
					continue // taken meanwhile: the list is sent again
				case !m.New:
					continue
				}
			}
			h.mu.Lock()
			c.squad, c.squadIdx, ok = h.openSquad(mode, size, c, false)
			h.mu.Unlock()
			return nil, 0, ok
		}
	}
	if play == playComputer || play == playDummy {
		h.mu.Lock()
		defer h.mu.Unlock()
		if r = h.open(mode); r == nil {
			return nil, 0, false
		}
		if idx, ok = sit(r, c); !ok {
			return nil, 0, false
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if play == playDummy {
			r.dummy = true
			r.bot[1-idx], r.pick[1-idx] = newBot(dummy, uint64(time.Now().UnixNano())), dummy
		} else {
			kind := r.g.botKind()
			r.bot[1-idx], r.pick[1-idx] = newBot(kind, uint64(time.Now().UnixNano())), kind
		}
		return r, idx, true
	}
	if !menu {
		return h.join(mode, c)
	}
	for {
		list := h.waitingRooms()
		if len(list) == 0 {
			return h.join(mode, c)
		}
		msg, _ := json.Marshal(map[string]any{"t": "rooms", "rooms": list})
		select {
		case c.send <- msg:
		default:
		}
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return nil, 0, false
		}
		c.touch()
		var m struct {
			Join string `json:"join"`
			New  bool   `json:"new"`
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch {
		case strings.HasPrefix(m.Join, "q"):
			if c.squad, c.squadIdx, ok = h.joinSquad(m.Join, c); ok {
				return nil, 0, true
			}
		case m.Join != "":
			if r, idx, ok = h.joinRoom(m.Join, c); ok {
				return
			} // taken meanwhile: the list is sent again
		case m.New:
			return h.openRoom(mode, c)
		}
	}
}

func (h *hub) leave(r *room, idx int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.c[idx]; c != nil {
		close(c.send) // only closed under r.mu, which is also held while broadcasting
		r.c[idx] = nil
	}
	r.pick[idx] = -1
	r.matchOver = false
	if r.c[0] == nil && r.c[1] == nil { // nobody is left to play: a computer does not keep a room alive
		delete(h.rooms, r.id)
		return
	}
	// The remaining player keeps its pick and waits in the lobby for a new opponent, who picks something else.
	r.overAt, r.winner = time.Time{}, -1
	r.aloneAt = time.Now()
	r.broadcastLobby()
}

// present is whether slot i has a player: a person, or a computer.
func (r *room) present(i int) bool { return r.c[i] != nil || r.bot[i] != nil }

// playing is whether a match is on: both players are here and both have picked. A computer only ever sits beside a
// person (and leaves the room with them), so there is always someone watching. Must be called with r.mu held.
func (r *room) playing() bool {
	return r.present(0) && r.present(1) && r.pick[0] >= 0 && r.pick[1] >= 0
}

// clearPicks makes everyone choose again; a computer keeps its character.
func (r *room) clearPicks() {
	r.pick = [2]int{-1, -1}
	for i, b := range r.bot {
		if b != nil {
			r.pick[i] = b.kind
		}
	}
}

// setBot has a computer play the empty slot beside idx (kind >= 0) or sends it away (kind < 0). Only characters
// the bot knows how to play are accepted; it is refused in a team match, while a match is on, and when a person
// is in that slot. Must be called with r.mu held.
func (r *room) setBot(idx, kind int) bool {
	o := 1 - idx
	if r.playing() || r.team || r.dummy || r.c[o] != nil {
		return false
	}
	if kind < 0 {
		r.bot[o], r.pick[o], r.botPicked[o] = nil, -1, false
		return true
	}
	if !botCanPlay(kind) || r.g.bans(kind) {
		return false
	}
	r.bot[o], r.pick[o], r.ease[o], r.botPicked[o] = newBot(kind, uint64(time.Now().UnixNano())), kind, 0, true
	r.startIfReady()
	return true
}

// canPick is whether a person may play this character: Gyarados and the dummy are only forms.
func (r *room) canPick(kind int) bool { return kind >= 0 && kind < kinds && !r.g.bans(kind) }

// choose records slot idx's pick and starts the match once both players have one. It reports whether the
// pick was taken: an unknown character is refused, and so is any pick while a match is on. Both players may play the same one. Must be called with r.mu held.
func (r *room) choose(idx, kind int) bool {
	if r.playing() || r.team || !r.canPick(kind) {
		return false
	}
	r.pick[idx] = kind
	r.startIfReady()
	return true
}

// The two team matches there are: three characters a side, or six. Each side picks them out of the `kinds` there are.
const (
	teamSize3 = 3
	teamSize6 = 6
)

// teamN is how many characters each side fields in a team match.
func (r *room) teamN() int {
	if r.size == 0 {
		return teamSize6
	}
	return r.size
}

// setSize chooses the team match's size (3 or all `kinds`). Everyone has to choose again; it is refused while a
// match is on. Must be called with r.mu held.
func (r *room) setSize(n int) bool {
	if r.playing() || (n != teamSize3 && n != teamSize6) {
		return false
	}
	r.size = n
	r.clearPicks()
	return true
}

// setOrder records the order slot idx fields its characters in (a team match); the first one is its pick. It is
// refused unless the room is in team mode, no match is on, and the order is teamN() different characters.
// Must be called with r.mu held.
func (r *room) setOrder(idx int, order []int) bool {
	if r.playing() || !r.team || len(order) != r.teamN() {
		return false
	}
	var seen [kinds]bool
	for _, k := range order {
		if !r.canPick(k) || seen[k] {
			return false
		}
		seen[k] = true
	}
	copy(r.order[idx][:], order)
	r.pick[idx] = order[0]
	r.startIfReady()
	return true
}

// setTeam switches the room between single matches and team matches. Everyone has to choose again. It is refused
// while a match is on. Must be called with r.mu held.
func (r *room) setTeam(team bool) bool {
	if r.playing() || (team && (r.bot[0] != nil || r.bot[1] != nil)) { // the computer plays single matches only
		return false
	}
	r.team = team
	r.clearPicks()
	return true
}

// setFull turns the practice room's "ultimates always fully charged" on or off. Only a dummy room has it. Must be called with r.mu held.
func (r *room) setFull(on bool) bool {
	if !r.dummy {
		return false
	}
	r.full = on
	return true
}

// setNoUltimate turns ultimates off or on for the room, from the next match; refused while one is on, and in a dummy room, which always has them. The pages get a new
// greeting, since it carries each character's full HP and ultimate. Must be called with r.mu held.
func (r *room) setNoUltimate(on bool) bool {
	if r.dummy || r.playing() || r.g.cfg.NoUltimate == on {
		return false
	}
	r.g.setNoUltimate(on)
	for i, c := range r.c {
		if c != nil {
			select {
			case c.send <- hiMessage(r.g.cfg, r.mode, r.g.court, i):
			default:
			}
		}
	}
	return true
}

// setManualAim turns 禁用自動攻擊 off or on for the room, from the next match; refused while one is on. The dummy
// room has it too: practising by hand is the point. Must be called with r.mu held.
func (r *room) setManualAim(on bool) bool {
	if r.playing() || r.g.cfg.ManualAim == on {
		return false
	}
	r.g.setManualAim(on)
	return true
}

// setEase records slot idx's handicap, which counts from the next match. It is refused unless it is a multiple of
// easeStep up to easeMax, and while a match is on. Must be called with r.mu held.
func (r *room) setEase(idx, pct int) bool {
	if r.playing() || !validEase(pct) {
		return false
	}
	r.ease[idx] = pct
	return true
}

// repick sends both players back to the lobby, to choose again. It is only allowed once the result of a match is
// showing. Must be called with r.mu held.
func (r *room) repick() bool {
	if r.overAt.IsZero() || !r.matchEnded() {
		return false
	}
	r.drawBots()
	r.clearPicks()
	r.overAt, r.winner, r.matchOver = time.Time{}, -1, false
	return true
}

// drawBots gives every computer the person did not choose a new random character, for the next match. The dummy and a team match are left alone.
// Must be called with r.mu held.
func (r *room) drawBots() {
	if r.dummy || r.team {
		return
	}
	for i, b := range r.bot {
		if b != nil && !r.botPicked[i] {
			kind := r.g.botKind()
			r.bot[i] = newBot(kind, uint64(time.Now().UnixNano()))
		}
	}
}

// setScene changes the ground between matches. A character the new ground rules out is let go of: the pick and the team
// order of a person are cleared, and a computer that was playing it takes another. The pages get a new greeting, since
// the grass grounds carry their own base HP. Must be called with r.mu held.
func (r *room) setScene(scene string) {
	if r.playing() {
		return
	}
	r.g.setScene(scene)
	for i, c := range r.c {
		if c != nil {
			select {
			case c.send <- hiMessage(r.g.cfg, r.mode, r.g.court, i):
			default:
			}
		}
	}
	for i := range r.pick {
		if b := r.bot[i]; b != nil && r.g.bans(b.kind) {
			kind := r.g.botKind()
			r.bot[i], r.pick[i], r.botPicked[i] = newBot(kind, uint64(time.Now().UnixNano())), kind, false
			continue
		}
		banned := r.g.bans(r.pick[i])
		if r.team && r.pick[i] >= 0 {
			for _, k := range r.order[i][:r.teamN()] {
				banned = banned || r.g.bans(k)
			}
		}
		if banned {
			r.pick[i] = -1
		}
	}
}

// matchEnded is whether the bout that just finished ends the match: always for a single match.
func (r *room) matchEnded() bool { return !r.team || r.matchOver }

// startIfReady starts the match once both players have chosen. Must be called with r.mu held.
func (r *room) startIfReady() {
	if !r.playing() {
		return
	}
	r.cur, r.matchOver = [2]int{}, false
	r.g.Ease = r.ease
	r.resetBots()
	if r.team {
		r.g.SetKinds(r.order[0][0], r.order[1][0])
	} else {
		r.g.SetKinds(r.pick[0], r.pick[1])
	}
	r.overAt, r.winner = time.Time{}, -1
	if !r.dummy { // practice starts at once
		r.wait = r.g.cfg.countdownTicks()
	}
	if !r.running {
		r.running = true
		go r.loop()
	}
}

// boutOver is called when a bout ends: whoever was knocked out is replaced by the next character in its order,
// and the match is over when a side has none left. Must be called with r.mu held.
func (r *room) boutOver() {
	for i := range r.g.P {
		if r.g.P[i].HP <= 0 {
			r.cur[i]++
		}
	}
	if n := r.teamN(); r.cur[0] >= n || r.cur[1] >= n {
		r.matchOver = true
		switch {
		case r.cur[0] >= n && r.cur[1] >= n:
			r.matchWinner = r.winner // the last two knocked out together: slot 0, like a single match
		case r.cur[0] >= n:
			r.matchWinner = 1
		default:
			r.matchWinner = 0
		}
	}
}

// nextRound starts the next bout, or the next match once the result has been up long enough. In a team match
// a character that won keeps the HP it has left. Must be called with r.mu held.
func (r *room) nextRound() {
	switch {
	case !r.team:
		r.g.Reset()
	case r.matchOver:
		r.cur, r.matchOver = [2]int{}, false
		r.g.SetKinds(r.order[0][0], r.order[1][0])
	default:
		hp, used := [2]int{r.g.P[0].HP, r.g.P[1].HP}, r.g.UltUsed
		r.g.SetKinds(r.order[0][r.cur[0]], r.order[1][r.cur[1]])
		for i, h := range hp {
			if h > 0 {
				r.g.P[i].HP = min(h, r.g.maxHP(i)) // a Gyarados that won comes back as a Magikarp, which cannot hold that much
				r.g.UltUsed[i] = used[i]           // it has not left the field, so an ultimate it used is still used: only a newcomer has its own
			}
		}
	}
	r.overAt, r.winner = time.Time{}, -1
	if !r.dummy {
		r.wait = r.g.cfg.countdownTicks()
	}
	r.resetBots()
}

// resetBots makes the computer players forget the bout that ended.
func (r *room) resetBots() {
	for _, b := range r.bot {
		if b != nil {
			b.reset()
		}
	}
}

// teamInfo is what a snapshot says about a team match. Who is next is each side's secret, so only the characters
// that have fallen are named.
type teamInfo struct {
	Cur    [2]int   `json:"c"`
	Fallen [2][]int `json:"f"`
	Over   bool     `json:"o"`
	Winner int      `json:"mw"`
	N      int      `json:"n"` // characters per side
}

// broadcastLobby tells both players who is here and what they picked; the page shows its character
// choice until snapshots start. Must be called with r.mu held.
func (r *room) broadcastLobby() {
	bots := [2]int{-1, -1} // the character a computer plays in each slot
	for i, b := range r.bot {
		if b != nil {
			bots[i] = b.kind
		}
	}
	msg, _ := json.Marshal(map[string]any{"t": "lobby", "picks": r.pick, "here": [2]bool{r.present(0), r.present(1)}, "bot": bots, "team": r.team, "size": r.teamN(), "ease": r.ease, "full": r.full, "noult": r.g.cfg.NoUltimate, "manual": r.g.cfg.ManualAim, "scene": r.g.cfg.Scene})
	r.broadcast(msg)
}

// broadcast must be called with r.mu held. A client whose buffer is full
// simply misses this snapshot; the next one supersedes it.
func (r *room) broadcast(msg []byte) {
	for _, c := range r.c {
		if c == nil {
			continue
		}
		select {
		case c.send <- msg:
		default:
		}
	}
}

func (r *room) loop() {
	t := time.NewTicker(time.Second / tickRate)
	defer t.Stop()
	var p pace
	for range t.C {
		start := time.Now()
		r.mu.Lock()
		if !r.playing() {
			r.running = false
			r.mu.Unlock()
			return
		}
		msg := r.step(time.Now())
		for i, c := range r.c {
			if c == nil {
				continue
			}
			m := msg
			if v := r.views[i%2]; v != nil {
				m = v
			}
			c.push(m)
		}
		r.mu.Unlock()
		p.tick(start, r.id)
	}
}

// step advances the match by one tick at the given time and returns the snapshot to send. Must be called with
// r.mu held while a match is on.
func (r *room) step(now time.Time) []byte {
	var events []Event
	if r.wait > 0 { // counting down: nothing moves and the computers do not decide
		r.wait--
	} else if r.overAt.IsZero() {
		for i, b := range r.bot {
			r.g.bot[i] = b != nil // 禁用自動攻擊 never touches the computer
			if b != nil {
				r.g.P[i].In = b.Decide(r.g, i)
			}
		}
		if r.full { // practice: the ultimates start full and are full again at once
			for i := range r.g.P {
				if u, ok := r.g.cfg.ultimateOf(r.g.P[i].Kind); ok {
					r.g.P[i].Charge = u.Max
				}
			}
		}
		events = r.g.Step(1.0 / tickRate)
		if w := r.g.Winner(); w >= 0 {
			r.overAt, r.winner = now, w
			if r.team {
				r.boutOver()
			}
		}
	} else {
		hold := roundReset
		if r.matchEnded() {
			hold = resultHold
		}
		if now.Sub(r.overAt) > hold {
			r.nextRound()
		}
	}
	var tm *teamInfo
	if r.team {
		tm = &teamInfo{Cur: r.cur, Over: r.matchOver, Winner: r.matchWinner, N: r.teamN()}
		for i := range tm.Fallen {
			tm.Fallen[i] = append([]int{}, r.order[i][:min(r.cur[i], r.teamN())]...)
		}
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
		TM *teamInfo   `json:"tm,omitempty"`
		EZ [2]int      `json:"ez"`
		TR *Terrain    `json:"tr,omitempty"`
		CN float64     `json:"cn,omitempty"` // seconds left of the countdown
	}{"s", r.g.P, events, r.g.Balls, r.g.Frost, r.g.Fires, r.g.Shards, r.g.Rocks, r.g.Icicles, r.winner, tm, r.g.Ease, r.g.Terrain, float64(r.wait) / tickRate}
	msg, _ := json.Marshal(snap)
	for side := range r.views { // a side that cannot see a foe in the grass gets its own copy
		r.views[side] = nil
		if p, hidden := r.g.viewFor(side); hidden {
			snap.P = p
			r.views[side], _ = json.Marshal(snap)
		}
	}
	return msg
}

// countdownTicks is the pause before a bout, in ticks.
func (c *Config) countdownTicks() int { return int(math.Round(c.CountdownSeconds * tickRate)) }

// hiMessage is the page's greeting: which slot it plays, the court and the camera, and every number the page draws from. mode is
// the view the room was opened from.
func hiMessage(cfg Config, mode string, court CourtSize, idx int) []byte {
	ptsRise, ptsDive := cfg.Eevee.Pounce.jumpTimes()
	hb, gb, th, fb, ts := cfg.Snorlax.HyperBeam, cfg.Gyarados.HyperBeam, cfg.Pichu.Thunder, cfg.Charizard.FireBreath, cfg.Charizard.SeismicToss // tunable, so the client takes them from here instead of hard-coding
	brawl := func(b BrawlerCfg) (tree, fist map[string]float64) {                                                                               // what the page draws of Ash's and of Machamp's tree and fists
		return map[string]float64{"len": b.TreeSlam.TrunkLength, "w": b.TreeSlam.TrunkWidth, "scale": b.TreeSlam.TrunkScale, "leaf": b.TreeSlam.LeafRadius, "leafscale": b.TreeSlam.LeafScale, "angle": b.TreeSlam.LeafAngle, "charge": b.TreeSlam.ChargeDuration, "swing": b.TreeSlam.SwingDuration, "dist": b.TreeSlam.JumpDistance, "jump": b.TreeSlam.JumpDuration},
			map[string]float64{"radius": b.CometPunch.Radius, "hp": float64(b.CometPunch.HP), "life": b.CometPunch.FistDuration}
	}
	aTree, aFist := brawl(cfg.Ash)
	mTree, mFist := brawl(cfg.Machamp)
	gm := cfg.Machamp // as the Gigantamax Machamp: its Comet Punch is its own
	gm.CometPunch = cfg.Machamp.Gigantamax.CometPunch
	_, gFist := brawl(gm)
	tree, comet, rock := cfg.Ash.TreeSlam, cfg.Ash.CometPunch, cfg.Golem.RockTomb
	cc := cfg.courtConfigFor(mode)
	hi, _ := json.Marshal(map[string]any{
		"t": "hi", "you": idx, "arena": map[string]float64{"w": court.Length, "h": court.Width}, // the x and y extents
		"air": cfg.AirScale,
		"cam": map[string]float64{"minw": cc.MinLength, "minh": cc.MinWidth, "maxw": cc.MaxLength, "maxh": cc.MaxWidth, "zin": cc.ZoomInDistance, "zout": cc.ZoomOutDistance, "zspeed": cc.ZoomSpeed, "margin": cc.SeaMargin, "gz": b2f(cc.GigantamaxZoomOut)}, // the camera window and its zoom
		// per kind: pichu, snorlax, charizard, chikorita, vulpix, rowlet, magikarp, ash, machamp, gengar, jigglypuff, greninja, golem, eevee, pikachu, mew and the gyarados magikarp becomes
		"radius": []float64{cfg.Pichu.Radius, cfg.Snorlax.Radius, cfg.Charizard.Radius, cfg.Chikorita.Radius, cfg.Vulpix.Radius, cfg.Rowlet.Radius, cfg.Magikarp.Radius, cfg.Ash.Radius, cfg.Machamp.Radius, cfg.Gengar.Radius, cfg.Jigglypuff.Radius, cfg.Greninja.Radius, cfg.Golem.Radius, cfg.Eevee.Radius, cfg.Pikachu.Radius, cfg.Mew.Radius, cfg.Gyarados.Radius, cfg.Dummy.Radius},
		"maxhp":  []int{cfg.Pichu.MaxHP, cfg.Snorlax.MaxHP, cfg.Charizard.MaxHP, cfg.Chikorita.MaxHP, cfg.Vulpix.MaxHP, cfg.Rowlet.MaxHP, cfg.Magikarp.MaxHP, cfg.Ash.MaxHP, cfg.Machamp.MaxHP, cfg.Gengar.MaxHP, cfg.Jigglypuff.MaxHP, cfg.Greninja.MaxHP, cfg.Golem.MaxHP, cfg.Eevee.MaxHP, cfg.Pikachu.MaxHP, cfg.Mew.MaxHP, cfg.Gyarados.MaxHP, cfg.Dummy.MaxHP},
		"slot":   cfg.selectSlotList(), // where each character sits on the choice screen (1 = first), by kind
		"evolve": cfg.Magikarp.EvolveHops,
		"gr": map[string]any{"clone": cfg.Greninja.Clone.Duration, "xscale": cfg.Greninja.XSlash.Scale, "xdist": cfg.Greninja.XSlash.Distance, "wscale": cfg.Greninja.Shuriken.Scale, "wradius": cfg.Greninja.Shuriken.Radius, "wcount": cfg.Greninja.Shuriken.Count, "wangle": cfg.Greninja.Shuriken.Angle,
			"clonehp": cfg.Greninja.Clone.HP, "ring": cfg.Greninja.GiantShuriken.RingDuration, "charge": cfg.Greninja.GiantShuriken.ChargeDuration, "gscale": cfg.Greninja.GiantShuriken.Scale, "gradius": cfg.Greninja.GiantShuriken.Radius, "gblast": cfg.Greninja.GiantShuriken.ExplosionRadius, "grange": cfg.Greninja.GiantShuriken.AimRange, "split": cfg.Greninja.Split.Radius},
		"sing":     map[string]any{"charge": cfg.Jigglypuff.Sing.RingDuration, "scale": cfg.Jigglypuff.Sing.Scale, "radius": cfg.Jigglypuff.Sing.Radius, "marks": cfg.Jigglypuff.Sing.MarksToSleep, "sleep": cfg.Jigglypuff.Sing.SleepDuration, "ring": cfg.Jigglypuff.Sing.RingRadius},
		"cpv":      map[string]any{"dur": cfg.Ash.CometPunchV2.Duration, "punches": cfg.Ash.CometPunchV2.Punches, "scale": cfg.Ash.CometPunchV2.FistScale, "length": cfg.Ash.CometPunchV2.Length},
		"pika":     map[string]any{"gdur": cfg.Pikachu.Combo.Ground.Duration, "adur": cfg.Pikachu.Combo.Air.Duration, "window": cfg.Pikachu.Combo.UseWindow, "radius": cfg.Pikachu.Spin.Ground.Radius, "roll": cfg.Pikachu.Spin.Air.RollDuration},
		"slap":     map[string]any{"adur": cfg.Jigglypuff.Combo.Air.Duration, "pscale": cfg.Jigglypuff.Combo.Ground.PalmScale, "angle": cfg.Jigglypuff.Combo.Ground.Angle, "length": cfg.Jigglypuff.Combo.Ground.Length, "dur": cfg.Jigglypuff.Combo.Ground.Duration, "hits": cfg.Jigglypuff.Combo.Ground.Hits, "aradius": cfg.Jigglypuff.Combo.Air.Radius, "rdur": cfg.Jigglypuff.RollKick.rollTime(), "window": cfg.Jigglypuff.Combo.UseWindow},
		"tree":     []map[string]float64{aTree, mTree}, // per brawler: Ash, Machamp (the same for "fist")
		"fist":     []map[string]float64{aFist, mFist},
		"gfist":    gFist, // the fists of the Gigantamax Machamp
		"kicktext": map[string]map[string]string{"ash": {"slide": cfg.Ash.HighJumpKick.SlideText, "kick": cfg.Ash.HighJumpKick.KickText}, "machamp": {"slide": cfg.Machamp.HighJumpKick.SlideText, "kick": cfg.Machamp.HighJumpKick.KickText}},
		"gbp":      burstForPage(cfg.Machamp.Gigantamax.BurstPunch),
		"abp":      burstForPage(cfg.Ash.BurstPunch),
		"glp":      map[string]float64{"charge": cfg.Machamp.Gigantamax.LightningPunch.ChargeDuration, "dist": cfg.Machamp.Gigantamax.LightningPunch.Distance, "radius": cfg.Machamp.Gigantamax.LightningPunch.Radius, "warn": b2f(cfg.Machamp.Gigantamax.LightningPunch.ShowWarning), "fscale": cfg.Machamp.Gigantamax.LightningPunch.FistScale, "lscale": cfg.Machamp.Gigantamax.LightningPunch.LightningScale, "lrad": cfg.Machamp.Gigantamax.LightningPunch.LightningRadius}, // the Gigantamax Machamp's Lightning Punch, for the page
		"pgmax": map[string]any{"hp": float64(cfg.Pikachu.Gigantamax.MaxHP), "radius": cfg.Pikachu.Gigantamax.Radius, "dur": cfg.Pikachu.Gigantamax.Duration, "charge": cfg.Pikachu.Gigantamax.RingDuration,
			"roll": cfg.Pikachu.Gigantamax.Dash.Duration, "spinr": cfg.Pikachu.Gigantamax.Spin.Ground.Radius, "wind": cfg.Pikachu.Gigantamax.Jump.RingDuration, "frad": cfg.Pikachu.Gigantamax.Jump.Radius,
			"fbstart": cfg.Pikachu.Gigantamax.Jump.BoltStart, "fbcount": cfg.Pikachu.Gigantamax.Jump.BoltCount, "fbint": cfg.Pikachu.Gigantamax.Jump.BoltInterval, "fboffs": cfg.Pikachu.Gigantamax.Jump.BoltOffsets},
		"gmax":  map[string]float64{"hp": float64(cfg.Machamp.Gigantamax.MaxHP), "radius": cfg.Machamp.Gigantamax.Radius, "dur": cfg.Machamp.Gigantamax.Duration, "charge": cfg.Machamp.Gigantamax.RingDuration},
		"sleep": map[string]float64{"dur": cfg.Snorlax.Sleep.SleepDuration, "hp": float64(cfg.Snorlax.Sleep.HealthHP), "ring": cfg.Snorlax.Sleep.RingDuration, "delay": cfg.Snorlax.Sleep.Delay}, // Snorlax's Sleep, for the page
		"egmax": map[string]float64{"hp": float64(cfg.Eevee.Gigantamax.MaxHP), "radius": cfg.Eevee.Gigantamax.Radius, "dur": cfg.Eevee.Gigantamax.Duration, "charge": cfg.Eevee.Gigantamax.RingDuration,
			"hugw": cfg.Eevee.Gigantamax.Embrace.Width, "hugd": cfg.Eevee.Gigantamax.Embrace.Distance, "aim": cfg.Eevee.Gigantamax.Stars.AimRange, "aimr": cfg.Eevee.Gigantamax.Stars.Radius, "star": cfg.Eevee.Gigantamax.Stars.Radius, "sscale": cfg.Eevee.Gigantamax.Stars.Scale, "sfall": cfg.Eevee.Gigantamax.Stars.FallDuration, "swarn": cfg.Eevee.Gigantamax.Stars.WarningRadius,
			"sdang": cfg.Eevee.Gigantamax.Sand.Angle, "sdspeed": cfg.Eevee.Gigantamax.Sand.Speed, "sdw": cfg.Eevee.Gigantamax.Sand.Width},
		"ggmax": map[string]float64{"hp": float64(cfg.Gengar.Gigantamax.MaxHP), "radius": cfg.Gengar.Gigantamax.Radius, "dur": cfg.Gengar.Gigantamax.Duration, "charge": cfg.Gengar.Gigantamax.RingDuration, // the Gigantamax Gengar: its body, its Lick, its Devour and its fan of fire
			"llen": cfg.Gengar.Gigantamax.Lick.Length, "lwidth": cfg.Gengar.Gigantamax.Lick.Width, "lcharge": cfg.Gengar.Gigantamax.Lick.ChargeDuration, "lbite": cfg.Gengar.Gigantamax.Lick.BiteDuration, "tscale": cfg.Gengar.Gigantamax.Lick.TongueScale, "bscale": cfg.Gengar.Gigantamax.Lick.BiteScale,
			"dgrav": cfg.Gengar.Gigantamax.Devour.GravityRadius, "dsil": cfg.Gengar.Gigantamax.Devour.SilenceRadius, "dgdur": cfg.Gengar.Gigantamax.Devour.GravityDuration, "dsdur": cfg.Gengar.Gigantamax.Devour.SilenceDuration, "dscale": cfg.Gengar.Gigantamax.Devour.Scale,
			"angle": cfg.Gengar.Gigantamax.GhostFire.Angle, "fire": cfg.Gengar.Gigantamax.GhostFire.Radius, "ring": cfg.Gengar.Gigantamax.GhostFire.RingRadius},
		"cgmax": map[string]any{"aim": cfg.Charizard.Gigantamax.Inferno.AimRange, "aimr": cfg.Charizard.Gigantamax.Inferno.ExplosionRadius, "charge": cfg.Charizard.Gigantamax.RingDuration, "bhp": float64(cfg.Charizard.Gigantamax.Inferno.HP), "hp": float64(cfg.Charizard.Gigantamax.MaxHP), "radius": cfg.Charizard.Gigantamax.Radius, "dur": cfg.Charizard.Gigantamax.Duration, "fire": cfg.Charizard.Gigantamax.FireBreath.Radius, "firelen": cfg.Charizard.Gigantamax.FireBreath.Length, "firehp": float64(cfg.Charizard.Gigantamax.FireBreath.HP), "fall": cfg.Charizard.Gigantamax.MeteorShower.FallDuration, "mscale": cfg.Charizard.Gigantamax.MeteorShower.Scale, "lane": cfg.Charizard.Gigantamax.MeteorShower.Distance, "width": cfg.Charizard.Gigantamax.MeteorShower.Width, "mwind": cfg.Charizard.Gigantamax.MeteorShower.ChargeDuration, "scale": cfg.Charizard.Gigantamax.Inferno.BirdScale, "sky": cfg.Charizard.Gigantamax.Inferno.SkyHeight, "boom": cfg.Charizard.Gigantamax.Inferno.ExplosionRadius, // the Gigantamax Charizard: its body, its fire balls and the glow of its toss
			"cd": map[string]float64{"fly": cfg.Charizard.Gigantamax.Inferno.Cooldown, "fire": cfg.Charizard.Gigantamax.FireBreath.Cooldown, "toss": cfg.Charizard.Gigantamax.MeteorShower.Cooldown}},
		"uptext": map[string]string{"slide": cfg.Machamp.Uppercut.SlideText, "punch": cfg.Machamp.Uppercut.PunchText}, "upwarn": b2f(cfg.Machamp.Uppercut.ShowWarning),
		"kickwarn": map[string]float64{"ash": b2f(cfg.Ash.HighJumpKick.ShowWarning), "machamp": b2f(cfg.Machamp.HighJumpKick.ShowWarning)},
		"glaciate": map[string]float64{"ring": cfg.Vulpix.Glaciate.RingDuration, "dur": cfg.Vulpix.Glaciate.Duration, "radius": cfg.Vulpix.Glaciate.Radius, "range": cfg.Vulpix.Glaciate.Distance, "rs": cfg.Vulpix.Glaciate.RingScale, "fall": cfg.Vulpix.Glaciate.Icicle.FallDuration, "dmgr": cfg.Vulpix.Glaciate.Icicle.DamageRadius, "hp": float64(cfg.Vulpix.Glaciate.Icicle.HP), "irad": cfg.Vulpix.Glaciate.Icicle.Radius, "life": cfg.Vulpix.Glaciate.Icicle.Duration, "scale": cfg.Vulpix.Glaciate.Icicle.Scale, "mfall": cfg.Vulpix.Glaciate.Meteor.FallDuration, "mrad": cfg.Vulpix.Glaciate.Meteor.Radius, "mscale": cfg.Vulpix.Glaciate.Meteor.Scale, "msd": cfg.Vulpix.Glaciate.Meteor.ShardDuration, "mcd": cfg.Vulpix.Glaciate.Meteor.CrackDuration, "mh": cfg.Vulpix.Glaciate.Meteor.Height, "ma": cfg.Vulpix.Glaciate.Meteor.Angle},
		"bbird":    map[string]float64{"aim": cfg.Rowlet.BraveBird.AimRange, "aimr": cfg.Rowlet.BraveBird.ExplosionRadius, "ring": cfg.Rowlet.BraveBird.RingDuration, "charge": cfg.Rowlet.BraveBird.ChargeDuration, "rs": cfg.Rowlet.BraveBird.RingScale, "ls": cfg.Rowlet.BraveBird.LightScale, "lf": cfg.Rowlet.BraveBird.LeafScale, "pull": cfg.Rowlet.BraveBird.PullDuration, "dark": cfg.Rowlet.BraveBird.SkyDark, "fevery": cfg.Rowlet.BraveBird.FlashEvery, "falpha": cfg.Rowlet.BraveBird.FlashAlpha},
		"gvine": map[string]float64{"aim": cfg.Chikorita.GiantVines.AimRange, "aimr": cfg.Chikorita.GiantVines.RingRadius, "warn": b2f(cfg.Chikorita.GiantVines.ShowWarning), "hw": cfg.Chikorita.GiantVines.HeadWidth, "wo": cfg.Chikorita.GiantVines.WormOut, "wi": cfg.Chikorita.GiantVines.WormIn, "hr": cfg.Chikorita.GiantVines.HeadRadius, "len": cfg.Chikorita.GiantVines.TrunkLength, "w": cfg.Chikorita.GiantVines.TrunkWidth, "rs": cfg.Chikorita.GiantVines.RingScale, "tw": cfg.Chikorita.GiantVines.TipWidth,
			"scale": cfg.Chikorita.GiantVines.TrunkScale, "charge": cfg.Chikorita.GiantVines.ChargeDuration, "swing": cfg.Chikorita.GiantVines.SwingDuration, "linger": cfg.Chikorita.GiantVines.Linger, "ring": cfg.Chikorita.GiantVines.RingRadius, "rd": cfg.Chikorita.GiantVines.RingDuration},
		"mega":  map[string]any{"crack": cfg.Ash.MegatonPunch.CrackDuration, "cfade": cfg.Ash.MegatonPunch.CrackFade, "charge": cfg.Ash.MegatonPunch.RingDuration + cfg.Ash.MegatonPunch.BallDuration, "ring": cfg.Ash.MegatonPunch.RingDuration, "bstart": cfg.Ash.MegatonPunch.BoltStart, "bcount": cfg.Ash.MegatonPunch.BoltCount, "bint": cfg.Ash.MegatonPunch.BoltInterval, "boffs": cfg.Ash.MegatonPunch.BoltOffsets, "dist": cfg.Ash.MegatonPunch.Distance, "radius": cfg.Ash.MegatonPunch.Radius, "fwscale": cfg.Ash.MegatonPunch.BallFollowScale, "fwdur": cfg.Ash.MegatonPunch.BallFollowDuration, "htscale": cfg.Ash.MegatonPunch.BallHitScale, "htdur": cfg.Ash.MegatonPunch.BallHitDuration, "fevery": float64(cfg.Ash.MegatonPunch.FlashEvery), "rscale": cfg.Ash.MegatonPunch.RingScale, "bscale": cfg.Ash.MegatonPunch.BallScale, "fscale": cfg.Ash.MegatonPunch.FistScale, "iscale": cfg.Ash.MegatonPunch.ImpactScale, "warn": b2f(cfg.Ash.MegatonPunch.ShowWarning), "text": b2f(cfg.Ash.MegatonPunch.ShowText), "fstart": cfg.Ash.MegatonPunch.FistStart, "fend": cfg.Ash.MegatonPunch.FistEnd},
		"stone": map[string]float64{"radius": cfg.Golem.RockTomb.StoneRadius, "hp": float64(cfg.Golem.RockTomb.StoneHP), "life": cfg.Golem.RockTomb.StoneDuration}, // the Golem's Rock Tomb stones
		"gengar": map[string]float64{"shadow": cfg.Gengar.ShadowSneak.ShadowRadius, "depth": cfg.Gengar.ShadowSneak.Height, "sneak": cfg.Gengar.ShadowSneak.Duration,
			"fire": cfg.Gengar.GhostFire.Radius, "ring": cfg.Gengar.GhostFire.RingRadius, "gfire": cfg.Gengar.Gigantamax.GhostFire.Radius,
			"scale": cfg.Gengar.ShadowBall.BallScale, "slam": cfg.Gengar.ShadowBall.SlamRadius, "ctime": cfg.Gengar.ShadowBall.ChargeTime, "pull": cfg.Gengar.ShadowBall.PullDuration,
			"orb": cfg.Gengar.ShadowBall.Radius, "orbhp": float64(cfg.Gengar.ShadowBall.HP),
			"sfire": cfg.Gengar.ShadowBall.Radius},
		"golem": map[string]any{"rstart": cfg.Golem.Roll.StartSpeed, "rend": cfg.Golem.Roll.EndSpeed, "rdur": cfg.Golem.Roll.Duration,
			"sscale": cfg.Golem.RockSlide.BallScale, "sslam": cfg.Golem.RockSlide.SlamRadius, "srange": cfg.Golem.RockSlide.Speed * cfg.Golem.RockSlide.Duration, "sflight": cfg.Golem.RockSlide.Duration, "slob": cfg.Golem.RockSlide.Height, "sshard": cfg.Golem.RockSlide.ShardRadius, "scharge": cfg.Golem.RockSlide.ChargeTime, "tring": cfg.Golem.RockTomb.RingRadius, "taim": cfg.Golem.RockTomb.AimDuration, "fring": cfg.Golem.RockFall.RingDuration, "fbstart": cfg.Golem.RockFall.BoltStart, "fbcount": cfg.Golem.RockFall.BoltCount, "fbint": cfg.Golem.RockFall.BoltInterval, "fboffs": cfg.Golem.RockFall.BoltOffsets, "frad": cfg.Golem.RockFall.Radius}, // the Golem's Roll and Rock Slide, for the page
		"whirl": map[string]float64{"ring": cfg.Gyarados.Whirlpool.RingDuration, "dist": cfg.Gyarados.Whirlpool.Distance, "radius": cfg.Gyarados.Whirlpool.Radius, "dur": cfg.Gyarados.Whirlpool.Duration, "geyser": cfg.Gyarados.Whirlpool.GeyserRadius,
			"height": cfg.Gyarados.Whirlpool.LaunchHeight, "linger": cfg.Gyarados.Whirlpool.RainLinger, "gscale": cfg.Gyarados.Whirlpool.GeyserScale, "dark": cfg.Gyarados.Whirlpool.SkyDark}, // Gyarados's Rain Whirlpool: the page draws the rain and the whirlpool
		"mew": map[string]float64{"shade": cfg.Mew.Teleport.Radius, "photon": cfg.Mew.Photon.Radius, "pwarn": cfg.Mew.Photon.WarningRadius, "pscale": cfg.Mew.Photon.Scale, "orb": cfg.Mew.Orb.Radius,
			"w": cfg.Mew.Headbutt.Width, "d": cfg.Mew.Headbutt.Distance, "sum": cfg.Mew.Headbutt.SummonDuration,
			"wl": cfg.Mew.Headbutt.WaveLength, "ww": cfg.Mew.Headbutt.WaveWidth, "ws": cfg.Mew.Headbutt.WaveSpeed,
			"ks":  cfg.Mew.Headbutt.KickScale,
			"aim": cfg.Mew.Psystrike.AimRange, "aimr": 3 * cfg.Mew.Orb.Radius, "uring": cfg.Mew.Psystrike.RingDuration, "udur": cfg.Mew.Psystrike.Duration, "uscale": cfg.Mew.Psystrike.Scale},
		"eevee": map[string]any{"hop": cfg.Eevee.Combo.HopDuration, "dur": cfg.Eevee.Combo.Duration, "leap": cfg.Eevee.Combo.LeapDistance, "slam": cfg.Eevee.Pounce.SlamRadius, "flame": cfg.Eevee.Ram.FlameRadius,
			"ramw": cfg.Eevee.Ram.Width, "ramd": cfg.Eevee.Ram.Distance, "ramsum": cfg.Eevee.Ram.SummonDuration, "pts": ptsRise, "pdive": ptsDive, "cflames": cfg.Eevee.Ram.CarryFlames, "pcharge": cfg.Eevee.Pounce.ChargeDuration,
			"pdist": cfg.Eevee.Pounce.PillarDistance, "pspace": cfg.Eevee.Pounce.PillarSpacing, "prad": cfg.Eevee.Pounce.PillarRadius},
		"wave":    map[string]float64{"width": cfg.Gyarados.Wave.Width, "speed": cfg.Gyarados.Wave.Speed, "distance": cfg.Gyarados.Wave.Distance, "summon": cfg.Gyarados.Wave.SummonDuration},
		"tail":    map[string]float64{"angle": cfg.Gyarados.TailWhip.Angle, "length": cfg.Gyarados.TailWhip.Length, "stun": cfg.Gyarados.TailWhip.StunDuration, "charge": cfg.Gyarados.TailWhip.ChargeDuration},
		"frost":   map[string]float64{"radius": cfg.Vulpix.FrostField.Radius, "scale": cfg.Vulpix.FrostField.Scale, "duration": cfg.Vulpix.FrostField.Duration, "ride": cfg.Vulpix.FrostField.SprayDuration},
		"storm":   map[string]float64{"radius": cfg.Vulpix.IceStorm.Radius, "interval": cfg.Vulpix.IceStorm.Interval, "strikes": float64(cfg.Vulpix.IceStorm.Strikes)},
		"fbeam":   map[string]float64{"len": cfg.Vulpix.FreezeBeam.Length, "control": cfg.Vulpix.FreezeBeam.ControlDuration, "pillar": cfg.Vulpix.FreezeBeam.PillarRadius, "hp": float64(cfg.Vulpix.FreezeBeam.PillarHP), "life": cfg.Vulpix.FreezeBeam.PillarDuration, "width": cfg.Vulpix.FreezeBeam.Width},
		"flyhigh": cfg.Rowlet.FlyHigh,
		"drift":   map[string]float64{"radius": cfg.Rowlet.Tailwind.Radius, "speed": cfg.Rowlet.Tailwind.Speed, "duration": cfg.Rowlet.Tailwind.Duration},
		"slash":   map[string]float64{"radius": cfg.Rowlet.Tailwind.Slash.Radius, "scale": cfg.Rowlet.Tailwind.Slash.Scale, "hp": float64(cfg.Rowlet.Tailwind.Slash.HP)},
		"arrow":   map[string]float64{"radius": cfg.Rowlet.Arrows.Radius, "hp": float64(cfg.Rowlet.Arrows.HP), "slow": cfg.Rowlet.Arrows.SlowDuration, "count": float64(cfg.Rowlet.Arrows.Count), "angle": cfg.Rowlet.Arrows.Angle, "charge": cfg.Rowlet.Arrows.ChargeDuration, "scale": cfg.Rowlet.Arrows.Scale},
		"tornado": map[string]float64{"radius": cfg.Rowlet.Tornado.Radius, "hp": float64(cfg.Rowlet.Tornado.HP), "charge": cfg.Rowlet.Tornado.ChargeDuration, "lift": cfg.Rowlet.Tornado.LiftHeight, "scale": cfg.Rowlet.Tornado.Scale},
		"leaf":    map[string]float64{"radius": cfg.Chikorita.LeafSlash.SlashRadius, "scale": cfg.Chikorita.LeafSlash.LeafScale},
		"razor":   map[string]float64{"radius": cfg.Chikorita.RazorLeaf.Radius, "scale": cfg.Chikorita.RazorLeaf.LeafScale, "hp": float64(cfg.Chikorita.RazorLeaf.LeafHP)},
		"vine":    map[string]float64{"len": cfg.Chikorita.VineWhip.Length, "w": cfg.Chikorita.VineWhip.Width, "angle": cfg.Chikorita.VineWhip.SweepAngle, "duration": cfg.Chikorita.VineWhip.SweepDuration, "charge": cfg.Chikorita.VineWhip.ChargeDuration, "recharge": cfg.Chikorita.VineWhip.RechargeDuration},
		"punch":   map[string]float64{"charge": cfg.Snorlax.IcePunch.ChargeDuration, "radius": cfg.Snorlax.IcePunch.Radius, "freeze": cfg.Snorlax.IcePunch.FreezeDuration, "distance": cfg.Snorlax.IcePunch.Distance},
		"ult":     ultMax(cfg), // per kind: the charge its third skill (Z) needs, 0 = it has none
		"tvolt": map[string]any{"radius": cfg.Pichu.ThousandVolt.Radius, "hp": float64(cfg.Pichu.ThousandVolt.HP), "rrad": cfg.Pichu.ThousandVolt.RingRadius, "boom": cfg.Pichu.ThousandVolt.ExplosionRadius, "time": cfg.Pichu.ThousandVolt.TerminalTime,
			"charge": cfg.Pichu.ThousandVolt.RingDuration + cfg.Pichu.ThousandVolt.BallDuration, "ring": cfg.Pichu.ThousandVolt.RingDuration, "bstart": cfg.Pichu.ThousandVolt.BoltStart, "bcount": cfg.Pichu.ThousandVolt.BoltCount, "bint": cfg.Pichu.ThousandVolt.BoltInterval, "boffs": cfg.Pichu.ThousandVolt.BoltOffsets, "link": cfg.Pichu.ThousandVolt.LinkWidth, "jump": cfg.Pichu.ThousandVolt.JumpHeight, "colors": cfg.Pichu.ThousandVolt.BoltColors, "dark": cfg.Pichu.ThousandVolt.SkyDark, "fevery": float64(cfg.Pichu.ThousandVolt.FlashEvery), "falpha": cfg.Pichu.ThousandVolt.FlashAlpha, "tip": cfg.Pichu.ThousandVolt.TipBallScale, "rscale": cfg.Pichu.ThousandVolt.RingScale, "bscale": cfg.Pichu.ThousandVolt.BallScale},
		"ball":    map[string]float64{"radius": cfg.Pichu.ElectroBall.Radius, "hp": float64(cfg.Pichu.ElectroBall.HP), "charge": cfg.Pichu.ElectroBall.ChargeTime, "scale": cfg.Pichu.ElectroBall.Scale},
		"beam":    map[string]float64{"len": hb.Length, "w": hb.Width, "charge": hb.ChargeDuration, "angle": hb.SweepAngle},
		"gbeam":   map[string]float64{"len": gb.Length, "w": gb.Width, "charge": gb.ChargeDuration, "angle": gb.SweepAngle}, // Gyarados's own
		"thunder": map[string]float64{"radius": th.Radius, "delay": th.Delay, "interval": th.Interval, "strikes": float64(th.Strikes), "range": th.AimRange},
		"fire":    map[string]float64{"length": fb.Length, "radius": fb.Radius, "hp": float64(fb.HP)},
		"bubble":  map[string]float64{"radius": cfg.Magikarp.BubbleBeam.Radius, "hp": float64(cfg.Magikarp.BubbleBeam.HP), "slow": cfg.Magikarp.BubbleBeam.SlowDuration, "rise": cfg.Magikarp.BubbleBeam.RiseHeight, "pop": cfg.Magikarp.BubbleBeam.ExplosionRadius},
		"toss":    map[string]float64{"radius": ts.Radius, "high": ts.High},
		"fly":     map[string]float64{"height": cfg.Charizard.Fly.Height},
		"volt":    map[string]float64{"radius": cfg.Pichu.VoltTackle.Radius, "uses": float64(cfg.Pichu.VoltTackle.MaxUses), "window": cfg.Pichu.VoltTackle.UseWindow, "scale": cfg.Pichu.VoltTackle.Scale, "taildur": cfg.Pichu.VoltTackle.TailDuration, "tailstep": cfg.Pichu.VoltTackle.TailStepDistance, "taildmg": float64(cfg.Pichu.VoltTackle.TailDamage), "taillen": cfg.Pichu.VoltTackle.TailLength, "tailjump": cfg.Pichu.VoltTackle.TailJumpHeight, "tailkb": cfg.Pichu.VoltTackle.TailKnockback, "tailslash": cfg.Pichu.VoltTackle.TailSlashRange, "hit": cfg.Pichu.VoltTackle.HitScale},
		// full cooldowns, so the pad's buttons can show how much of each is left
		"cooldown": map[string]float64{"dash": cfg.Pichu.VoltTackle.Cooldown, "thunder": th.Cooldown, "jump": cfg.Snorlax.Jump.Cooldown, "beam": hb.Cooldown, "gbeam": gb.Cooldown, "ball": cfg.Pichu.ElectroBall.Cooldown, "punch": cfg.Snorlax.IcePunch.Cooldown,
			"fly": cfg.Charizard.Fly.Cooldown, "fire": fb.Cooldown, "bubble": cfg.Magikarp.BubbleBeam.Cooldown, "toss": ts.Cooldown, "leaf": cfg.Chikorita.LeafSlash.Cooldown, "razor": cfg.Chikorita.RazorLeaf.Cooldown, "vine": cfg.Chikorita.VineWhip.Cooldown,
			"frost": cfg.Vulpix.FrostField.Cooldown, "storm": cfg.Vulpix.IceStorm.Cooldown, "fbeam": cfg.Vulpix.FreezeBeam.Cooldown,
			"drift": cfg.Rowlet.Tailwind.Cooldown, "arrow": cfg.Rowlet.Arrows.Cooldown, "twister": cfg.Rowlet.Tornado.Cooldown,
			"mega": cfg.Ash.MegatonPunch.Cooldown, "tree": tree.Cooldown, "comet": comet.Cooldown, "rock": rock.Cooldown, "slap": cfg.Jigglypuff.Combo.Cooldown, "pcut": cfg.Pikachu.Combo.Cooldown, "pjump": cfg.Pikachu.Jump.Cooldown, "pspin": cfg.Pikachu.Spin.Ground.Cooldown, "pgdash": cfg.Pikachu.Gigantamax.Dash.Cooldown, "pgjump": cfg.Pikachu.Gigantamax.Jump.Cooldown, "gx": cfg.Greninja.XSlash.Cooldown, "gs": cfg.Greninja.Split.Cooldown, "gw": cfg.Greninja.Shuriken.Cooldown, "abp": cfg.Ash.BurstPunch.Cooldown, "cpv": cfg.Ash.CometPunchV2.Cooldown, "roll": cfg.Jigglypuff.RollKick.Cooldown, "jjump": cfg.Jigglypuff.Jump.Cooldown, "gsneak": cfg.Gengar.ShadowSneak.Cooldown, "glick": cfg.Gengar.Gigantamax.Lick.Cooldown, "gdevour": cfg.Gengar.Gigantamax.Devour.Cooldown, "gfire": cfg.Gengar.GhostFire.Cooldown, "ggfire": cfg.Gengar.Gigantamax.GhostFire.Cooldown, "sball": cfg.Gengar.ShadowBall.Cooldown, "kick": cfg.Machamp.HighJumpKick.Cooldown, "akick": cfg.Ash.HighJumpKick.Cooldown, "mcomet": cfg.Machamp.CometPunch.Cooldown, "groll": cfg.Golem.Roll.Cooldown, "gslide": cfg.Golem.RockSlide.Cooldown, "upper": cfg.Machamp.Uppercut.Cooldown, "glp": cfg.Machamp.Gigantamax.LightningPunch.Cooldown, "gbp": cfg.Machamp.Gigantamax.BurstPunch.Cooldown, "mkick": cfg.Machamp.HighJumpKick.Cooldown, "hop": cfg.Magikarp.Jump.Cooldown, "wave": cfg.Gyarados.Wave.Cooldown, "tail": cfg.Gyarados.TailWhip.Cooldown, "ezap": cfg.Eevee.Combo.Cooldown, "epounce": cfg.Eevee.Pounce.Cooldown, "eram": cfg.Eevee.Ram.Cooldown, "mtp": cfg.Mew.Teleport.Cooldown, "mphoton": cfg.Mew.Photon.Cooldown, "mzen": cfg.Mew.Headbutt.Cooldown, "ehug": cfg.Eevee.Gigantamax.Embrace.Cooldown, "estars": cfg.Eevee.Gigantamax.Stars.Cooldown, "esand": cfg.Eevee.Gigantamax.Sand.Cooldown},
	})
	return hi
}

func (h *hub) serveWS(w http.ResponseWriter, req *http.Request) {
	mode := req.URL.Query().Get("mode") // the view the player opened the page in; it only matters to whoever opens the room
	if mode == "" {
		mode = modeMobile
	}
	if mode != modeMobile && mode != modeWeb {
		http.Error(w, "bad mode", http.StatusBadRequest)
		return
	}
	conn, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	c := &client{conn: conn, send: make(chan []byte, 8)}
	c.touch()
	defer c.logOpen(req)()
	go c.writePump()
	conn.SetReadLimit(512)
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		c.touch()
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	play := req.URL.Query().Get("play")
	if play != playComputer && play != playDummy && play != playSquad && play != playSquad3 && play != playVs2 && play != playWatch {
		play = playPlayer // a page that says nothing gets what every page used to: the menu, else whoever is waiting (the page itself asks for the computer unless told otherwise)
	}
	if play == playWatch { // no room and no slot: everybody watches the one arena
		h.serveWatch(c, conn)
		return
	}
	r, idx, ok := h.seatFor(c, mode, req.URL.Query().Get("menu") == "1", play)
	if ok && c.squad != nil {
		h.serveSquad(c, conn)
		return
	}
	if !ok {
		c.send <- []byte(`{"t":"full"}`) // also when the page left meanwhile: nobody reads it then
		close(c.send)
		return
	}

	r.mu.Lock()
	hi := hiMessage(r.g.cfg, r.mode, r.g.court, idx)
	c.send <- hi
	r.broadcastLobby() // both players learn who joined
	r.mu.Unlock()

	defer h.leave(r, idx)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			c.readErr = err
			return
		}
		c.touch()
		// The other messages from the page are the lobby's: the character choice {"pick":2}, the match type
		// {"team":true}, the team's order {"order":[2,0,3,1]} and {"repick":true} after a result, the handicap {"ease":30}; the rest is held keys.
		var m struct {
			Pick   *int    `json:"pick"`
			Team   *bool   `json:"team"`
			Size   *int    `json:"size"`
			Order  []int   `json:"order"`
			Repick bool    `json:"repick"`
			Ease   *int    `json:"ease"`
			Full   *bool   `json:"fullcharge"`
			NoUlt  *bool   `json:"noult"`
			Manual *bool   `json:"manual"`
			Scene  *string `json:"scene"`
			Bot    *int    `json:"bot"`
			Input
		}
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		r.mu.Lock()
		if m.Pick != nil || m.Team != nil || m.Size != nil || m.Order != nil || m.Repick || m.Ease != nil || m.Bot != nil || m.Full != nil || m.NoUlt != nil || m.Manual != nil || m.Scene != nil {
			switch {
			case m.Pick != nil:
				r.choose(idx, *m.Pick)
			case m.Team != nil:
				r.setTeam(*m.Team)
			case m.Size != nil:
				r.setSize(*m.Size)
			case m.Order != nil:
				r.setOrder(idx, m.Order)
			case m.Ease != nil:
				r.setEase(idx, *m.Ease)
			case m.Bot != nil:
				r.setBot(idx, *m.Bot)
			case m.Full != nil:
				r.setFull(*m.Full)
			case m.NoUlt != nil:
				r.setNoUltimate(*m.NoUlt)
			case m.Manual != nil:
				r.setManualAim(*m.Manual)
			case m.Scene != nil:
				r.setScene(*m.Scene)
			default:
				r.repick()
			}
			r.broadcastLobby() // also when refused, so the page learns what is taken
			r.mu.Unlock()
			continue
		}
		r.g.P[idx].In = personsInput(r.g.P[idx].Kind, m.Input)
		r.mu.Unlock()
	}
}

// personsInput is what a person's keys mean for the character they play. The page sends the same keys for everyone, and the server
// keeps those that fit. Machamp's person kicks with Skill. Ash's main button is the High Jump Kick (the page sends it as Skill), his two
// small ones the Tree Slam (Tree) and the Comet Punch, and Z the Megaton Punch (Ult); the rest is the computer's. The Golem's keys (Skill, Slide, Rock) are kept as they come.
func personsInput(kind int, in Input) Input {
	in.DX, in.DY = clampDir(in.DX), clampDir(in.DY)
	in.Kick = false
	if kind == ash { // the main button is the volley of punches, J the tree, K the High Jump Kick (the page sends it as Comet), L the Megaton Punch
		in.Volley, in.Skill, in.Mega, in.Kick, in.Comet = in.Skill, in.Tree, in.Ult, in.Comet, false
	}
	if kind == machamp { // the main button is the Uppercut (Skill); the High Jump Kick is on the K button, which the page sends as Rock
		in.Kick, in.Rock = in.Rock, false
	}
	in.Tree = false
	return in
}

// ultMax is, for each kind, the charge its ultimate needs (0 for a kind that has none), for the page's pad and its gauge.
func ultMax(cfg Config) []float64 {
	out := make([]float64, allForms)
	for k := range out {
		if u, ok := cfg.ultimateOf(k); ok {
			out[k] = u.Max
		}
	}
	return out
}

// b2f is 1 for true and 0 for false, for the numbers the page is sent.
func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func clampDir(v int) int { return min(max(v, -1), 1) }

// writePump is the only writer on the connection (gorilla requires that).
func (c *client) writePump() {
	ping := time.NewTicker(pingEvery)
	defer func() { ping.Stop(); c.conn.Close() }()
	for {
		select {
		case msg, ok := <-c.send:
			if !ok {
				return
			}
			c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				c.failed(err)
				return
			}
		case <-ping.C:
			c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.failed(err)
				return
			}
		}
	}
}

func newMux(cfg Config) *http.ServeMux {
	h := newHub(cfg)
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.serveWS)
	mux.HandleFunc("/clientlog", clientLog(&reportLimit{}))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	static := http.FileServer(http.Dir("static"))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache") // ask again each time (a 304 when unchanged), so a deploy reaches phones at once
		static.ServeHTTP(w, r)
	})
	return mux
}

func main() {
	cfgPath := envOr("CONFIG", "config.json")
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	log.Printf("config %s: %+v", cfgPath, cfg)

	addr := ":" + envOr("PORT", "8000")
	log.Printf("game listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, newMux(cfg)))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// burstForPage is a Burst Punch's numbers for the page.
func burstForPage(b BurstPunchCfg) map[string]any {
	return map[string]any{"c1": b.ExplosionColor1, "c2": b.ExplosionColor2, "charge": b.ChargeDuration, "dist": b.Distance, "radius": b.Radius, "height": b.Height, "erad": b.ExplosionRadius, "warn": b2f(b.ShowWarning), "fscale": b.FistScale, "escale": b.ExplosionScale, "count": float64(b.Count), "dur": b.Duration, "fin": b.FinaleScale}
}
