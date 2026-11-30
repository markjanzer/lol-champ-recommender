package tierlist

import (
	"testing"
	"time"
)

func TestDraftStats(t *testing.T) {
	r := Report{
		Patch: "16.23", MinGames: 30, K: 100, Matches: 1000,
		ChampRoles: []ChampRoleRow{
			{ChampionID: 54, Role: "JUNGLE", Stat: Stat{Games: 300, Adjusted: 0.49}},
		},
		Items: []ItemRow{
			{ChampionID: 54, Role: "JUNGLE", ItemID: 1, Item: "Malignance", Stat: Stat{Games: 200, Adjusted: 0.47}},
			{ChampionID: 54, Role: "JUNGLE", ItemID: 2, Item: "Dusk and Dawn", Stat: Stat{Games: 80, Adjusted: 0.53}},
			{ChampionID: 54, Role: "TOP", ItemID: 3, Item: "Sunfire Aegis", Stat: Stat{Games: 80, Adjusted: 0.5}},
		},
	}
	f := DraftStats(r, map[int32]string{54: "Malphite"}, time.Unix(0, 0))
	if f.Patch != "16.23" || f.Champions[54] != "Malphite" || len(f.ChampRoles) != 1 {
		t.Fatalf("got %+v", f)
	}
	items := f.ChampRoles[0].Items
	if len(items) != 2 || items[0].Name != "Dusk and Dawn" || items[1].Name != "Malignance" {
		t.Fatalf("items should be best first and exclude other roles: %+v", items)
	}
}
