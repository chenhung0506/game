package main

import (
	"encoding/json"
	"testing"
	"time"
)

func countdownOf(t *testing.T, msg []byte) float64 {
	t.Helper()
	var m struct {
		CN float64 `json:"cn"`
	}
	if err := json.Unmarshal(msg, &m); err != nil {
		t.Fatal(err)
	}
	return m.CN
}

func TestCountdownHoldsEveryoneStillThenTheMatchRuns(t *testing.T) {
	r := teamRoom()
	r.g.cfg.CountdownSeconds = 3
	r.choose(0, pichu)
	r.choose(1, snorlax)
	now := time.Now()
	x := r.g.P[0].X
	r.g.P[0].In = Input{DX: 1}
	var left float64
	for i := range 3 * tickRate {
		left = countdownOf(t, r.step(now))
		if r.g.P[0].X != x {
			t.Fatalf("tick %d: moved during the countdown", i)
		}
	}
	if left != 0 {
		t.Fatalf("countdown left %v after 3 s", left)
	}
	r.step(now)
	if r.g.P[0].X == x {
		t.Fatal("did not move once the countdown was over")
	}

	// the automatic rematch counts down again
	knockOut(r, 1, now)
	r.step(now.Add(resultHold + time.Second))
	if r.wait != 3*tickRate {
		t.Fatalf("rematch wait = %d ticks", r.wait)
	}
}

func TestNoCountdownInTheDummyRoom(t *testing.T) {
	r := teamRoom()
	r.g.cfg.CountdownSeconds = 3
	r.dummy = true
	r.pick = [2]int{pichu, dummy}
	r.startIfReady()
	if r.wait != 0 {
		t.Fatalf("practice should start at once, wait = %d", r.wait)
	}
}

func TestShippedConfigCountsDownThreeSeconds(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.countdownTicks(); got != 3*tickRate {
		t.Fatalf("countdown = %d ticks", got)
	}
}
