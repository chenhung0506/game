package main

import "testing"

func TestEaseCutsTheDamageThePlayerDeals(t *testing.T) {
	g := NewGameFor(DefaultConfig(), modeWeb)
	g.Ease[0] = 30
	for _, c := range []struct{ victim, dmg, want int }{
		{1, 20, 14}, // dealt by the eased player
		{0, 20, 20}, // dealt to it: unchanged
		{1, 1, 1},   // a hit still hurts
		{1, 0, 0},
	} {
		p := &g.P[c.victim]
		p.HP = 100
		g.hit(p, c.dmg)
		if got := 100 - p.HP; got != c.want {
			t.Errorf("hit %d on slot %d took %d, want %d", c.dmg, c.victim, got, c.want)
		}
	}
}
