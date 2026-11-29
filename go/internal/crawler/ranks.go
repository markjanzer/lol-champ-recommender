package crawler

import (
	"encoding/json"
	"fmt"

	"lol-champ-recommender/db"
)

type leagueEntry struct {
	QueueType    string `json:"queueType"`
	Tier         string `json:"tier"`
	Rank         string `json:"rank"`
	LeaguePoints int    `json:"leaguePoints"`
}

// rankParams turns league-v4 entries into a player_ranks row. Unranked queues
// get empty tier/division and 0 LP.
func rankParams(puuid string, entries []leagueEntry) db.CreatePlayerRankParams {
	p := db.CreatePlayerRankParams{Puuid: puuid}
	for _, e := range entries {
		switch e.QueueType {
		case "RANKED_SOLO_5x5":
			p.SoloTier, p.SoloDivision, p.SoloLp = e.Tier, divisionFor(e.Tier, e.Rank), int32(e.LeaguePoints)
		case "RANKED_FLEX_SR":
			p.FlexTier, p.FlexDivision, p.FlexLp = e.Tier, divisionFor(e.Tier, e.Rank), int32(e.LeaguePoints)
		}
	}
	return p
}

// Master and above have no divisions; Riot reports them as "I".
func divisionFor(tier, rank string) string {
	switch tier {
	case "MASTER", "GRANDMASTER", "CHALLENGER":
		return ""
	}
	return rank
}

// recordRank looks up a player's current rank on the platform host. This uses
// the platform's own rate limit, not the regional match budget.
func (c *Crawler) recordRank(puuid string) error {
	if c.PlatformClient == nil {
		return nil
	}
	body, err := c.PlatformClient.LeagueEntriesByPUUID(puuid)
	if err != nil {
		return fmt.Errorf("error fetching rank: %w", err)
	}
	var entries []leagueEntry
	if err := json.Unmarshal(body, &entries); err != nil {
		return fmt.Errorf("error unmarshalling rank: %w", err)
	}
	return c.Queries.CreatePlayerRank(c.Ctx, rankParams(puuid, entries))
}
