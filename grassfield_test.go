package main

import "testing"

// The grass map: a cross of water, four fields of grass, no lava or rock, on every court and size of game.
func TestGrassMap(t *testing.T) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{modeWeb, modeMobile} {
		for _, n := range []int{2, 4, 6} {
			g := NewTeamGame(cfg, mode, n)
			g.setScene(sceneGrass)
			g.Reset()
			tr := g.Terrain
			if !tr.Box || len(tr.Grass) != 4 || len(tr.Water) != 2 || len(tr.Lava) != 0 || len(g.Balls) != 0 {
				t.Fatalf("%s %d: %+v, %d balls", mode, n, tr, len(g.Balls))
			}
			for _, w := range tr.Water {
				for _, f := range tr.Grass {
					if w.overlaps(f) {
						t.Fatalf("%s %d: grass %v over water %v", mode, n, f, w)
					}
				}
			}
			for i := range g.P { // everybody starts dry, hidden from the other side
				g.P[i].Z = 0
				if tr.wet(g.P[i].X, g.P[i].Y) || g.grassAt(g.P[i].X, g.P[i].Y) < 0 {
					t.Fatalf("%s %d: slot %d starts at %v,%v", mode, n, i, g.P[i].X, g.P[i].Y)
				}
			}
			g.hideInGrass()
			if !g.P[0].Unseen || !g.P[1].Unseen {
				t.Fatalf("%s %d: the sides can see each other at the start", mode, n)
			}
			g.setScene("normal")
			g.Reset()
			if g.Terrain != nil && g.Terrain.Box {
				t.Fatal("the usual ground did not come back")
			}
		}
	}
}

// A computer that reaches the spot where it last saw a hidden foe goes on to look in the fields.
func TestBotSearchesTheGrass(t *testing.T) {
	g := NewGame(DefaultConfig())
	g.setScene(sceneGrass)
	g.Reset()
	g.P[0].Z, g.P[1].Z = 0, 0
	g.hideInGrass()
	b := newBot(g.P[1].Kind, 1)
	g.P[1].X, g.P[1].Y = g.P[0].SeenX, g.P[0].SeenY
	g.P[0].X, g.P[0].Y = 10, g.court.Width-10 // the foe has slipped away
	g.hideInGrass()
	seen, _ := g.viewFor(1)
	b.search(g, 1, seen)
	if b.searched != 1 || (seen[0].X == g.P[0].SeenX && seen[0].Y == g.P[0].SeenY) {
		t.Fatalf("searched %d, looking at %v,%v", b.searched, seen[0].X, seen[0].Y)
	}
}
