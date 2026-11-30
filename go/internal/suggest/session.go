package suggest

import (
	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/draftview"
	"lol-champ-recommender/internal/lcu"
	"lol-champ-recommender/internal/roles"
)

// Where the role being suggested for came from.
const (
	RoleChosen   = "chosen"   // picked on the page
	RoleAssigned = "assigned" // the client's assigned position
	RoleHover    = "hover"    // inferred role of the local player's hover or pick (internal/roles)
)

// Result is the suggestions section of the helper's /api/state.
type Result struct {
	Role       string `json:"role"` // "" when unknown: the page asks for one
	RoleSource string `json:"role_source,omitempty"`
	// Mine is the local player's hover or pick, or 0.
	Mine        int32        `json:"mine,omitempty"`
	Suggestions []Suggestion `json:"suggestions"`
}

// ForSession ranks picks for the local player. chosenRole (a Riot
// teamPosition, or "") overrides the assigned role. It returns the top limit
// suggestions, plus the local player's own hover/pick if it ranks lower.
// stats (optional) supplies first-item builds.
func ForSession(s *lcu.Session, ix *draftstats.MatchupIndex, stats *draftstats.Index, chosenRole string, limit int, opts Options) Result {
	in := Input{Excluded: map[int32]bool{}}
	if stats != nil {
		in.Builds = func(champion int32, role string) []draftstats.Item {
			if row, _ := stats.Lookup(champion, role); row != nil {
				return row.Items
			}
			return nil
		}
	}
	res := Result{Suggestions: []Suggestion{}}
	var assigned string
	for _, m := range s.MyTeam {
		if m.CellID == s.LocalPlayerCellID {
			assigned = draftview.Role(m.AssignedPosition)
			res.Mine = m.ChampionID
			if res.Mine == 0 {
				res.Mine = m.ChampionPickIntent
			}
			continue
		}
		if m.ChampionID != 0 {
			in.Allies = append(in.Allies, m.ChampionID)
			in.Excluded[m.ChampionID] = true
		}
		// An ally's hover isn't scored, but don't suggest taking it from them.
		if m.ChampionPickIntent != 0 {
			in.Excluded[m.ChampionPickIntent] = true
		}
	}
	for _, m := range s.TheirTeam {
		if m.ChampionID != 0 {
			in.Enemies = append(in.Enemies, m.ChampionID)
			in.Excluded[m.ChampionID] = true
		}
	}
	for _, group := range s.Actions {
		for _, a := range group {
			if a.Type == "ban" && a.Completed && a.ChampionID != 0 {
				in.Excluded[a.ChampionID] = true
			}
		}
	}

	switch {
	case chosenRole != "":
		res.Role, res.RoleSource = chosenRole, RoleChosen
	case assigned != "":
		res.Role, res.RoleSource = assigned, RoleAssigned
	case res.Mine != 0 && ix != nil && ix.Champion(res.Mine).Games > 0:
		// Blind pick: the same joint inference as the cards, so the
		// suggestions are for the role the local player's card shows.
		if g, ok := roles.ForTeam(s.MyTeam, ix.RoleGames)[s.LocalPlayerCellID]; ok {
			res.Role, res.RoleSource = g.Role, RoleHover
		}
	}
	if ix == nil || res.Role == "" {
		return res
	}
	in.Role = res.Role

	all := Rank(ix, in, opts)
	for i, sg := range all {
		if i < limit || sg.ChampionID == res.Mine {
			res.Suggestions = append(res.Suggestions, sg)
		}
	}
	return res
}
