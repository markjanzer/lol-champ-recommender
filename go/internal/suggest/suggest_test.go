package suggest

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/lcu"
)

// Champions: 1 Ahri, 2 Zed, 3 Lux (mid); 54 Malphite (enemy/ally); 22 Ashe.
func testIndex() *draftstats.MatchupIndex {
	return draftstats.NewMatchupIndex(draftstats.Matchups{
		MinGames:  10,
		Champions: map[int32]string{1: "Ahri", 2: "Zed", 3: "Lux", 54: "Malphite", 22: "Ashe", 55: "Katarina"},
		Rows: []draftstats.MatchupRow{
			{ChampionID: 1, Role: "MIDDLE", Games: 1000, Wins: 500},
			{ChampionID: 2, Role: "MIDDLE", Games: 1000, Wins: 510},
			{ChampionID: 3, Role: "MIDDLE", Games: 1000, Wins: 490},
			{ChampionID: 55, Role: "MIDDLE", Games: 1000, Wins: 600}, // banned in the fixture
			{ChampionID: 54, Role: "TOP", Games: 2000, Wins: 1000},
			{ChampionID: 54, Role: "JUNGLE", Games: 100, Wins: 50},
			{ChampionID: 22, Role: "BOTTOM", Games: 1000, Wins: 500},
			{ChampionID: 9, Role: "MIDDLE", Games: 20, Wins: 20}, // under MinGames
		},
	})
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestRankBaseOnlyIsShrunkWinRate(t *testing.T) {
	ix := testIndex()
	got := Rank(ix, Input{Role: "MIDDLE"}, DefaultOptions)
	if len(got) != 4 {
		t.Fatalf("want 4 mid candidates (champion 9 is under MinGames), got %+v", got)
	}
	if got[0].ChampionID != 55 || got[1].ChampionID != 2 || got[3].ChampionID != 3 || got[0].Rank != 1 {
		t.Fatalf("order: %+v", got)
	}
	// (600 + 100*0.5) / (1000 + 100)
	if want := 650.0 / 1100; !approx(got[0].Base, want) || !approx(got[0].Score, want) {
		t.Errorf("Katarina base %v score %v, want %v", got[0].Base, got[0].Score, want)
	}
	if len(got[0].Reasons) != 0 {
		t.Errorf("no picks, no reasons: %+v", got[0].Reasons)
	}
}

func TestRankExcludes(t *testing.T) {
	got := Rank(testIndex(), Input{Role: "MIDDLE", Excluded: map[int32]bool{55: true, 2: true}}, DefaultOptions)
	for _, s := range got {
		if s.ChampionID == 55 || s.ChampionID == 2 {
			t.Errorf("excluded champion suggested: %+v", s)
		}
	}
	if len(got) != 2 {
		t.Errorf("want Ahri and Lux, got %+v", got)
	}
}

func TestRankNoRole(t *testing.T) {
	if got := Rank(testIndex(), Input{}, DefaultOptions); len(got) != 0 {
		t.Errorf("no role, no suggestions: %+v", got)
	}
	if got := Rank(nil, Input{Role: "MIDDLE"}, DefaultOptions); len(got) != 0 {
		t.Errorf("no data, no suggestions: %+v", got)
	}
}

func TestMatchupMovesScoreAndIsShrunk(t *testing.T) {
	f := testIndex().File
	// Lux (mid, 49%) beats Malphite 70/100 times; Malphite is a 50% champion.
	f.Rows[2].Vs = []draftstats.Pair{{54, 100, 70}}
	// Ahri has the same 70% but over only 10 games.
	f.Rows[0].Vs = []draftstats.Pair{{54, 10, 7}}
	ix := draftstats.NewMatchupIndex(f)
	opts := DefaultOptions

	got := Rank(ix, Input{Role: "MIDDLE", Enemies: []int32{54}, Excluded: map[int32]bool{55: true}}, opts)
	if got[0].ChampionID != 3 {
		t.Fatalf("Lux should move to the top against Malphite: %+v", got)
	}
	lux := got[0]
	base := (490 + 50.0) / 1100
	malph := (1050 + 50.0) / 2200 // all roles summed, shrunk
	expected := base + 0.5 - malph
	wantDelta := (70 - 100*expected) / (100 + opts.PairK)
	if len(lux.Reasons) != 1 || lux.Reasons[0].Kind != "vs" || lux.Reasons[0].Champion != "Malphite" {
		t.Fatalf("reasons: %+v", lux.Reasons)
	}
	if r := lux.Reasons[0]; !approx(r.Delta, wantDelta) || !approx(r.Expected, expected) || !approx(r.WinRate, 0.7) {
		t.Errorf("reason %+v, want delta %v expected %v", r, wantDelta, expected)
	}
	if !approx(lux.Score, base+wantDelta) {
		t.Errorf("score %v, want %v", lux.Score, base+wantDelta)
	}

	// Shrinkage: the same raw win rate over fewer games moves the score less.
	var ahri Suggestion
	for _, s := range got {
		if s.ChampionID == 1 {
			ahri = s
		}
	}
	if d := ahri.Score - ahri.Base; d <= 0 || d >= wantDelta/3 {
		t.Errorf("Ahri's 10-game matchup should move her a little: delta %v vs Lux %v", d, wantDelta)
	}
}

func TestDuoUsesAllyStrength(t *testing.T) {
	f := testIndex().File
	// Malphite is strong overall (60%); Zed wins 60% with him, which is only
	// what the two win rates predict, so no synergy.
	f.Rows[4].Wins, f.Rows[5].Wins = 1200, 60
	f.Rows[1].With = []draftstats.Pair{{54, 1000, 610}}
	ix := draftstats.NewMatchupIndex(f)
	got := Rank(ix, Input{Role: "MIDDLE", Allies: []int32{54}}, DefaultOptions)
	for _, s := range got {
		if s.ChampionID == 2 {
			if r := s.Reasons[0]; r.Kind != "with" || math.Abs(r.Delta) > 0.01 {
				t.Errorf("duo matching expectation should be ~0: %+v", r)
			}
		}
	}
}

func loadSession(t *testing.T) *lcu.Session {
	b, err := os.ReadFile("../draftview/testdata/session.json")
	if err != nil {
		t.Fatal(err)
	}
	var s lcu.Session
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func TestForSession(t *testing.T) {
	// Fixture: I'm cell 1, assigned middle, hovering Yasuo (157). Ally Malphite
	// (54) locked, ally Ashe (22) picking; enemy Malphite and 999 locked;
	// Katarina (55) banned.
	f := testIndex().File
	f.Champions[157] = "Yasuo"
	f.Rows = append(f.Rows, draftstats.MatchupRow{ChampionID: 157, Role: "MIDDLE", Games: 1000, Wins: 400})
	f.Rows[0].With = []draftstats.Pair{{22, 50, 40}}
	ix := draftstats.NewMatchupIndex(f)

	res := ForSession(loadSession(t), ix, nil, "", 2, DefaultOptions)
	if res.Role != "MIDDLE" || res.RoleSource != RoleAssigned || res.Mine != 157 {
		t.Fatalf("result: %+v", res)
	}
	// Top 2, plus my hover (Yasuo, last) appended.
	if len(res.Suggestions) != 3 || res.Suggestions[2].ChampionID != 157 || res.Suggestions[2].Rank != 4 {
		t.Fatalf("suggestions: %+v", res.Suggestions)
	}
	if res.Suggestions[0].ChampionID != 1 || res.Suggestions[0].Reasons[0].Champion != "Ashe" {
		t.Errorf("Ahri should lead on her Ashe duo: %+v", res.Suggestions[0])
	}
	for _, s := range res.Suggestions {
		if s.ChampionID == 55 {
			t.Errorf("banned Katarina suggested")
		}
	}

	// Choosing a role on the page overrides the assigned one; picked
	// champions are excluded there too.
	res = ForSession(loadSession(t), ix, nil, "TOP", 10, DefaultOptions)
	if res.Role != "TOP" || res.RoleSource != RoleChosen || len(res.Suggestions) != 0 {
		t.Errorf("Malphite is picked, so no top candidates: %+v", res)
	}

	// No assigned role: infer it from the hover (and the rest of the team).
	s := loadSession(t)
	s.MyTeam[1].AssignedPosition = ""
	res = ForSession(s, ix, nil, "", 10, DefaultOptions)
	if res.Role != "MIDDLE" || res.RoleSource != RoleHover {
		t.Errorf("hover role: %+v", res)
	}

	// No data: no role guess and no suggestions, but no crash.
	res = ForSession(s, nil, nil, "", 10, DefaultOptions)
	if res.Role != "" || len(res.Suggestions) != 0 {
		t.Errorf("without data: %+v", res)
	}
}

func TestRankBuildLiftsChampion(t *testing.T) {
	ix := testIndex()
	// Lux is last on base rate, but her best first item is 6 points better
	// than her average; a worse item and a negative one must not be used.
	builds := func(champion int32, role string) []draftstats.Item {
		if champion == 3 && role == "MIDDLE" {
			return []draftstats.Item{
				{ItemID: 10, Name: "Luden's Echo", Delta: -0.02},
				{ItemID: 11, Name: "Blackfire Torch", Delta: 0.06},
				{ItemID: 12, Name: "Malignance", Delta: 0.01},
			}
		}
		return nil
	}
	got := Rank(ix, Input{Role: "MIDDLE", Builds: builds}, DefaultOptions)
	var lux, ahri Suggestion
	for _, s := range got {
		switch s.ChampionID {
		case 3:
			lux = s
		case 1:
			ahri = s
		}
	}
	if lux.Build == nil || lux.Build.Name != "Blackfire Torch" || !approx(lux.Score, lux.Base+0.06) {
		t.Fatalf("Lux should get Blackfire Torch's delta: %+v", lux)
	}
	if lux.Score <= ahri.Score || ahri.Build != nil {
		t.Errorf("build should lift Lux above Ahri: lux %v ahri %v", lux.Score, ahri.Score)
	}
}

func TestRankBuildOnlyWhenPositive(t *testing.T) {
	builds := func(int32, string) []draftstats.Item {
		return []draftstats.Item{{ItemID: 10, Name: "Bad", Delta: -0.01}}
	}
	for _, s := range Rank(testIndex(), Input{Role: "MIDDLE", Builds: builds}, DefaultOptions) {
		if s.Build != nil || !approx(s.Score, s.Base) {
			t.Errorf("no item beats average, so no build and no change: %+v", s)
		}
	}
}
