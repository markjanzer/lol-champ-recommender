package tierlist

import (
	"sort"
	"time"

	"lol-champ-recommender/internal/draftstats"
)

// DraftStats converts a report into the draft helper's JSON shape.
func DraftStats(r Report, champions map[int32]string, now time.Time) draftstats.File {
	f := draftstats.File{
		Patch: r.PatchLabel(), Patches: r.Patches, GeneratedAt: now.UTC(), MinGames: r.MinGames, K: r.K, Matches: r.Matches,
		Champions: champions, ChampRoles: []draftstats.ChampRole{},
	}
	index := map[key]int{}
	for _, cr := range r.ChampRoles {
		index[key{cr.ChampionID, cr.Role}] = len(f.ChampRoles)
		f.ChampRoles = append(f.ChampRoles, draftstats.ChampRole{
			ChampionID: cr.ChampionID, Role: cr.Role,
			Games: cr.Games, WinRate: cr.WinRate, Adjusted: cr.Adjusted,
			Items: []draftstats.Item{},
		})
	}
	for _, it := range r.Items {
		i, ok := index[key{it.ChampionID, it.Role}]
		if !ok {
			continue // champion/role itself is under MinGames
		}
		f.ChampRoles[i].Items = append(f.ChampRoles[i].Items, draftstats.Item{
			ItemID: it.ItemID, Name: it.Item, Games: it.Games,
			WinRate: it.WinRate, Adjusted: it.Adjusted, Delta: it.Delta, PickRate: it.PickRate,
		})
	}
	for i := range f.ChampRoles {
		items := f.ChampRoles[i].Items
		sort.Slice(items, func(a, b int) bool { return items[a].Adjusted > items[b].Adjusted })
	}
	return f
}
