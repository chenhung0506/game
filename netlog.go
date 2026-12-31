package main

// Connection logging, to tell why a player dropped: the server writes a line when a socket opens and one when it closes, the page
// reports what it saw from its side (POST /clientlog, the two are joined by sid), and a match loop that stalls says so.

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// push queues a match snapshot without blocking the loop. A page too slow to drain its queue loses the frame; the count goes in the log.
func (c *client) push(msg []byte) {
	c.lastSnap.Store(time.Now().UnixNano())
	select {
	case c.send <- msg:
	default:
		c.drops.Add(1)
	}
}

// failed records why the writer gave up. Writing to a socket the page has already closed is not news: the reader has the reason.
func (c *client) failed(err error) {
	if errors.Is(err, websocket.ErrCloseSent) {
		return
	}
	s := err.Error()
	c.writeErr.Store(&s)
}

func clip(s string, n int) string { return s[:min(len(s), n)] }

// logOpen notes a new socket and returns the function that notes its end.
func (c *client) logOpen(req *http.Request) func() {
	opened := time.Now()
	q := req.URL.Query()
	c.sid = clip(q.Get("sid"), 16)
	ip := req.Header.Get("X-Real-IP") // set by the reverse proxy
	if ip == "" {
		ip = req.RemoteAddr
	}
	log.Printf("ws open sid=%q ip=%q play=%q mode=%q ua=%q", c.sid, ip, clip(q.Get("play"), 16), clip(q.Get("mode"), 8), clip(req.UserAgent(), 160))
	return func() {
		quiet := time.Since(time.Unix(0, c.seen.Load()))
		fighting := time.Since(time.Unix(0, c.lastSnap.Load())) < time.Second
		log.Printf("ws close sid=%q reason=%q after=%s quiet=%s fighting=%t dropped=%d",
			c.sid, c.closeReason(), time.Since(opened).Round(time.Second), quiet.Round(100*time.Millisecond), fighting, c.drops.Load())
	}
}

// closeReason says which side gave up first: a failed write (the writer then closes the socket, so the read error only echoes it),
// else what the read got.
func (c *client) closeReason() string {
	if w := c.writeErr.Load(); w != nil {
		return "write failed: " + *w
	}
	var ce *websocket.CloseError
	var ne net.Error
	switch {
	case c.readErr == nil:
		return "server closed (room full or left)"
	case errors.As(c.readErr, &ce):
		return "page closed: " + ce.Error() // 1001 = left the page, 1006 = the network cut it with no goodbye
	case errors.As(c.readErr, &ne) && ne.Timeout():
		return "no pong for " + pongWait.String()
	default:
		return "read failed: " + c.readErr.Error()
	}
}

const reportsPerMinute = 60 // anyone can post to /clientlog: this bounds what it can write into the log

type reportLimit struct {
	mu    sync.Mutex
	since time.Time
	n     int
}

func (l *reportLimit) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.since) >= time.Minute {
		l.since, l.n = now, 0
	}
	l.n++
	return l.n <= reportsPerMinute
}

// clientReport is what the page saw when its socket closed. Only these fields reach the log.
type clientReport struct {
	Sid      string `json:"sid"`
	Code     int    `json:"code"`       // the close code the browser saw
	Open     int    `json:"open_s"`     // how long the socket was open, seconds
	Fighting bool   `json:"fighting"`   // a match was on screen
	SinceMsg int    `json:"since_msg"`  // ms from the last message to the close
	MsgGap   int    `json:"msg_gap"`    // longest wait between snapshots in the last 30 s, ms
	FrameGap int    `json:"frame_gap"`  // longest wait between drawn frames in the last 30 s, ms (a busy phone)
	Hidden   bool   `json:"hidden"`     // the page was in the background when it closed
	HiddenMs int    `json:"hidden_ms"`  // how long it was last in the background, ms
	HiddenAt int    `json:"hidden_ago"` // ms since it came back, -1 = never left
	Online   bool   `json:"online"`
	Net      string `json:"net"` // navigator.connection.effectiveType, empty where the browser has none (iOS)
}

func clientLog(l *reportLimit) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 1024))
		var r clientReport
		if err != nil || json.Unmarshal(body, &r) != nil {
			http.Error(w, "bad report", http.StatusBadRequest)
			return
		}
		if !l.allow(time.Now()) {
			http.Error(w, "too many", http.StatusTooManyRequests)
			return
		}
		r.Sid, r.Net = clip(r.Sid, 16), clip(r.Net, 8)
		line, _ := json.Marshal(r)
		log.Printf("ws client %s", line)
		w.WriteHeader(http.StatusNoContent)
	}
}

const (
	stallGap  = 150 * time.Millisecond // a tick this late is seen as a freeze by the players
	stallWork = 25 * time.Millisecond  // a tick is 33 ms: above this the loop is close to falling behind
)

// pace watches one match loop for stalls, saying so at most every 5 s.
type pace struct{ last, said time.Time }

// tick is called with the time a tick started, after its work is done.
func (p *pace) tick(start time.Time, room string) {
	var gap time.Duration
	if !p.last.IsZero() {
		gap = start.Sub(p.last)
	}
	p.last = start
	work := time.Since(start)
	if (gap < stallGap && work < stallWork) || start.Sub(p.said) < 5*time.Second {
		return
	}
	p.said = start
	log.Printf("slow tick room=%q gap=%s work=%s", room, gap.Round(time.Millisecond), work.Round(time.Millisecond))
}
