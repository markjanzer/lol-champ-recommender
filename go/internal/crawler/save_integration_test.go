package crawler

import (
	"context"
	"os"
	"testing"

	"lol-champ-recommender/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Runs against a real database. Set TEST_DATABASE_URL to a separate test DB with
// db/schema.sql applied (it assumes it is the only data on server NA1).
func TestSaveMatchWithParticipants(t *testing.T) {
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

	const matchID = "TEST_INTEGRATION_1"
	cleanup := func() { pool.Exec(ctx, "DELETE FROM matches WHERE match_id = $1", matchID) }
	cleanup()
	defer cleanup()

	c := &Crawler{Queries: db.New(pool), DB: pool, Ctx: ctx}

	var m Match
	m.Metadata.MatchID = matchID
	m.Info.GameStartTimestamp = 1764450000000
	m.Info.GameVersion = "16.23.725.1"
	m.Info.QueueID = 420
	m.Info.PlatformID = "NA1"
	m.Info.Teams = append(m.Info.Teams, struct {
		TeamID int  `json:"teamId"`
		Win    bool `json:"win"`
	}{TeamID: 100, Win: true})
	for i := 1; i <= 10; i++ {
		team := 100
		if i > 5 {
			team = 200
		}
		m.Info.Participants = append(m.Info.Participants, Participant{
			ParticipantID: i, Puuid: "puuid", ChampionID: 50 + i, TeamID: team,
			TeamPosition: "JUNGLE", Win: team == 100, Item0: 2510,
		})
	}
	builds := map[int]Build{1: {First: &ItemPurchase{ItemID: 2510, TimestampMs: 780000}}}

	if err := c.saveMatchWithParticipants(&m, builds, "source-puuid"); err != nil {
		t.Fatalf("save: %v", err)
	}

	var count, withItem int
	pool.QueryRow(ctx, "SELECT COUNT(*), COUNT(first_item_id) FROM participants WHERE match_id = $1", matchID).Scan(&count, &withItem)
	if count != 10 || withItem != 1 {
		t.Fatalf("participants = %d (with first item %d), want 10 (1)", count, withItem)
	}

	var source string
	pool.QueryRow(ctx, "SELECT source_puuid FROM matches WHERE match_id = $1", matchID).Scan(&source)
	if source != "source-puuid" {
		t.Errorf("source_puuid = %q", source)
	}

	var team string
	var finalItems []int32
	pool.QueryRow(ctx, "SELECT team, final_items FROM participants WHERE match_id = $1 AND participant_id = 7", matchID).Scan(&team, &finalItems)
	if team != "red" || len(finalItems) != 7 || finalItems[0] != 2510 {
		t.Errorf("participant 7: team %q, final items %v", team, finalItems)
	}

	// Saving the same match again must fail (unique match_id) and roll back cleanly.
	if err := c.saveMatchWithParticipants(&m, builds, "source-puuid"); err == nil {
		t.Fatal("expected duplicate save to fail")
	}
	pool.QueryRow(ctx, "SELECT COUNT(*) FROM participants WHERE match_id = $1", matchID).Scan(&count)
	if count != 10 {
		t.Fatalf("after failed duplicate save, participants = %d, want 10", count)
	}

	// Next-player query should find our participant.
	puuid, err := c.Queries.NextPlayerFromServer(ctx, "NA1")
	if err != nil || puuid != "puuid" {
		t.Errorf("NextPlayerFromServer = %q, %v", puuid, err)
	}
}
