package main

import (
	"testing"
	"time"
)

// newTestArena is an arena whose loop is not started by start, so a test can step it itself.
func newTestArena() *arena {
	a := newArena(DefaultConfig())
	a.running = true
	return a
}

func newWatchClient() *client { return &client{send: make(chan []byte, 64)} }

func TestOnlyOneArenaMatchAtATime(t *testing.T) {
	a := newTestArena()
	if !a.add(newWatchClient()) {
		t.Fatal("the first viewer was refused")
	}
	if a.start(pikachu, dummy) || a.start(-1, pikachu) {
		t.Fatal("a character the computer does not play was accepted")
	}
	if !a.start(pikachu, snorlax) {
		t.Fatal("an idle arena refused a match")
	}
	if a.start(chikorita, ash) || a.g.P[0].Kind != pikachu || a.g.P[1].Kind != snorlax {
		t.Fatalf("a second match was started over the first: %d %d", a.g.P[0].Kind, a.g.P[1].Kind)
	}
}

func TestArenaMatchEndsAndFallsIdle(t *testing.T) {
	a := newTestArena()
	a.add(newWatchClient())
	a.start(pikachu, snorlax)
	now := time.Now()
	for i := 0; a.overAt.IsZero(); i++ {
		if i > 30*60*10 {
			t.Fatal("the match never ended")
		}
		now = now.Add(time.Second / tickRate)
		a.step(now)
	}
	if a.winner < 0 {
		t.Fatalf("winner %d", a.winner)
	}
	if _, over := a.step(a.overAt.Add(resultHold / 2)); over {
		t.Fatal("the result went away at once")
	}
	if _, over := a.step(a.overAt.Add(resultHold + time.Second)); !over {
		t.Fatal("the result stayed up for good")
	}
}

func TestArenaTimeLimitGoesToTheOneWithMoreHP(t *testing.T) {
	a := newTestArena()
	a.add(newWatchClient())
	a.start(pikachu, pikachu)
	a.g.P[0].HP = a.g.maxHP(0) / 2
	a.started = time.Now().Add(-watchMaxFight - time.Second)
	a.step(time.Now())
	if a.overAt.IsZero() || a.winner != 1 {
		t.Fatalf("over %v winner %d, want slot 1", !a.overAt.IsZero(), a.winner)
	}
}

func TestArenaViewerLimitAndLastViewerStopsIt(t *testing.T) {
	a := newArena(DefaultConfig())
	cs := make([]*client, 0, maxWatchers)
	for i := 0; i < maxWatchers; i++ {
		c := newWatchClient()
		if !a.add(c) {
			t.Fatalf("viewer %d refused", i)
		}
		cs = append(cs, c)
	}
	if a.add(newWatchClient()) {
		t.Fatal("more than maxWatchers were let in")
	}
	a.mu.Lock()
	a.start(pikachu, snorlax)
	a.mu.Unlock()
	for _, c := range cs {
		a.remove(c)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		a.mu.Lock()
		stopped := !a.running && !a.on
		a.mu.Unlock()
		if stopped {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the arena kept running with nobody watching")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
