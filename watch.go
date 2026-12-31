package main

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/gorilla/websocket"
	"sync"
)

// The arena ("看電腦對戰") is one match between two computers that everybody who opens it watches together. There is exactly one for the
// whole server, however many people are looking: anyone may pick the two characters, but only while no match is on, so the load of
// it is one game at 30 Hz (plus one snapshot sent to each viewer) and cannot grow with the number of people. A match ends by itself
// (a winner, or `watchMaxFight` at the latest), its result stays up for `resultHold`, and then the arena is idle again, running nothing,
// until someone picks. It also stops at once when the last viewer leaves.
const (
	maxWatchers   = 100             // viewers at once (each one is sent every snapshot)
	watchMaxFight = 4 * time.Minute // a fight that is still going then is stopped and goes to the one with more HP left
	playWatch     = "watch"
)

type arena struct {
	mu      sync.Mutex
	g       *Game
	viewers map[*client]struct{}
	bots    [2]*Bot
	running bool // the loop goroutine is alive
	on      bool // a match is on: being fought, or its result is showing
	started time.Time
	overAt  time.Time // zero while it is being fought
	winner  int
	wait    int // ticks of countdown left
}

func newArena(cfg Config) *arena {
	return &arena{g: NewGameFor(cfg, modeWeb), viewers: map[*client]struct{}{}, winner: -1}
}

// watchable is whether the computer plays kind.
func watchable(kind int) bool { return slices.Contains(botKinds, kind) }

// start begins a match of the two characters, unless one is on already or a character is not one the computer plays. Must be called with a.mu held.
func (a *arena) start(k0, k1 int) bool {
	if a.on || !watchable(k0) || !watchable(k1) || a.g.bans(k0) || a.g.bans(k1) {
		return false
	}
	a.g.P[0].Kind, a.g.P[1].Kind = k0, k1
	a.g.Reset()
	seed := uint64(time.Now().UnixNano())
	a.bots = [2]*Bot{newBot(k0, seed), newBot(k1, seed+1000)}
	a.on, a.started, a.overAt, a.winner = true, time.Now(), time.Time{}, -1
	a.wait = a.g.cfg.countdownTicks()
	if !a.running {
		a.running = true
		go a.loop()
	}
	return true
}

// lobby is what an idle arena tells the page: nothing is on, choose two characters. Must be called with a.mu held.
func (a *arena) lobby() []byte {
	msg, _ := json.Marshal(map[string]any{"t": "lobby", "watch": true, "on": a.on, "picks": [2]int{-1, -1}, "here": [2]bool{true, true}, "watchers": len(a.viewers), "noult": a.g.cfg.NoUltimate, "manual": a.g.cfg.ManualAim, "scene": a.g.cfg.Scene})
	return msg
}

// setNoUltimate turns ultimates off or on for the arena, only while it is idle, and tells every viewer. Must be called with a.mu held.
func (a *arena) setNoUltimate(on bool) {
	if a.on || a.g.cfg.NoUltimate == on {
		return
	}
	a.g.setNoUltimate(on)
	a.broadcast(hiMessage(a.g.cfg, modeWeb, a.g.court, 0))
	a.broadcast(a.lobby())
}

// setManualAim turns 禁用自動攻擊 off or on for the arena, only while it is idle, and tells every viewer. It changes
// nothing here (both sides are the computer, which the option never touches); the box just shows the room's setting.
// Must be called with a.mu held.
func (a *arena) setManualAim(on bool) {
	if a.on || a.g.cfg.ManualAim == on {
		return
	}
	a.g.setManualAim(on)
	a.broadcast(a.lobby())
}

// broadcast must be called with a.mu held. A viewer whose buffer is full misses this snapshot; the next supersedes it.
func (a *arena) broadcast(msg []byte) {
	for c := range a.viewers {
		c.push(msg)
	}
}

func (a *arena) loop() {
	t := time.NewTicker(time.Second / tickRate)
	defer t.Stop()
	var p pace
	for range t.C {
		start := time.Now()
		a.mu.Lock()
		if !a.on || len(a.viewers) == 0 { // nobody is looking, or it is over: run nothing
			a.on, a.running = false, false
			a.mu.Unlock()
			return
		}
		msg, over := a.step(time.Now())
		a.broadcast(msg)
		if over {
			a.on = false
			a.broadcast(a.lobby())
		}
		a.mu.Unlock()
		p.tick(start, "watch")
	}
}

// step advances the match by one tick and returns the snapshot to send, and whether the result has been shown long enough. Must be called with a.mu held.
func (a *arena) step(now time.Time) (msg []byte, over bool) {
	var events []Event
	if a.wait > 0 {
		a.wait--
	} else if a.overAt.IsZero() {
		for i, b := range a.bots {
			a.g.bot[i] = true // 禁用自動攻擊 never touches the computer
			a.g.P[i].In = b.Decide(a.g, i)
		}
		events = a.g.Step(1.0 / tickRate)
		if w := a.g.Winner(); w >= 0 {
			a.overAt, a.winner = now, w
		} else if now.Sub(a.started) > watchMaxFight {
			a.overAt, a.winner = now, 0
			if a.g.P[1].HP*a.g.maxHP(0) > a.g.P[0].HP*a.g.maxHP(1) { // the larger share of its own full HP
				a.winner = 1
			}
		}
	} else if now.Sub(a.overAt) > resultHold {
		over = true
	}
	msg, _ = json.Marshal(struct {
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
		TR *Terrain    `json:"tr,omitempty"`
		CN float64     `json:"cn,omitempty"`
	}{"s", a.g.P, events, a.g.Balls, a.g.Frost, a.g.Fires, a.g.Shards, a.g.Rocks, a.g.Icicles, a.winner, a.g.Ease, a.g.Terrain, float64(a.wait) / tickRate})
	return msg, over
}

// add seats a viewer, with the greeting and, if nothing is on, the lobby to choose in; false when there are too many. Must be called with a.mu held.
func (a *arena) add(c *client) bool {
	if len(a.viewers) >= maxWatchers {
		return false
	}
	a.viewers[c] = struct{}{}
	c.send <- hiMessage(a.g.cfg, modeWeb, a.g.court, 0)
	if !a.on {
		c.send <- a.lobby()
	}
	return true
}

func (a *arena) remove(c *client) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.viewers[c]; ok {
		delete(a.viewers, c)
		close(c.send) // only closed under a.mu, which is also held while broadcasting
	}
}

// serveWatch is the conversation with one viewer: it may say {"watch":[a,b]}, the two characters to start a match with, and {"noult":bool}.
func (h *hub) serveWatch(c *client, conn *websocket.Conn) {
	a := h.arena
	a.mu.Lock()
	ok := a.add(c)
	a.mu.Unlock()
	if !ok {
		c.send <- []byte(`{"t":"full"}`)
		close(c.send)
		return
	}
	defer a.remove(c)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			c.readErr = err
			return
		}
		c.touch()
		var m struct {
			Watch  []int   `json:"watch"`
			NoUlt  *bool   `json:"noult"`
			Manual *bool   `json:"manual"`
			Scene  *string `json:"scene"`
		}
		if json.Unmarshal(data, &m) != nil || (len(m.Watch) != 2 && m.NoUlt == nil && m.Manual == nil && m.Scene == nil) {
			continue
		}
		a.mu.Lock()
		if m.NoUlt != nil {
			a.setNoUltimate(*m.NoUlt)
			a.mu.Unlock()
			continue
		}
		if m.Manual != nil {
			a.setManualAim(*m.Manual)
			a.mu.Unlock()
			continue
		}
		if m.Scene != nil {
			if !a.on {
				a.g.setScene(*m.Scene)
				a.broadcast(a.lobby())
			}
			a.mu.Unlock()
			continue
		}
		if !a.start(m.Watch[0], m.Watch[1]) {
			select { // refused (one is on, or a bad character): tell this viewer what is going on
			case c.send <- a.lobby():
			default:
			}
		}
		a.mu.Unlock()
	}
}
