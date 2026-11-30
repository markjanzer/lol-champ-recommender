// Package draftstats is the JSON file the draft helper reads: per champion and
// role, its win rate and its first-item win rates. build_tier_list writes it
// next to the readout; cmd/draft_helper fetches it over HTTP.
//
// It has no database imports so the helper binary stays small.
package draftstats

import (
	"sort"
	"time"
)

type File struct {
	// Patch is for display: "16.23", or "16.24 + 16.23" when the stats pool
	// two patches right after a patch. Patches lists them, newest first.
	Patch       string    `json:"patch"`
	Patches     []string  `json:"patches,omitempty"`
	GeneratedAt time.Time `json:"generated_at"`
	MinGames    int64     `json:"min_games"`
	K           float64   `json:"k"`
	Matches     int64     `json:"matches"`
	// Champions maps champion ID to display name, for every champion we know.
	Champions  map[int32]string `json:"champions"`
	ChampRoles []ChampRole      `json:"champ_roles"`
}

type ChampRole struct {
	ChampionID int32   `json:"champion_id"`
	Role       string  `json:"role"` // TOP, JUNGLE, MIDDLE, BOTTOM, UTILITY
	Games      int64   `json:"games"`
	WinRate    float64 `json:"win_rate"`
	Adjusted   float64 `json:"adjusted"`
	// Items is sorted by Adjusted, best first.
	Items []Item `json:"items"`
}

type Item struct {
	ItemID   int32   `json:"item_id"`
	Name     string  `json:"name"`
	Games    int64   `json:"games"`
	WinRate  float64 `json:"win_rate"`
	Adjusted float64 `json:"adjusted"`
	Delta    float64 `json:"delta"`     // Adjusted minus the champion/role win rate
	PickRate float64 `json:"pick_rate"` // share of this champion/role's games
}

// Index looks rows up by champion and role.
type Index struct {
	File   File
	byKey  map[key]*ChampRole
	byLane map[int32][]*ChampRole // all roles for a champion, most games first
}

type key struct {
	champion int32
	role     string
}

func NewIndex(f File) *Index {
	ix := &Index{File: f, byKey: map[key]*ChampRole{}, byLane: map[int32][]*ChampRole{}}
	for i := range f.ChampRoles {
		cr := &f.ChampRoles[i]
		ix.byKey[key{cr.ChampionID, cr.Role}] = cr
		ix.byLane[cr.ChampionID] = append(ix.byLane[cr.ChampionID], cr)
	}
	for _, rows := range ix.byLane {
		sort.Slice(rows, func(a, b int) bool { return rows[a].Games > rows[b].Games })
	}
	return ix
}

// Lookup returns the row for a champion in a role. If role is empty or has no
// row, it falls back to the champion's most-played role and reports guessed.
func (ix *Index) Lookup(championID int32, role string) (row *ChampRole, guessed bool) {
	if role != "" {
		if cr, ok := ix.byKey[key{championID, role}]; ok {
			return cr, false
		}
	}
	rows := ix.byLane[championID]
	if len(rows) == 0 || role != "" {
		// A known role with no data stays empty: showing another role's
		// numbers for a locked-in position would be misleading.
		return nil, false
	}
	return rows[0], true
}

// RoleGames returns the games in the champion/role row, or 0 if it has none
// (rows under the file's MinGames aren't listed).
func (ix *Index) RoleGames(championID int32, role string) int64 {
	if cr, ok := ix.byKey[key{championID, role}]; ok {
		return cr.Games
	}
	return 0
}

func (ix *Index) ChampionName(id int32) string {
	return ix.File.Champions[id]
}
