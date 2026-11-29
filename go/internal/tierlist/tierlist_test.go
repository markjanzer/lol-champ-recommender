package tierlist

import (
	"fmt"
	"math"
	"testing"

	"lol-champ-recommender/db"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func name(id int32) string { return fmt.Sprintf("n%d", id) }

func TestBuild(t *testing.T) {
	roleStats := []db.ChampionRoleStatsRow{
		{ChampionID: 54, TeamPosition: "JUNGLE", Games: 400, Wins: 192}, // 48%
		{ChampionID: 54, TeamPosition: "TOP", Games: 50, Wins: 30},      // below MinGames
		{ChampionID: 1, TeamPosition: "MIDDLE", Games: 200, Wins: 110},  // 55%
	}
	itemStats := []db.FirstItemStatsRow{
		{ChampionID: 54, TeamPosition: "JUNGLE", FirstItemID: 3118, Games: 250, Wins: 110, AvgTimeMs: 600000}, // 44%
		{ChampionID: 54, TeamPosition: "JUNGLE", FirstItemID: 2510, Games: 120, Wins: 66, AvgTimeMs: 660000},  // 55%
		{ChampionID: 54, TeamPosition: "JUNGLE", FirstItemID: 3068, Games: 30, Wins: 20},                      // below MinGames
		{ChampionID: 1, TeamPosition: "MIDDLE", FirstItemID: 6655, Games: 190, Wins: 105},                     // only item: no gap
	}
	r := Build("16.23", roleStats, itemStats, name, name, Options{MinGames: 100, K: 100})

	if r.Matches != 65 {
		t.Errorf("Matches = %d, want 65", r.Matches)
	}
	if len(r.ChampRoles) != 2 {
		t.Fatalf("ChampRoles = %d rows, want 2 (TOP is below MinGames)", len(r.ChampRoles))
	}
	// 55% mid with 200 games: (110+50)/300 = .5333 beats (192+50)/500 = .484
	if r.ChampRoles[0].ChampionID != 1 || !near(r.ChampRoles[0].Adjusted, 160.0/300) {
		t.Errorf("top champ/role = %+v", r.ChampRoles[0])
	}

	if len(r.Items) != 3 {
		t.Fatalf("Items = %d rows, want 3", len(r.Items))
	}
	var dusk ItemRow
	for _, it := range r.Items {
		if it.ItemID == 2510 {
			dusk = it
		}
	}
	// Prior is the 48% champion/role baseline: (66 + 100*.48) / 220
	if !near(dusk.Adjusted, (66+48.0)/220) || !near(dusk.Delta, dusk.Adjusted-0.48) {
		t.Errorf("dusk adjusted=%v delta=%v", dusk.Adjusted, dusk.Delta)
	}
	// Pick rate counts the below-threshold item in the denominator: 120 / 400
	if !near(dusk.PickRate, 0.3) || !near(dusk.AvgTimeMin, 11) {
		t.Errorf("dusk pick=%v time=%v", dusk.PickRate, dusk.AvgTimeMin)
	}

	if len(r.Gaps) != 1 {
		t.Fatalf("Gaps = %d, want 1 (mid has only one qualifying item)", len(r.Gaps))
	}
	g := r.Gaps[0]
	if g.Best.ItemID != 2510 || g.Worst.ItemID != 3118 || g.Items != 2 || !near(g.Gap, g.Best.Adjusted-g.Worst.Adjusted) {
		t.Errorf("gap = %+v", g)
	}
}

func TestWilson(t *testing.T) {
	lo, hi := wilson(50, 100)
	if !(lo > 0.40 && lo < 0.41 && hi > 0.59 && hi < 0.60) {
		t.Errorf("wilson(50,100) = %v, %v", lo, hi)
	}
	if lo, hi := wilson(0, 0); lo != 0 || hi != 1 {
		t.Errorf("wilson(0,0) = %v, %v", lo, hi)
	}
}
