package tierlist

import (
	"context"
	"fmt"
	"os"
	"testing"

	"lol-champ-recommender/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Runs against a real database. Set TEST_DATABASE_URL to a separate test DB
// with db/schema.sql applied. It uses made-up patches 99.1 and 99.2 so other
// test data doesn't affect it.
func TestMatchupQueries(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cleanup := func() { pool.Exec(ctx, "DELETE FROM matches WHERE match_id LIKE 'TEST_MATCHUPS_%'") }
	cleanup()
	defer cleanup()

	// Three matches. Blue: 1 TOP, 2 JUNGLE, 3 MIDDLE, 4 BOTTOM, 5 UTILITY;
	// red: 11..15 in the same roles. Blue wins matches 0 and 1 (patch 99.2);
	// red wins match 2 (patch 99.1). Match 3 is on 99.0, outside the pool.
	matches := []struct {
		version  string
		blueWins bool
	}{{"99.2.1.1", true}, {"99.2.1.1", true}, {"99.1.1.1", false}, {"99.0.1.1", true}}
	roles := []string{"TOP", "JUNGLE", "MIDDLE", "BOTTOM", "UTILITY"}
	for i, m := range matches {
		id := fmt.Sprintf("TEST_MATCHUPS_%d", i)
		winner := "red"
		if m.blueWins {
			winner = "blue"
		}
		_, err := pool.Exec(ctx, `INSERT INTO matches (match_id, game_start, game_version, winning_team, queue_id, server_id,
			red_1_champion_id, red_2_champion_id, red_3_champion_id, red_4_champion_id, red_5_champion_id,
			blue_1_champion_id, blue_2_champion_id, blue_3_champion_id, blue_4_champion_id, blue_5_champion_id)
			VALUES ($1, now(), $2, $3, 420, 'TEST', 11, 12, 13, 14, 15, 1, 2, 3, 4, 5)`, id, m.version, winner)
		if err != nil {
			t.Fatal(err)
		}
		for p := 0; p < 10; p++ {
			team, champ, win := "blue", int32(p+1), m.blueWins
			if p >= 5 {
				team, champ, win = "red", int32(p+6), !m.blueWins
			}
			pos := roles[p%5]
			if i == 2 && p == 0 {
				pos = "" // unknown role: not a candidate row, but still an opponent/ally
			}
			_, err := pool.Exec(ctx, `INSERT INTO participants (match_id, participant_id, puuid, team, team_position, champion_id, win, final_items)
				VALUES ($1, $2, 'p', $3, $4, $5, $6, '{}')`, id, p+1, team, pos, champ, win)
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	q := db.New(pool)
	patterns := LikePatterns([]string{"99.2", "99.1"})

	roleRows, err := q.PooledChampionRoleStats(ctx, patterns)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]int64{}
	for _, r := range roleRows {
		got[fmt.Sprintf("%d %s", r.ChampionID, r.TeamPosition)] = [2]int64{r.Games, r.Wins}
	}
	if len(roleRows) != 10 || got["1 TOP"] != [2]int64{2, 2} || got["13 MIDDLE"] != [2]int64{3, 1} {
		t.Errorf("role stats: %v", got)
	}

	vs, err := q.MatchupStats(ctx, db.MatchupStatsParams{Patterns: patterns, MinGames: 1})
	if err != nil {
		t.Fatal(err)
	}
	// 10 candidate rows in matches 0-1 (9 in match 2) each face 5 enemies.
	pairs := map[[3]int64]bool{}
	for _, r := range vs {
		pairs[[3]int64{int64(r.ChampionID), int64(r.OtherChampionID), r.Games*10 + r.Wins}] = true
		if r.ChampionID == r.OtherChampionID {
			t.Errorf("champion against itself: %+v", r)
		}
	}
	if len(vs) != 50 || !pairs[[3]int64{3, 13, 32}] || !pairs[[3]int64{13, 3, 31}] || !pairs[[3]int64{13, 1, 31}] {
		t.Errorf("matchups (%d): %+v", len(vs), vs)
	}

	with, err := q.DuoStats(ctx, db.DuoStatsParams{Patterns: patterns, MinGames: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range with {
		if r.ChampionID == r.OtherChampionID {
			t.Errorf("champion with itself: %+v", r)
		}
		if r.ChampionID == 3 && r.OtherChampionID == 1 && (r.Games != 3 || r.Wins != 2) {
			t.Errorf("Mid 3 with 1: %+v", r)
		}
	}
	if len(with) != 40 {
		t.Errorf("duos: %d rows, want 40", len(with))
	}

	// The threshold drops pairs with fewer games: champion 1 has a role only
	// in two of the three matches.
	vs, err = q.MatchupStats(ctx, db.MatchupStatsParams{Patterns: patterns, MinGames: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range vs {
		if r.ChampionID == 1 || r.Games < 3 {
			t.Errorf("under threshold: %+v", r)
		}
	}
	if len(vs) != 45 {
		t.Errorf("matchups with min 3: %d, want 45", len(vs))
	}
}
