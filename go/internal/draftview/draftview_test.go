package draftview

import (
	"encoding/json"
	"os"
	"testing"

	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/lcu"
)

func testStats() *draftstats.Index {
	return draftstats.NewIndex(draftstats.File{
		Patch:     "16.23",
		Champions: map[int32]string{54: "Malphite", 157: "Yasuo", 22: "Ashe"},
		ChampRoles: []draftstats.ChampRole{
			{ChampionID: 54, Role: "TOP", Games: 900, Adjusted: 0.51},
			{ChampionID: 54, Role: "JUNGLE", Games: 300, Adjusted: 0.49,
				Items: []draftstats.Item{{ItemID: 3, Name: "Dusk and Dawn", Adjusted: 0.54}}},
			{ChampionID: 157, Role: "MIDDLE", Games: 500, Adjusted: 0.50},
			// Ashe only has support data; she's assigned bottom below.
			{ChampionID: 22, Role: "UTILITY", Games: 400, Adjusted: 0.52},
		},
	})
}

func loadSession(t *testing.T) *lcu.Session {
	b, err := os.ReadFile("testdata/session.json")
	if err != nil {
		t.Fatal(err)
	}
	var s lcu.Session
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func TestBuild(t *testing.T) {
	v := Build(loadSession(t), testStats(), nil)
	if v.Phase != "BAN_PICK" || len(v.MyTeam) != 5 || len(v.TheirTeam) != 5 {
		t.Fatalf("unexpected view shape: %+v", v)
	}

	mal := v.MyTeam[0]
	if mal.State != Locked || mal.Champion != "Malphite" || mal.Role != "JUNGLE" || mal.RoleGuessed {
		t.Errorf("ally Malphite: %+v", mal)
	}
	if mal.Stats == nil || mal.Stats.Items[0].Name != "Dusk and Dawn" {
		t.Errorf("ally Malphite should get jungle stats with items: %+v", mal.Stats)
	}

	me := v.MyTeam[1]
	if !me.IsMe || me.State != Hovering || me.ChampionID != 157 || me.Stats == nil {
		t.Errorf("me hovering Yasuo: %+v", me)
	}

	ashe := v.MyTeam[2]
	if ashe.State != Picking || ashe.Stats != nil || ashe.Role != "BOTTOM" {
		t.Errorf("Ashe assigned bottom has no bottom data, should not borrow support stats: %+v", ashe)
	}

	if e := v.MyTeam[3]; e.State != Empty || e.Role != "UTILITY" || e.Stats != nil {
		t.Errorf("empty slot: %+v", e)
	}

	enemyMal := v.TheirTeam[0]
	if enemyMal.State != Locked || enemyMal.Role != "TOP" || !enemyMal.RoleGuessed {
		t.Errorf("enemy Malphite should guess most-played role TOP: %+v", enemyMal)
	}

	unknown := v.TheirTeam[1]
	if unknown.State != Locked || unknown.Stats != nil || unknown.Champion != "" {
		t.Errorf("champion missing from stats: %+v", unknown)
	}
}

func TestBuildInfersRolesJointly(t *testing.T) {
	// Garen only plays top, so enemy Malphite (mostly top) is moved to
	// jungle, and gets jungle stats.
	matchups := draftstats.NewMatchupIndex(draftstats.Matchups{Rows: []draftstats.MatchupRow{
		{ChampionID: 54, Role: "TOP", Games: 900},
		{ChampionID: 54, Role: "JUNGLE", Games: 300},
		{ChampionID: 86, Role: "TOP", Games: 1000},
	}})
	s := loadSession(t)
	s.TheirTeam[1].ChampionID = 86
	v := Build(s, testStats(), matchups)

	mal, garen := v.TheirTeam[0], v.TheirTeam[1]
	if mal.Role != "JUNGLE" || !mal.RoleGuessed || mal.RoleProb < 0.5 || mal.Stats == nil || mal.Stats.Role != "JUNGLE" {
		t.Errorf("enemy Malphite: %+v", mal)
	}
	// Both are sure guesses (over SureRole), so no other roles are listed.
	if len(mal.RoleAlts) != 0 || len(garen.RoleAlts) != 0 {
		t.Errorf("sure guesses list no other roles: Malphite %+v, Garen %+v", mal.RoleAlts, garen.RoleAlts)
	}
	// Garen has no stats row: the inferred role still shows, with no stats.
	if garen.Role != "TOP" || !garen.RoleGuessed || garen.RoleProb < 0.9 || garen.Stats != nil {
		t.Errorf("enemy Garen: %+v", garen)
	}
	// Assigned allies are untouched.
	if a := v.MyTeam[0]; a.Role != "JUNGLE" || a.RoleGuessed || a.RoleProb != 0 {
		t.Errorf("assigned ally: %+v", a)
	}

	// Blind pick: allies with no position are inferred the same way.
	for i := range s.MyTeam {
		s.MyTeam[i].AssignedPosition = ""
	}
	v = Build(s, testStats(), matchups)
	if a := v.MyTeam[0]; a.Role != "TOP" || !a.RoleGuessed || a.RoleProb == 0 {
		t.Errorf("blind pick ally Malphite: %+v", a)
	} else if a.RoleProb >= SureRole || len(a.RoleAlts) == 0 || len(a.RoleAlts) > MaxRoleAlts || a.RoleAlts[0].Role != "JUNGLE" {
		// Top about 3 in 4: an unsure guess lists the next roles.
		t.Errorf("unsure guess should list other roles, jungle first: %+v", a)
	}
}

func TestBuildWithoutStats(t *testing.T) {
	v := Build(loadSession(t), nil, nil)
	if p := v.MyTeam[0]; p.State != Locked || p.ChampionID != 54 || p.Stats != nil {
		t.Errorf("without stats we still show the pick: %+v", p)
	}
}

func TestRole(t *testing.T) {
	for in, want := range map[string]string{"top": "TOP", "jungle": "JUNGLE", "middle": "MIDDLE", "bottom": "BOTTOM", "utility": "UTILITY", "": "", "fill": ""} {
		if got := Role(in); got != want {
			t.Errorf("Role(%q) = %q, want %q", in, got, want)
		}
	}
}
