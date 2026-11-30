package draftstats

import "time"

// Matchups is draft_matchups.json: raw games and wins per champion/role, and
// per champion/role against each enemy champion and with each allied champion.
// The other champion's role is not part of the key, because enemy roles are
// unknown during champ select (see decision 0013).
//
// It holds raw counts, not win rates, so the helper can change how it shrinks
// small samples without a rebuild. Keys are short to keep the file small.
type Matchups struct {
	// Patches pooled into the counts, newest first, e.g. ["16.23", "16.22"].
	Patches     []string  `json:"patches"`
	GeneratedAt time.Time `json:"generated_at"`
	Matches     int64     `json:"matches"`
	// MinGames is the minimum games for a Vs/With pair to be listed. Pairs
	// below it are left out (and count as "no effect").
	MinGames  int64            `json:"min_games"`
	Champions map[int32]string `json:"champions"`
	Rows      []MatchupRow     `json:"rows"`
}

type MatchupRow struct {
	ChampionID int32  `json:"c"`
	Role       string `json:"r"` // TOP, JUNGLE, MIDDLE, BOTTOM, UTILITY
	Games      int64  `json:"n"`
	Wins       int64  `json:"w"`
	Vs         []Pair `json:"vs,omitempty"`   // against an enemy champion (any role)
	With       []Pair `json:"with,omitempty"` // with an allied champion (any role)
}

// Pair is [other champion ID, games, wins], wins being this row's champion's.
type Pair [3]int64

func (p Pair) Champion() int32 { return int32(p[0]) }
func (p Pair) Games() int64    { return p[1] }
func (p Pair) Wins() int64     { return p[2] }

// Record is a games/wins count.
type Record struct {
	Games, Wins int64
}

// MatchupIndex looks matchup data up by champion, role and other champion.
type MatchupIndex struct {
	File     Matchups
	rows     map[key]*MatchupRow
	vs       map[key]map[int32]Record
	with     map[key]map[int32]Record
	champion map[int32]Record // all roles summed
	byGames  map[int32][]*MatchupRow
}

func NewMatchupIndex(f Matchups) *MatchupIndex {
	ix := &MatchupIndex{
		File: f, rows: map[key]*MatchupRow{},
		vs: map[key]map[int32]Record{}, with: map[key]map[int32]Record{},
		champion: map[int32]Record{}, byGames: map[int32][]*MatchupRow{},
	}
	for i := range f.Rows {
		r := &f.Rows[i]
		k := key{r.ChampionID, r.Role}
		ix.rows[k] = r
		c := ix.champion[r.ChampionID]
		c.Games += r.Games
		c.Wins += r.Wins
		ix.champion[r.ChampionID] = c
		ix.vs[k] = pairMap(r.Vs)
		ix.with[k] = pairMap(r.With)
		rows := append(ix.byGames[r.ChampionID], r)
		for j := len(rows) - 1; j > 0 && rows[j].Games > rows[j-1].Games; j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
		ix.byGames[r.ChampionID] = rows
	}
	return ix
}

func pairMap(ps []Pair) map[int32]Record {
	m := make(map[int32]Record, len(ps))
	for _, p := range ps {
		m[p.Champion()] = Record{p.Games(), p.Wins()}
	}
	return m
}

// Row returns a champion's row in a role, or nil.
func (ix *MatchupIndex) Row(championID int32, role string) *MatchupRow {
	return ix.rows[key{championID, role}]
}

// RoleGames returns a champion's games in a role (0 if none). Every
// champion/role with at least one game has a row, so these are the play rates
// role inference uses.
func (ix *MatchupIndex) RoleGames(championID int32, role string) int64 {
	if r := ix.rows[key{championID, role}]; r != nil {
		return r.Games
	}
	return 0
}

// Champion returns a champion's games and wins over all roles.
func (ix *MatchupIndex) Champion(championID int32) Record { return ix.champion[championID] }

// MostPlayedRole returns the champion's role with the most games, or "".
func (ix *MatchupIndex) MostPlayedRole(championID int32) string {
	if rows := ix.byGames[championID]; len(rows) > 0 {
		return rows[0].Role
	}
	return ""
}

// Vs returns championID/role's record against enemy, if listed.
func (ix *MatchupIndex) Vs(championID int32, role string, enemy int32) (Record, bool) {
	r, ok := ix.vs[key{championID, role}][enemy]
	return r, ok
}

// With returns championID/role's record with ally, if listed.
func (ix *MatchupIndex) With(championID int32, role string, ally int32) (Record, bool) {
	r, ok := ix.with[key{championID, role}][ally]
	return r, ok
}

func (ix *MatchupIndex) ChampionName(id int32) string { return ix.File.Champions[id] }
