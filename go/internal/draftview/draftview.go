// Package draftview joins a champ select session with our stats into what the
// draft helper page shows.
package draftview

import (
	"strings"

	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/lcu"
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
	// assigned by the client (enemies, blind pick) and we used the
	// champion's most-played role instead.
	Role        string                `json:"role,omitempty"`
	RoleGuessed bool                  `json:"role_guessed,omitempty"`
	Stats       *draftstats.ChampRole `json:"stats,omitempty"`
}

// Build makes the view. stats may be nil (not loaded yet).
func Build(s *lcu.Session, stats *draftstats.Index) View {
	locked := map[int]bool{}
	for _, group := range s.Actions {
		for _, a := range group {
			if a.Type == "pick" && a.Completed {
				locked[a.ActorCellID] = true
			}
		}
	}
	v := View{Phase: s.Timer.Phase, MyTeam: []Player{}, TheirTeam: []Player{}}
	for _, m := range s.MyTeam {
		v.MyTeam = append(v.MyTeam, player(m, locked, s.LocalPlayerCellID, stats))
	}
	for _, m := range s.TheirTeam {
		v.TheirTeam = append(v.TheirTeam, player(m, locked, s.LocalPlayerCellID, stats))
	}
	return v
}

func player(m lcu.Member, locked map[int]bool, me int, stats *draftstats.Index) Player {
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
	if p.ChampionID == 0 || stats == nil {
		return p
	}
	p.Champion = stats.ChampionName(p.ChampionID)
	row, guessed := stats.Lookup(p.ChampionID, p.Role)
	if row != nil {
		p.Stats, p.Role, p.RoleGuessed = row, row.Role, guessed
	}
	return p
}

// Role converts the client's assignedPosition to Riot's teamPosition, which
// the stats use. Unknown or empty positions return "".
func Role(assigned string) string {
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
