package roles

import (
	"math"
	"testing"

	"lol-champ-recommender/internal/lcu"
)

// Malphite: mostly top, some jungle. Garen: top only. Ashe: bottom, some
// support. Lulu: support only. 999 has no data.
var testGames = map[int32]map[string]int64{
	54:  {"TOP": 700, "JUNGLE": 200, "MIDDLE": 50, "UTILITY": 50},
	86:  {"TOP": 990, "MIDDLE": 10},
	22:  {"BOTTOM": 800, "UTILITY": 200},
	117: {"UTILITY": 1000},
}

func games(c int32, r string) int64 { return testGames[c][r] }

func TestPredictAlone(t *testing.T) {
	g := Predict([]int32{54}, All, games)
	if len(g) != 1 || g[0].Role != "TOP" || math.Abs(g[0].Prob-701.0/1005) > 1e-9 {
		t.Errorf("one champion gets its most-played role at its play rate: %+v", g)
	}
}

func TestPredictJoint(t *testing.T) {
	// Each alone would be top. Together, Garen needs top more.
	g := Predict([]int32{54, 86}, All, games)
	if g[0].Role != "JUNGLE" || g[1].Role != "TOP" {
		t.Fatalf("Malphite should move to jungle for Garen: %+v", g)
	}
	if g[0].Prob < 0.5 || g[1].Prob < 0.9 {
		t.Errorf("probabilities: %+v", g)
	}
	// The other four roles, most likely first, summing to the rest.
	sum := g[0].Prob
	for i, a := range g[0].Others {
		sum += a.Prob
		if a.Role == g[0].Role || (i > 0 && a.Prob > g[0].Others[i-1].Prob) {
			t.Errorf("others: %+v", g[0].Others)
		}
	}
	if len(g[0].Others) != 4 || math.Abs(sum-1) > 1e-9 {
		t.Errorf("others should cover the rest: %+v (sum %v)", g[0].Others, sum)
	}

	// A full team never shares a role, including the champion with no data.
	g = Predict([]int32{54, 86, 22, 117, 999}, All, games)
	want := []string{"JUNGLE", "TOP", "BOTTOM", "UTILITY", "MIDDLE"}
	for i, w := range want {
		if g[i].Role != w || g[i].Prob <= 0 || g[i].Prob > 1 {
			t.Errorf("champion %d: got %+v, want %s", i, g[i], w)
		}
	}
}

func TestPredictOffRoleIsPossible(t *testing.T) {
	// Two support-only champions: one has to go somewhere we've never seen.
	g := Predict([]int32{117, 117}, []string{"UTILITY", "TOP"}, games)
	if len(g) != 2 || g[0].Role == g[1].Role || math.Abs(g[0].Prob-0.5) > 1e-9 {
		t.Errorf("zero-game roles must still be assignable: %+v", g)
	}
	if Predict([]int32{54, 86}, []string{"TOP"}, games) != nil || Predict(nil, All, games) != nil {
		t.Error("more champions than open roles, or none, should give nil")
	}
}

func TestForTeam(t *testing.T) {
	team := []lcu.Member{
		{CellID: 0, ChampionID: 86, AssignedPosition: "top"}, // assigned: not guessed, takes top
		{CellID: 1, ChampionID: 54},                          // top is taken
		{CellID: 2, ChampionPickIntent: 22},                  // a hover counts
		{CellID: 3},                                          // nothing yet
	}
	g := ForTeam(team, games)
	if len(g) != 2 || g[1].Role != "JUNGLE" || g[2].Role != "BOTTOM" {
		t.Errorf("ForTeam: %+v", g)
	}
}
