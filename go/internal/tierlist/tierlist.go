// Package tierlist builds the build-split tier list: win rates by champion and
// role, split by first completed item, and the biggest gaps between builds.
package tierlist

import (
	"math"
	"sort"

	"lol-champ-recommender/db"
)

// Roles in display order (Riot teamPosition values).
var Roles = []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}

type Options struct {
	// MinGames is the minimum games for a row to be shown.
	MinGames int64
	// K is the prior strength for adjusted win rate, in games. Larger values
	// pull small samples harder toward the prior.
	K float64
}

// Stat is a win/loss sample with its derived numbers.
type Stat struct {
	Games    int64
	Wins     int64
	WinRate  float64
	CILow    float64 // 95% Wilson interval
	CIHigh   float64
	Adjusted float64 // (wins + K*prior) / (games + K)
}

type ChampRoleRow struct {
	ChampionID int32
	Champion   string
	Role       string
	Stat
}

type ItemRow struct {
	ChampionID int32
	Champion   string
	Role       string
	ItemID     int32
	Item       string
	Stat
	Baseline   float64 // champion/role raw win rate
	Delta      float64 // Adjusted - Baseline
	PickRate   float64 // share of this champion/role's games with this first item
	AvgTimeMin float64 // average first-item completion time, minutes
}

type Gap struct {
	ChampionID int32
	Champion   string
	Role       string
	Baseline   float64
	Best       ItemRow
	Worst      ItemRow
	Gap        float64 // Best.Adjusted - Worst.Adjusted
	Items      int     // number of qualifying first items
}

type Report struct {
	Patch string
	// Patches the stats cover, newest first, filled in by the caller. More
	// than one right after a patch (see ReadoutPatches). Empty means Patch.
	Patches []string
	// Why older patches are included, for the page header. Empty if not.
	PoolNote   string
	MinGames   int64
	K          float64
	Matches    int64 // approximate: player-games / 10
	ChampRoles []ChampRoleRow
	Items      []ItemRow
	Gaps       []Gap
	Ranks      []RankShare // filled in by the caller; see RankShares
}

type key struct {
	champion int32
	role     string
}

func newStat(games, wins int64, prior, k float64) Stat {
	s := Stat{Games: games, Wins: wins}
	if games > 0 {
		s.WinRate = float64(wins) / float64(games)
	}
	s.CILow, s.CIHigh = wilson(wins, games)
	s.Adjusted = (float64(wins) + k*prior) / (float64(games) + k)
	return s
}

// wilson returns the 95% Wilson score interval for wins/games.
func wilson(wins, games int64) (float64, float64) {
	if games == 0 {
		return 0, 1
	}
	const z = 1.96
	n := float64(games)
	p := float64(wins) / n
	denom := 1 + z*z/n
	center := (p + z*z/(2*n)) / denom
	half := z * math.Sqrt(p*(1-p)/n+z*z/(4*n*n)) / denom
	return math.Max(0, center-half), math.Min(1, center+half)
}

// Build computes the report. champName and itemName resolve display names.
func Build(
	patch string,
	roleStats []db.ChampionRoleStatsRow,
	itemStats []db.FirstItemStatsRow,
	champName func(int32) string,
	itemName func(int32) string,
	opts Options,
) Report {
	r := Report{Patch: patch, MinGames: opts.MinGames, K: opts.K}

	// Baselines use every champion/role, including ones below MinGames,
	// so item rows always have something to compare against.
	baseline := make(map[key]float64)
	var playerGames int64
	for _, s := range roleStats {
		k := key{s.ChampionID, s.TeamPosition}
		stat := newStat(s.Games, s.Wins, 0.5, opts.K)
		baseline[k] = stat.WinRate
		playerGames += s.Games
		if s.Games < opts.MinGames {
			continue
		}
		r.ChampRoles = append(r.ChampRoles, ChampRoleRow{
			ChampionID: s.ChampionID, Champion: champName(s.ChampionID), Role: s.TeamPosition, Stat: stat,
		})
	}
	r.Matches = playerGames / 10

	// Pick rate denominator: games with any first item for that champion/role.
	withItem := make(map[key]int64)
	for _, s := range itemStats {
		withItem[key{s.ChampionID, s.TeamPosition}] += s.Games
	}

	byChampRole := make(map[key][]ItemRow)
	for _, s := range itemStats {
		if s.Games < opts.MinGames {
			continue
		}
		k := key{s.ChampionID, s.TeamPosition}
		base, ok := baseline[k]
		if !ok {
			continue
		}
		stat := newStat(s.Games, s.Wins, base, opts.K)
		row := ItemRow{
			ChampionID: s.ChampionID, Champion: champName(s.ChampionID), Role: s.TeamPosition,
			ItemID: s.FirstItemID, Item: itemName(s.FirstItemID),
			Stat: stat, Baseline: base, Delta: stat.Adjusted - base,
			PickRate:   float64(s.Games) / float64(withItem[k]),
			AvgTimeMin: s.AvgTimeMs / 60000,
		}
		r.Items = append(r.Items, row)
		byChampRole[k] = append(byChampRole[k], row)
	}

	for k, rows := range byChampRole {
		if len(rows) < 2 {
			continue
		}
		best, worst := rows[0], rows[0]
		for _, row := range rows[1:] {
			if row.Adjusted > best.Adjusted {
				best = row
			}
			if row.Adjusted < worst.Adjusted {
				worst = row
			}
		}
		r.Gaps = append(r.Gaps, Gap{
			ChampionID: k.champion, Champion: best.Champion, Role: k.role, Baseline: baseline[k],
			Best: best, Worst: worst, Gap: best.Adjusted - worst.Adjusted, Items: len(rows),
		})
	}

	// Sort with tie-breakers so output is stable between runs.
	sort.Slice(r.ChampRoles, func(i, j int) bool {
		a, b := r.ChampRoles[i], r.ChampRoles[j]
		if a.Adjusted != b.Adjusted {
			return a.Adjusted > b.Adjusted
		}
		return a.Champion+a.Role < b.Champion+b.Role
	})
	sort.Slice(r.Items, func(i, j int) bool {
		a, b := r.Items[i], r.Items[j]
		if a.Adjusted != b.Adjusted {
			return a.Adjusted > b.Adjusted
		}
		return a.Champion+a.Role+a.Item < b.Champion+b.Role+b.Item
	})
	sort.Slice(r.Gaps, func(i, j int) bool {
		a, b := r.Gaps[i], r.Gaps[j]
		if a.Gap != b.Gap {
			return a.Gap > b.Gap
		}
		return a.Champion+a.Role < b.Champion+b.Role
	})
	return r
}
