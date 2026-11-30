// Package suggest ranks champions for the local player to pick, from our own
// matchup and duo data (draftstats.Matchups). See decision 0013.
//
// The model is additive in win-rate space:
//
//	score = base + sum over enemies of vsDelta + sum over allies of withDelta
//
// base is the candidate's win rate in the role, shrunk toward 50% with BaseK
// games (the readout's adjusted win rate). A pair's delta is how far the pair's
// win rate is from what the two champions' own win rates predict, shrunk
// toward zero with PairK games:
//
//	expected = base + (0.5 - enemyWR)       // against an enemy
//	expected = base + (allyWR - 0.5)        // with an ally
//	delta    = (wins - games*expected) / (games + PairK)
//
// enemyWR and allyWR are that champion's win rate over all roles, also shrunk
// with BaseK. Subtracting the expected part means a strong enemy doesn't show
// up as a "bad matchup" for everyone; it lowers every candidate equally, so it
// doesn't change the ranking. Pairs below the file's MinGames count as zero.
//
// Builds (decision 0015): if the candidate has a first item that beats its
// average in the role, that item's delta (from draft_stats.json, already shrunk
// toward the champion's win rate) is added and the suggestion names the build.
// "Malphite 50%, 49% into this comp, Dusk and Dawn +4" scores 53%. That keeps
// champions whose overall win rate is dragged down by a common bad build.
package suggest

import (
	"math"
	"sort"

	"lol-champ-recommender/internal/draftstats"
)

type Options struct {
	// BaseK shrinks a champion's own win rate toward 50%, in games.
	BaseK float64
	// PairK shrinks a matchup or duo delta toward 0, in games.
	PairK float64
	// MinGames is the minimum games in the role for a champion to be suggested.
	MinGames int64
	// Reasons is how many pairs to report per suggestion (largest |delta|).
	Reasons int
}

// MinGames 100: Mark, 2026-11-30, after off-role picks with ~110-300 games
// (Morgana, Tryndamere mid) topped the list at 30. See decision 0015.
var DefaultOptions = Options{BaseK: 100, PairK: 200, MinGames: 100, Reasons: 3}

type Input struct {
	Role     string
	Allies   []int32 // allied champions picked, not including the local player
	Enemies  []int32
	Excluded map[int32]bool // banned or picked by someone else
	// Builds returns the champion's first-item rows in the role (any order),
	// or nil. Optional: without it suggestions have no build.
	Builds func(champion int32, role string) []draftstats.Item
}

type Suggestion struct {
	Rank       int     `json:"rank"` // 1 = best
	ChampionID int32   `json:"champion_id"`
	Champion   string  `json:"champion,omitempty"`
	Games      int64   `json:"games"`
	Base       float64 `json:"base"`  // shrunk win rate in the role
	Score      float64 `json:"score"` // base plus the build delta plus all pair deltas
	// Build is the first item that beats the champion's average, if any.
	Build   *draftstats.Item `json:"build,omitempty"`
	Reasons []Reason         `json:"reasons"`
}

type Reason struct {
	Kind       string  `json:"kind"` // "vs" or "with"
	ChampionID int32   `json:"champion_id"`
	Champion   string  `json:"champion,omitempty"`
	Games      int64   `json:"games"`
	WinRate    float64 `json:"win_rate"` // raw win rate of the pair
	Expected   float64 `json:"expected"`
	Delta      float64 `json:"delta"`
}

// Rank scores every champion with at least MinGames in in.Role that isn't
// excluded, best first.
func Rank(ix *draftstats.MatchupIndex, in Input, opts Options) []Suggestion {
	out := []Suggestion{}
	if ix == nil || in.Role == "" {
		return out
	}
	shrunk := func(r draftstats.Record) float64 {
		return (float64(r.Wins) + opts.BaseK*0.5) / (float64(r.Games) + opts.BaseK)
	}
	for _, row := range ix.File.Rows {
		if row.Role != in.Role || row.Games < opts.MinGames || in.Excluded[row.ChampionID] {
			continue
		}
		base := shrunk(draftstats.Record{Games: row.Games, Wins: row.Wins})
		s := Suggestion{
			ChampionID: row.ChampionID, Champion: ix.ChampionName(row.ChampionID),
			Games: row.Games, Base: base, Score: base, Reasons: []Reason{},
		}
		if in.Builds != nil {
			for _, it := range in.Builds(row.ChampionID, row.Role) {
				if it.Delta > 0 && (s.Build == nil || it.Delta > s.Build.Delta) {
					it := it
					s.Build = &it
				}
			}
			if s.Build != nil {
				s.Score += s.Build.Delta
			}
		}
		var reasons []Reason
		add := func(kind string, other int32, rec draftstats.Record, expected float64) {
			delta := (float64(rec.Wins) - float64(rec.Games)*expected) / (float64(rec.Games) + opts.PairK)
			s.Score += delta
			reasons = append(reasons, Reason{
				Kind: kind, ChampionID: other, Champion: ix.ChampionName(other), Games: rec.Games,
				WinRate: float64(rec.Wins) / float64(rec.Games), Expected: expected, Delta: delta,
			})
		}
		for _, e := range in.Enemies {
			if rec, ok := ix.Vs(row.ChampionID, row.Role, e); ok && rec.Games > 0 {
				add("vs", e, rec, base+0.5-shrunk(ix.Champion(e)))
			}
		}
		for _, a := range in.Allies {
			if rec, ok := ix.With(row.ChampionID, row.Role, a); ok && rec.Games > 0 {
				add("with", a, rec, base+shrunk(ix.Champion(a))-0.5)
			}
		}
		sort.SliceStable(reasons, func(i, j int) bool { return math.Abs(reasons[i].Delta) > math.Abs(reasons[j].Delta) })
		if len(reasons) > opts.Reasons {
			reasons = reasons[:opts.Reasons]
		}
		if reasons != nil {
			s.Reasons = reasons
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ChampionID < out[j].ChampionID
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}
