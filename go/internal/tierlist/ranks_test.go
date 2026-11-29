package tierlist

import (
	"testing"

	"lol-champ-recommender/db"
)

func TestRankShares(t *testing.T) {
	got := RankShares([]db.MatchRankDistributionRow{
		{Tier: "GOLD", Matches: 30}, {Tier: "UNKNOWN", Matches: 500},
		{Tier: "SILVER", Matches: 60}, {Tier: "", Matches: 10},
	})
	want := []string{"Silver", "Gold", "Unranked"}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Tier != w {
			t.Errorf("[%d] = %s, want %s", i, got[i].Tier, w)
		}
	}
	if got[0].Share != 0.6 {
		t.Errorf("silver share = %v, want 0.6 (UNKNOWN excluded)", got[0].Share)
	}
}
