// Package draftview joins a champ select session with our stats into what the
// draft helper page shows.
package draftview

import (
	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/lcu"
	"lol-champ-recommender/internal/roles"
)

// Player states, in the order a pick goes through them.
const (
	Empty    = "empty"    // nothing chosen yet
	Hovering = "hovering" // ally is hovering a champion (pick intent)
	Picking  = "picking"  // champion selected, not locked in
	Locked   = "locked"
)

type View struct {
	Phase     string   `json:"phase"`
	MyTeam    []Player `json:"my_team"`
	TheirTeam []Player `json:"their_team"`
}

type Player struct {
	CellID     int    `json:"cell_id"`
	IsMe       bool   `json:"is_me"`
	State      string `json:"state"`
	ChampionID int32  `json:"champion_id,omitempty"`
	Champion   string `json:"champion,omitempty"`
	// Role is the role the stats are for. RoleGuessed means it wasn't
	// assigned by the client (enemies, blind pick) and we inferred it from
	// the whole team's play rates (internal/roles). RoleProb is then how
	// likely that role is, 0 to 1.
	Role        string                `json:"role,omitempty"`
	RoleGuessed bool                  `json:"role_guessed,omitempty"`
	RoleProb    float64               `json:"role_prob,omitempty"`
	Stats       *draftstats.ChampRole `json:"stats,omitempty"`
}

// Build makes the view. stats and matchups may be nil (not loaded yet). Role
// inference uses the matchup file's game counts, which cover every
// champion/role; without it, the stats file's (rows with enough games only).
func Build(s *lcu.Session, stats *draftstats.Index, matchups *draftstats.MatchupIndex) View {
	locked := map[int]bool{}
	for _, group := range s.Actions {
		for _, a := range group {
			if a.Type == "pick" && a.Completed {
				locked[a.ActorCellID] = true
			}
		}
	}
	var games roles.Games
	switch {
	case matchups != nil:
		games = matchups.RoleGames
	case stats != nil:
		games = stats.RoleGames
	}
	v := View{Phase: s.Timer.Phase, MyTeam: []Player{}, TheirTeam: []Player{}}
	for _, team := range []struct {
		members []lcu.Member
		out     *[]Player
	}{{s.MyTeam, &v.MyTeam}, {s.TheirTeam, &v.TheirTeam}} {
		var guesses map[int]roles.Guess
		if games != nil {
			guesses = roles.ForTeam(team.members, games)
		}
		for _, m := range team.members {
			*team.out = append(*team.out, player(m, locked, s.LocalPlayerCellID, stats, guesses))
		}
	}
	return v
}

func player(m lcu.Member, locked map[int]bool, me int, stats *draftstats.Index, guesses map[int]roles.Guess) Player {
	p := Player{CellID: m.CellID, IsMe: m.CellID == me, State: Empty}
	switch {
	case m.ChampionID != 0 && locked[m.CellID]:
		p.State, p.ChampionID = Locked, m.ChampionID
	case m.ChampionID != 0:
		p.State, p.ChampionID = Picking, m.ChampionID
	case m.ChampionPickIntent != 0:
		p.State, p.ChampionID = Hovering, m.ChampionPickIntent
	}
	p.Role = Role(m.AssignedPosition)
	if g, ok := guesses[m.CellID]; ok && p.ChampionID != 0 {
		p.Role, p.RoleGuessed, p.RoleProb = g.Role, true, g.Prob
	}
	if p.ChampionID == 0 || stats == nil {
		return p
	}
	p.Champion = stats.ChampionName(p.ChampionID)
	// A role with no row (assigned or inferred) stays empty rather than
	// borrowing another role's numbers.
	row, guessed := stats.Lookup(p.ChampionID, p.Role)
	if row != nil {
		p.Stats = row
		if guessed {
			p.Role, p.RoleGuessed = row.Role, true
		}
	}
	return p
}

// Role converts the client's assignedPosition to Riot's teamPosition.
func Role(assigned string) string { return roles.Position(assigned) }
