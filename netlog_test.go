package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// find waits for a logged line holding every part.
func (l *logBuf) find(parts ...string) bool {
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		l.mu.Lock()
		lines := strings.Split(l.b.String(), "\n")
		l.mu.Unlock()
	line:
		for _, line := range lines {
			for _, p := range parts {
				if !strings.Contains(line, p) {
					continue line
				}
			}
			return true
		}
	}
	return false
}

func captureLog(t *testing.T) *logBuf {
	b := &logBuf{}
	log.SetOutput(b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return b
}

func TestSocketOpenAndCloseAreLogged(t *testing.T) {
	out := captureLog(t)
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()
	for _, play := range []string{"computer", "squad", "watch"} {
		sid := "sid-" + play
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws?sid="+sid+"&play="+play, http.Header{"X-Real-IP": {"203.0.113.7"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Fatal(err)
		}
		if !out.find("ws open", sid, "203.0.113.7") {
			t.Fatalf("%s: no open line", play)
		}
		conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, ""))
		if !out.find("ws close", sid, "page closed", "1001", "dropped=0") {
			t.Fatalf("%s: no close line with the page's code: %s", play, out.b.String())
		}
		conn.Close()
	}
	// a socket cut with no goodbye, as a phone losing its network does
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws?sid=cut&play=computer", nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.ReadMessage()
	conn.UnderlyingConn().Close()
	if !out.find("ws close", `sid="cut"`, "1006") {
		t.Fatalf("no close line for a cut socket: %s", out.b.String())
	}
}

func TestCloseReason(t *testing.T) {
	c := &client{}
	c.readErr = os.ErrDeadlineExceeded // what a missed pong gives: a net.Error that timed out
	if got := c.closeReason(); !strings.Contains(got, "no pong") {
		t.Errorf("timeout: %q", got)
	}
	c.failed(websocket.ErrCloseSent)
	if got := c.closeReason(); !strings.Contains(got, "no pong") {
		t.Errorf("a write after the page closed must not hide the read's reason: %q", got)
	}
	c.failed(os.ErrDeadlineExceeded)
	if got := c.closeReason(); !strings.HasPrefix(got, "write failed") {
		t.Errorf("write: %q", got)
	}
}

func TestPushCountsDroppedFrames(t *testing.T) {
	c := &client{send: make(chan []byte, 1)}
	for range 3 {
		c.push([]byte("x"))
	}
	if got := c.drops.Load(); got != 2 {
		t.Errorf("drops = %d, want 2", got)
	}
}

func TestClientReportIsLoggedAndBounded(t *testing.T) {
	out := captureLog(t)
	h := newMux(DefaultConfig())
	post := func(body string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/clientlog", strings.NewReader(body)))
		return w.Code
	}
	if code := post(`{"sid":"abc","code":1006,"hidden_ms":12000,"extra":"SECRET","net":"4g\nfake line"}`); code != http.StatusNoContent {
		t.Fatalf("report: %d", code)
	}
	if !out.find("ws client", `"sid":"abc"`, `"code":1006`, `"hidden_ms":12000`) || strings.Contains(out.b.String(), "SECRET") || strings.Contains(out.b.String(), "\nfake") {
		t.Fatalf("log: %s", out.b.String())
	}
	if code := post("not json"); code != http.StatusBadRequest {
		t.Errorf("junk: %d", code)
	}
	if code := post(`{"sid":"` + strings.Repeat("a", 2000) + `"}`); code != http.StatusBadRequest {
		t.Errorf("too big: %d", code)
	}
	last := 0
	for range reportsPerMinute {
		last = post(`{}`)
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("past the limit: %d", last)
	}
}
