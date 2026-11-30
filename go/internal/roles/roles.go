// Package roles infers which role each champion on a team is playing when the
// client doesn't say (enemies always; allies in blind pick). See LOL-6 and
// decision 0019.
//
// Champions are assigned jointly: every way to give the unassigned champions
// distinct open roles is weighted by the product of each champion's play rate
// in its role, and the weights are normalised. So two champions never get the
// same role, and a flexible pick is pushed off a role a one-role champion
// needs. The idea is DraftGap's role predictor; the code is our own.
package roles

import (
	"sort"
	"strings"

	"lol-champ-recommender/internal/lcu"
)

// All is every role, as Riot's teamPosition.
var All = []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}

// Guess is a champion's role in the most likely team assignment, and the
// probability that the champion plays that role over all assignments.
type Guess struct {
	Role string
	Prob float64
	// Others is the champion's other possible roles, most likely first.
	// One of them can be more likely than Role (see decision 0019).
	Others []Alt
}

// Alt is a role and the probability the champion plays it.
type Alt struct {
	Role string  `json:"role"`
	Prob float64 `json:"prob"`
}

// Games returns how many games we have of a champion in a role.
type Games func(champion int32, role string) int64

// Predict assigns each champion one of the open roles. It returns a guess per
// champion, in order, or nil if there are more champions than open roles.
//
// A play rate is (games in role + 1) / (games + 5), so a role we have never
// seen a champion in is unlikely but not impossible, and a champion with no
// data is equally likely everywhere.
func Predict(champions []int32, open []string, games Games) []Guess {
	n := len(champions)
	if n == 0 || n > len(open) {
		return nil
	}
	rate := make([][]float64, n)
	for i, c := range champions {
		var total int64
		for _, r := range All {
			total += games(c, r)
		}
		rate[i] = make([]float64, len(open))
		for j, r := range open {
			rate[i][j] = float64(games(c, r)+1) / float64(total+int64(len(All)))
		}
	}

	sum := make([][]float64, n) // total weight of assignments with champion i in open role j
	for i := range sum {
		sum[i] = make([]float64, len(open))
	}
	var total, bestWeight float64
	best := make([]int, n)
	cur := make([]int, n)
	used := make([]bool, len(open))
	var walk func(i int, weight float64)
	walk = func(i int, weight float64) {
		if i == n {
			total += weight
			for c, j := range cur {
				sum[c][j] += weight
			}
			if weight > bestWeight {
				bestWeight = weight
				copy(best, cur)
			}
			return
		}
		for j := range open {
			if used[j] {
				continue
			}
			used[j], cur[i] = true, j
			walk(i+1, weight*rate[i][j])
			used[j] = false
		}
	}
	walk(0, 1)

	out := make([]Guess, n)
	for i, j := range best {
		out[i] = Guess{Role: open[j], Prob: sum[i][j] / total}
		for k, r := range open {
			if k != j {
				out[i].Others = append(out[i].Others, Alt{Role: r, Prob: sum[i][k] / total})
			}
		}
		others := out[i].Others
		sort.SliceStable(others, func(a, b int) bool { return others[a].Prob > others[b].Prob })
	}
	return out
}

// ForTeam guesses the role of every team member who has a champion (picked or
// hovered) but no assigned position, keyed by cell ID. Roles the client
// assigned to teammates are taken. Members with neither are ignored: they fill
// whatever is left.
func ForTeam(team []lcu.Member, games Games) map[int]Guess {
	taken := map[string]bool{}
	var cells []int
	var champions []int32
	for _, m := range team {
		if r := Position(m.AssignedPosition); r != "" {
			taken[r] = true
			continue
		}
		c := m.ChampionID
		if c == 0 {
			c = m.ChampionPickIntent
		}
		if c != 0 {
			cells = append(cells, m.CellID)
			champions = append(champions, c)
		}
	}
	var open []string
	for _, r := range All {
		if !taken[r] {
			open = append(open, r)
		}
	}
	out := map[int]Guess{}
	for i, g := range Predict(champions, open, games) {
		out[cells[i]] = g
	}
	return out
}

// Position converts the client's assignedPosition to Riot's teamPosition, which
// the stats use. Unknown or empty positions return "".
func Position(assigned string) string {
	switch strings.ToLower(assigned) {
	case "top":
		return "TOP"
	case "jungle":
		return "JUNGLE"
	case "middle", "mid":
		return "MIDDLE"
	case "bottom", "bot":
		return "BOTTOM"
	case "utility", "support":
		return "UTILITY"
	}
	return ""
}
