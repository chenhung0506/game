package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func dial(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	return dialIn(t, srv, "")
}

// dialIn opens the socket the way the page does from a given view ("mobile", "web" or "" for none). Nobody names a
// room: the server puts the player with whoever is waiting, or opens a room.
func dialIn(t *testing.T, srv *httptest.Server, mode string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	if mode != "" {
		url += "?mode=" + mode
	}
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// next reads messages until one has type want, or fails after 2s.
func next(t *testing.T, c *websocket.Conn, want string) map[string]any {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		_, data, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for %q: %v", want, err)
		}
		var m map[string]any
		json.Unmarshal(data, &m)
		if m["t"] == want {
			return m
		}
	}
}

// pick sends the character choice the page sends from its selection screen.
func pick(t *testing.T, c *websocket.Conn, kind int) {
	t.Helper()
	if err := c.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf(`{"pick":%d}`, kind))); err != nil {
		t.Fatal(err)
	}
}

// lobbyWith reads lobby messages until the picks are want (-1 = none yet).
func lobbyWith(t *testing.T, c *websocket.Conn, want [2]int) {
	t.Helper()
	for {
		m := next(t, c, "lobby")
		p := m["picks"].([]any)
		if p[0] == float64(want[0]) && p[1] == float64(want[1]) {
			return
		}
	}
}

// startMatch connects two players to a room and has them pick the given characters.
func startMatch(t *testing.T, srv *httptest.Server, ka, kb int) (a, b *websocket.Conn) {
	t.Helper()
	a, b = dial(t, srv), dial(t, srv)
	pick(t, a, ka)
	pick(t, b, kb)
	next(t, a, "s")
	next(t, b, "s")
	return a, b
}

func TestTwoPlayersMatchAndTheThirdWaitsInARoomOfItsOwn(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()

	a := dial(t, srv)
	hi := next(t, a, "hi")
	if hi["you"] != float64(0) {
		t.Fatalf("first player index = %v, want 0", hi["you"])
	}
	if th, ok := hi["thunder"].(map[string]any); !ok || th["radius"] != float64(60) || th["delay"] != float64(1) || th["interval"] != float64(0.5) || th["strikes"] != float64(3) {
		t.Fatalf("hi.thunder = %v, want the configured radius/delay/interval/strikes", hi["thunder"])
	}
	if arena, ok := hi["arena"].(map[string]any); !ok || arena["w"] != float64(2000) || arena["h"] != float64(1000) {
		t.Fatalf("hi.arena = %v, want 2000x1000", hi["arena"])
	}
	if rd, ok := hi["radius"].([]any); !ok || len(rd) != 18 || rd[0] != float64(16) || rd[1] != float64(24) || rd[2] != float64(26) || rd[3] != float64(18) || rd[4] != float64(14) || rd[5] != float64(13) || rd[6] != float64(10) || rd[7] != float64(30) || rd[8] != float64(30) || rd[9] != float64(18) || rd[10] != float64(22) || rd[11] != float64(20) || rd[12] != float64(27) || rd[13] != float64(18) || rd[14] != float64(16) || rd[15] != float64(16) || rd[16] != float64(36) || rd[17] != float64(28) {
		t.Fatalf("hi.radius = %v, want [16 24 26 18 14 13 10 30 30 18 22 20 27 18 16 36 28]: the client draws each body at its size, indexed by kind (Magikarp, then the Gyarados it becomes)", hi["radius"])
	}
	if pu, ok := hi["punch"].(map[string]any); !ok || pu["charge"] != float64(0.4) || pu["radius"] != float64(40) || pu["freeze"] != float64(1.5) {
		t.Fatalf("hi.punch = %v, want charge 0.4 / radius 40 / freeze 1.5", hi["punch"])
	}
	if gb, ok := hi["gbeam"].(map[string]any); !ok || gb["len"] != float64(450) || gb["charge"] != float64(0.6) {
		t.Fatalf("hi.gbeam = %v, want Gyarados's own beam numbers (the client draws its warning fan from them)", hi["gbeam"])
	}
	if cd, ok := hi["cooldown"].(map[string]any); !ok || cd["gbeam"] != float64(5) {
		t.Fatalf("hi.cooldown.gbeam = %v, want 5: the Gyarados pad button counts it down", hi["cooldown"])
	}
	if cd, ok := hi["cooldown"].(map[string]any); !ok || cd["punch"] != float64(5) {
		t.Fatalf("hi.cooldown.punch = %v, want 5", hi["cooldown"])
	}
	if mh, ok := hi["maxhp"].([]any); !ok || len(mh) != 18 || mh[0] != float64(100) || mh[1] != float64(100) || mh[2] != float64(120) || mh[3] != float64(110) || mh[4] != float64(100) || mh[5] != float64(100) || mh[6] != float64(70) || mh[7] != float64(140) || mh[8] != float64(125) || mh[9] != float64(110) || mh[10] != float64(130) || mh[11] != float64(120) || mh[12] != float64(400) || mh[13] != float64(110) || mh[14] != float64(100) || mh[15] != float64(100) || mh[16] != float64(170) || mh[17] != float64(100000) {
		t.Fatalf("hi.maxhp = %v, want [100 100 120 110 100 100 70 140 125 110 130 120 400 110 100 170 100000]: the client scales the HP bars with it", hi["maxhp"])
	}
	if lf, ok := hi["leaf"].(map[string]any); !ok || lf["radius"] != float64(90) || lf["scale"] != float64(2.5) {
		t.Fatalf("hi.leaf = %v, want the Leaf Slash radius 90 and leaf scale 2.5", hi["leaf"])
	}
	if rz, ok := hi["razor"].(map[string]any); !ok || rz["radius"] != float64(10) || rz["scale"] != float64(1) || rz["hp"] != float64(5) {
		t.Fatalf("hi.razor = %v, want radius 10, scale 1, hp 5", hi["razor"])
	}
	// The client draws the beam's warning line from these, not from hard-coded numbers.
	if beam, ok := hi["beam"].(map[string]any); !ok || beam["len"] != float64(450) || beam["w"] != float64(50) || beam["charge"] != float64(0.6) || beam["angle"] != float64(30) {
		t.Fatalf("hi.beam = %v, want the configured length/width/charge", hi["beam"])
	}
	// The pad's buttons draw their countdown from these.
	if cd, ok := hi["cooldown"].(map[string]any); !ok || cd["dash"] != float64(0.6) || cd["thunder"] != float64(4) || cd["jump"] != float64(1.5) || cd["beam"] != float64(5) {
		t.Fatalf("hi.cooldown = %v, want dash 0.6 / thunder 4 / jump 1.5 / beam 5", hi["cooldown"])
	}
	if cd := hi["cooldown"].(map[string]any); cd["fly"] != float64(8) || cd["fire"] != float64(8) || cd["toss"] != float64(10) {
		t.Fatalf("hi.cooldown = %v, want Charizard's fly 8 / fire 8 / toss 10", cd)
	}
	if v, ok := hi["volt"].(map[string]any); !ok || v["uses"] != float64(3) || v["radius"] != float64(16) || v["window"] != float64(2) {
		t.Fatalf("hi.volt = %v, want 3 uses in a 2s window: the button shows the uses left", hi["volt"])
	}
	if fr, ok := hi["frost"].(map[string]any); !ok || fr["radius"] != float64(40) || fr["scale"] != float64(1) {
		t.Fatalf("hi.frost = %v, want radius 40 and scale 1: the client draws the iceberg at radius x scale", hi["frost"])
	}
	if l := next(t, a, "lobby"); l["here"].([]any)[1] != false {
		t.Fatalf("lobby = %v, want the opponent absent", l)
	}

	b := dial(t, srv)
	if got := next(t, b, "hi")["you"]; got != float64(1) {
		t.Fatalf("second player index = %v, want 1", got)
	}
	if l := next(t, a, "lobby"); l["here"].([]any)[1] != true {
		t.Fatalf("lobby = %v, want the opponent here once it joined", l)
	}
	pick(t, a, charizard)
	pick(t, b, pichu)
	next(t, a, "s") // snapshots flow once both are here and both have picked
	next(t, b, "s")

	// A third player is not turned away: nobody is waiting, so it opens a room of its own, and the fourth joins it.
	c := dial(t, srv)
	if got := next(t, c, "hi")["you"]; got != float64(0) {
		t.Fatalf("third player index = %v, want 0 in a room of its own", got)
	}
	if l := next(t, c, "lobby"); l["here"].([]any)[1] != false {
		t.Fatalf("lobby = %v, want the third player alone", l)
	}
	d := dial(t, srv)
	if got := next(t, d, "hi")["you"]; got != float64(1) {
		t.Fatalf("fourth player index = %v, want 1: the one who is waiting", got)
	}
}

// Nobody plays before both have picked, and the picks decide who is who.
func TestPickingCharactersStartsTheMatch(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()
	a, b := dial(t, srv), dial(t, srv)

	pick(t, a, snorlax)
	lobbyWith(t, b, [2]int{snorlax, -1}) // the opponent sees what was picked
	pick(t, b, gyarados)                 // Gyarados is only ever a form
	pick(t, b, -1)
	lobbyWith(t, b, [2]int{snorlax, -1})

	pick(t, b, charizard)
	ps := next(t, a, "s")["p"].([]any)
	if k0, k1 := ps[0].(map[string]any)["k"], ps[1].(map[string]any)["k"]; k0 != float64(snorlax) || k1 != float64(charizard) {
		t.Fatalf("kinds in the snapshot = %v, %v, want snorlax in slot 0 and charizard in slot 1", k0, k1)
	}
	if hp := ps[1].(map[string]any)["hp"]; hp != float64(120) {
		t.Fatalf("charizard's hp = %v, want its max_hp 120", hp)
	}

	// Once the match is on, picks are ignored: nobody changes character mid-fight.
	pick(t, a, pichu)
	for i := 0; i < 5; i++ {
		ps = next(t, b, "s")["p"].([]any)
		if k := ps[0].(map[string]any)["k"]; k != float64(snorlax) {
			t.Fatalf("slot 0's kind = %v after a pick during the match, want it unchanged", k)
		}
	}
}

// Leaving sends the other player back to the character choice, keeping its pick; the next one chooses
// something else and the match starts again with them.
func TestLeavingReturnsToTheLobby(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()
	a, b := startMatch(t, srv, pichu, snorlax)

	b.Close()
	lobbyWith(t, a, [2]int{pichu, -1})

	c := dial(t, srv)
	pick(t, c, charizard)
	ps := next(t, a, "s")["p"].([]any)
	if k := ps[1].(map[string]any)["k"]; k != float64(charizard) {
		t.Fatalf("slot 1's kind = %v, want charizard", k)
	}
}

func TestInputMovesPlayerAndLeaveSendsWait(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()

	a, b := startMatch(t, srv, pichu, snorlax)
	x0 := next(t, b, "s")["p"].([]any)[0].(map[string]any)["x"].(float64) // the real spawn point

	a.WriteMessage(websocket.TextMessage, []byte(`{"dx":1,"dy":0}`))
	x := x0
	for i := 0; i < 30 && x <= x0+10; i++ {
		x = next(t, b, "s")["p"].([]any)[0].(map[string]any)["x"].(float64)
	}
	if x <= x0+10 {
		t.Fatalf("player 0 x = %v (started at %v), want it to move right when holding right", x, x0)
	}

	a.Close()
	lobbyWith(t, b, [2]int{-1, snorlax})
}

// The room takes the court of the view it was opened from, whatever the second player opens it with.
func TestRoomCourtFollowsTheViewThatOpenedIt(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Court.Mobile = CourtConfig{MinWidth: 600, MinLength: 1200, MaxWidth: 600, MaxLength: 1200, ZoomInDistance: 1, ZoomOutDistance: 2, ZoomSpeed: 1}
	cfg.Court.Web = CourtConfig{MinWidth: 900, MinLength: 1600, MaxWidth: 900, MaxLength: 1600, ZoomInDistance: 1, ZoomOutDistance: 2, ZoomSpeed: 1}
	srv := httptest.NewServer(newMux(cfg))
	defer srv.Close()
	arenaOf := func(hi map[string]any) (w, h float64) {
		a := hi["arena"].(map[string]any)
		return a["w"].(float64), a["h"].(float64)
	}
	for _, tc := range []struct {
		name, first, second string
		w, h                float64
	}{
		{"phone opens", "mobile", "web", 1200, 600},
		{"web opens", "web", "mobile", 1600, 900},
		{"no mode counts as phone", "", "web", 1200, 600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := dialIn(t, srv, tc.first)
			if w, h := arenaOf(next(t, a, "hi")); w != tc.w || h != tc.h {
				t.Fatalf("first player's arena = %vx%v, want %vx%v", w, h, tc.w, tc.h)
			}
			b := dialIn(t, srv, tc.second)
			if w, h := arenaOf(next(t, b, "hi")); w != tc.w || h != tc.h {
				t.Fatalf("second player's arena = %vx%v, want the room's %vx%v", w, h, tc.w, tc.h)
			}
		})
	}
}

func TestBadModeRejected(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?mode=tablet"
	if _, resp, err := websocket.DefaultDialer.Dial(url, nil); err == nil || resp == nil || resp.StatusCode != 400 {
		t.Fatalf("want HTTP 400 handshake failure, got err=%v resp=%v", err, resp)
	}
}

// Both players may pick the same character.
func TestBothPlayersMayPickTheSameCharacter(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()
	a, b := startMatch(t, srv, snorlax, snorlax)
	ps := next(t, a, "s")["p"].([]any)
	if k0, k1 := ps[0].(map[string]any)["k"], ps[1].(map[string]any)["k"]; k0 != float64(snorlax) || k1 != float64(snorlax) {
		t.Fatalf("kinds = %v, %v, want snorlax twice", k0, k1)
	}
	_ = b
}

func TestTeamMatchOverTheWire(t *testing.T) {
	srv := httptest.NewServer(newMux(DefaultConfig()))
	defer srv.Close()
	a, b := dial(t, srv), dial(t, srv)
	a.WriteMessage(websocket.TextMessage, []byte(`{"team":true}`))
	for deadline := time.Now().Add(2 * time.Second); ; {
		if next(t, a, "lobby")["team"] == true {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the lobby never said team")
		}
	}
	a.WriteMessage(websocket.TextMessage, []byte(`{"order":[1,0,2,3,4,5]}`))
	b.WriteMessage(websocket.TextMessage, []byte(`{"order":[0,1,2,3,4,5]}`))
	s := next(t, a, "s")
	tm, ok := s["tm"].(map[string]any)
	if !ok || tm["o"] != false {
		t.Fatalf("snapshot %v, want a team section", s)
	}
	if k := s["p"].([]any)[0].(map[string]any)["k"]; k != float64(1) {
		t.Fatalf("slot 0 plays %v, want its first in order: 1", k)
	}
}

// The page draws each beam's warning fan and counts its cooldown from what hi says, and Gyarados's beam is its own.
func TestHiCarriesGyaradosBeamSeparatelyFromSnorlaxs(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Gyarados.HyperBeam.Length, cfg.Gyarados.HyperBeam.Cooldown, cfg.Gyarados.HyperBeam.SweepAngle = 333, 7, 11
	srv := httptest.NewServer(newMux(cfg))
	defer srv.Close()
	hi := next(t, dial(t, srv), "hi")
	gb, _ := hi["gbeam"].(map[string]any)
	sb, _ := hi["beam"].(map[string]any)
	cd, _ := hi["cooldown"].(map[string]any)
	if gb["len"] != float64(333) || gb["angle"] != float64(11) || sb["len"] != float64(450) || cd["gbeam"] != float64(7) || cd["beam"] != float64(5) {
		t.Fatalf("hi.gbeam %v, hi.beam %v, cooldowns %v: each beam should carry its own numbers", gb, sb, cd)
	}
}

// The field is the `max_*` court; the camera window and its zoom rule travel in the `hi` message.
func TestTheCourtIsTheMaxSizeAndTheHiCarriesTheCamera(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Court.Mobile = CourtConfig{MinWidth: 600, MinLength: 1000, MaxWidth: 800, MaxLength: 1200, ZoomInDistance: 500, ZoomOutDistance: 800, ZoomSpeed: 0.5, SeaMargin: 250}
	if g := NewGameFor(cfg, modeMobile); g.court.Width != 800 || g.court.Length != 1200 {
		t.Fatalf("court %vx%v, want the max 1200x800", g.court.Length, g.court.Width)
	}
	srv := httptest.NewServer(newMux(cfg))
	defer srv.Close()
	hi := next(t, dialIn(t, srv, "mobile"), "hi")
	cam := hi["cam"].(map[string]any)
	for k, want := range map[string]float64{"minw": 1000, "minh": 600, "maxw": 1200, "maxh": 800, "zin": 500, "zout": 800, "zspeed": 0.5, "margin": 250} {
		if cam[k] != want {
			t.Errorf("cam[%s] = %v, want %v", k, cam[k], want)
		}
	}
}
