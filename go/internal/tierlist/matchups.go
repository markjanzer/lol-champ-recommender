package tierlist

import (
	"fmt"
	"sort"
	"time"

	"lol-champ-recommender/db"
	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/version"
)

// PoolPatches returns patch and up to n-1 older patches that have data in
// versions (full game versions, e.g. "16.22.723.4"), newest first. Patches
// with data are used rather than patch-1 because the crawl also picks up a
// few old games, and patch numbers wrap at the start of a season.
func PoolPatches(versions []string, patch string, n int) ([]string, error) {
	cur, err := version.Parse(patch + ".0.0")
	if err != nil {
		return nil, err
	}
	seen := map[[2]int]bool{}
	var older []version.GameVersion
	for _, s := range versions {
		v, err := version.Parse(s)
		if err != nil {
			continue
		}
		v.Build, v.Revision = 0, 0
		mm := [2]int{v.Major, v.Minor}
		if seen[mm] || !cur.IsNewerThan(v) {
			continue
		}
		seen[mm] = true
		older = append(older, v)
	}
	sort.Slice(older, func(i, j int) bool { return older[i].IsNewerThan(older[j]) })
	out := []string{patch}
	for _, v := range older {
		if len(out) >= n {
			break
		}
		out = append(out, fmt.Sprintf("%d.%d", v.Major, v.Minor))
	}
	return out, nil
}

// LikePatterns turns patches into LIKE patterns for the pooled queries.
func LikePatterns(patches []string) []string {
	out := make([]string, len(patches))
	for i, p := range patches {
		out[i] = p + ".%"
	}
	return out
}

// DraftMatchups builds the draft helper's matchup/duo file. The pair rows are
// expected to be filtered to minGames already (the queries do it).
func DraftMatchups(
	patches []string,
	roleStats []db.PooledChampionRoleStatsRow,
	vs []db.MatchupStatsRow,
	with []db.DuoStatsRow,
	champions map[int32]string,
	minGames int64,
	now time.Time,
) draftstats.Matchups {
	f := draftstats.Matchups{
		Patches: patches, GeneratedAt: now.UTC(), MinGames: minGames,
		Champions: champions, Rows: []draftstats.MatchupRow{},
	}
	index := map[key]int{}
	var playerGames int64
	for _, s := range roleStats {
		index[key{s.ChampionID, s.TeamPosition}] = len(f.Rows)
		f.Rows = append(f.Rows, draftstats.MatchupRow{
			ChampionID: s.ChampionID, Role: s.TeamPosition, Games: s.Games, Wins: s.Wins,
		})
		playerGames += s.Games
	}
	f.Matches = playerGames / 10
	for _, s := range vs {
		if i, ok := index[key{s.ChampionID, s.TeamPosition}]; ok {
			f.Rows[i].Vs = append(f.Rows[i].Vs, draftstats.Pair{int64(s.OtherChampionID), s.Games, s.Wins})
		}
	}
	for _, s := range with {
		if i, ok := index[key{s.ChampionID, s.TeamPosition}]; ok {
			f.Rows[i].With = append(f.Rows[i].With, draftstats.Pair{int64(s.OtherChampionID), s.Games, s.Wins})
		}
	}
	// Stable order so the file only changes when the data does.
	sort.Slice(f.Rows, func(i, j int) bool {
		a, b := f.Rows[i], f.Rows[j]
		if a.ChampionID != b.ChampionID {
			return a.ChampionID < b.ChampionID
		}
		return a.Role < b.Role
	})
	for i := range f.Rows {
		sortPairs(f.Rows[i].Vs)
		sortPairs(f.Rows[i].With)
	}
	return f
}

func sortPairs(ps []draftstats.Pair) {
	sort.Slice(ps, func(i, j int) bool { return ps[i][0] < ps[j][0] })
}
