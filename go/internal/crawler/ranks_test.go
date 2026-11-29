package crawler

import "testing"

func TestRankParams(t *testing.T) {
	p := rankParams("x", []leagueEntry{
		{QueueType: "RANKED_FLEX_SR", Tier: "MASTER", Rank: "I", LeaguePoints: 120},
		{QueueType: "RANKED_SOLO_5x5", Tier: "SILVER", Rank: "II", LeaguePoints: 21},
		{QueueType: "CHERRY", Tier: "GOLD", Rank: "I"},
	})
	if p.SoloTier != "SILVER" || p.SoloDivision != "II" || p.SoloLp != 21 {
		t.Errorf("solo = %s %s %d", p.SoloTier, p.SoloDivision, p.SoloLp)
	}
	if p.FlexTier != "MASTER" || p.FlexDivision != "" || p.FlexLp != 120 {
		t.Errorf("flex = %s %q %d", p.FlexTier, p.FlexDivision, p.FlexLp)
	}

	if u := rankParams("y", nil); u.SoloTier != "" || u.FlexTier != "" {
		t.Errorf("unranked = %+v", u)
	}
}
