package tierlist

import (
	"strings"

	"lol-champ-recommender/db"
)

// RankShare is the share of a patch's matches found through players of a tier.
type RankShare struct {
	Tier    string
	Matches int64
	Share   float64
}

var tierOrder = []string{"IRON", "BRONZE", "SILVER", "GOLD", "PLATINUM", "EMERALD", "DIAMOND", "MASTER", "GRANDMASTER", "CHALLENGER", "", "UNKNOWN"}

// RankShares orders MatchRankDistribution rows low to high and labels them.
// Matches with no rank lookup (before ranks were recorded) are left out of the
// shares, so the line describes the ranked sample.
func RankShares(rows []db.MatchRankDistributionRow) []RankShare {
	counts := make(map[string]int64)
	var total int64
	for _, r := range rows {
		if r.Tier == "UNKNOWN" {
			continue
		}
		counts[r.Tier] += r.Matches
		total += r.Matches
	}
	var out []RankShare
	for _, tier := range tierOrder {
		n := counts[tier]
		if n == 0 {
			continue
		}
		label := "Unranked"
		if tier != "" {
			label = strings.ToUpper(tier[:1]) + strings.ToLower(tier[1:])
		}
		out = append(out, RankShare{Tier: label, Matches: n, Share: float64(n) / float64(total)})
	}
	return out
}
