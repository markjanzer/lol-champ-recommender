package crawler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"lol-champ-recommender/db"
	"lol-champ-recommender/internal/api"
	"lol-champ-recommender/internal/items"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Crawler struct {
	Queries        *db.Queries
	DB             *pgxpool.Pool   // used to save a match and its participants in one transaction
	Client         *api.RiotClient // regional host (americas, asia, ...) for match-v5
	PlatformClient *api.RiotClient // platform host (na1, kr, ...) for league-v4; separate rate limit
	Ctx            context.Context
	Items          *items.CatalogCache // shared across region crawlers

	patchWindow     patchWindow
	windowFetchedAt time.Time
}

type Match struct {
	Metadata struct {
		MatchID string `json:"matchId"`
	} `json:"metadata"`
	Info struct {
		EndOfGameResult    string        `json:"endOfGameResult"`
		GameStartTimestamp int64         `json:"gameStartTimestamp"`
		GameVersion        string        `json:"gameVersion"`
		QueueID            int           `json:"queueId"`
		PlatformID         string        `json:"platformId"`
		Participants       []Participant `json:"participants"`
		Teams              []struct {
			TeamID int  `json:"teamId"`
			Win    bool `json:"win"`
		} `json:"teams"`
	} `json:"info"`
}

type Participant struct {
	ParticipantID             int    `json:"participantId"`
	Puuid                     string `json:"puuid"`
	ChampionName              string `json:"championName"`
	ChampionID                int    `json:"championId"`
	TeamID                    int    `json:"teamId"`
	TeamPosition              string `json:"teamPosition"`
	Win                       bool   `json:"win"`
	GameEndedInEarlySurrender bool   `json:"gameEndedInEarlySurrender"`
	Item0                     int    `json:"item0"`
	Item1                     int    `json:"item1"`
	Item2                     int    `json:"item2"`
	Item3                     int    `json:"item3"`
	Item4                     int    `json:"item4"`
	Item5                     int    `json:"item5"`
	Item6                     int    `json:"item6"`
}

type MatchPuuids struct {
	Info struct {
		Participants []struct {
			Puuid string `json:"puuid"`
		}
	}
}

type SeedAccount struct {
	PUUID  string `json:"puuid"`
	Server string `json:"server"`
}

func (c *Crawler) RunCrawler(runCtx context.Context) error {
	for {
		select {
		case <-runCtx.Done():
			return runCtx.Err()
		default:
			puuid, err := c.findNextPlayer()
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error finding next player: %v\n", err)
				// Back off briefly so a persistent error (e.g. DB down) doesn't spin.
				select {
				case <-runCtx.Done():
					return runCtx.Err()
				case <-time.After(5 * time.Second):
				}
				continue
			}
			fmt.Printf("Crawling player: %s\n", puuid)

			err = c.crawlPlayer(runCtx, puuid)
			if err != nil {
				if err == runCtx.Err() {
					return err
				}
				fmt.Fprintf(os.Stderr, "Error during crawl: %v\n", err)
			}
		}
	}
}

func (c *Crawler) crawlPlayer(ctx context.Context, puuid string) error {
	// Rank failures shouldn't stop the crawl; the matches are still useful.
	if err := c.recordRank(puuid); err != nil {
		fmt.Fprintf(os.Stderr, "Error recording rank: %v\n", err)
	}

	matchIDs, err := c.recentMatches(puuid)
	if err != nil {
		return err
	}

	for _, matchID := range matchIDs {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			err = c.createMatch(matchID, puuid)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error creating match: %v\n", err)
			}
		}
	}

	// Log the search
	err = c.Queries.LogPlayerSearch(c.Ctx, puuid)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error logging player search: %v\n", err)
	}

	return nil
}

func saveMatch(ctx context.Context, queries *db.Queries, match *Match, sourcePuuid string) error {
	gameStart := pgtype.Timestamp{}
	err := gameStart.Scan(time.Unix(match.Info.GameStartTimestamp/1000, 0)) // Note: Divided by 1000 to convert milliseconds to seconds
	if err != nil {
		return fmt.Errorf("error scanning game start time: %w", err)
	}
	winningTeam, err := getWinningTeam(match)
	if err != nil {
		return err
	}
	createMatchParams := db.CreateMatchParams{
		MatchID:         match.Metadata.MatchID,
		GameStart:       gameStart,
		GameVersion:     match.Info.GameVersion,
		QueueID:         int32(match.Info.QueueID),
		ServerID:        match.Info.PlatformID,
		WinningTeam:     winningTeam,
		Blue1ChampionID: championID(match, 100, 1),
		Blue2ChampionID: championID(match, 100, 2),
		Blue3ChampionID: championID(match, 100, 3),
		Blue4ChampionID: championID(match, 100, 4),
		Blue5ChampionID: championID(match, 100, 5),
		Red1ChampionID:  championID(match, 200, 1),
		Red2ChampionID:  championID(match, 200, 2),
		Red3ChampionID:  championID(match, 200, 3),
		Red4ChampionID:  championID(match, 200, 4),
		Red5ChampionID:  championID(match, 200, 5),
		SourcePuuid:     pgtype.Text{String: sourcePuuid, Valid: sourcePuuid != ""},
	}

	return queries.CreateMatch(ctx, createMatchParams)
}

func teamName(teamID int) string {
	if teamID == 100 {
		return "blue"
	}
	return "red"
}

// purchaseColumns returns the (item id, time ms) columns for a purchase, NULL if nil.
func purchaseColumns(p *ItemPurchase) (pgtype.Int4, pgtype.Int4) {
	if p == nil {
		return pgtype.Int4{}, pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(p.ItemID), Valid: true},
		pgtype.Int4{Int32: int32(p.TimestampMs), Valid: true}
}

func participantParams(matchID string, p Participant, build Build) db.CreateParticipantParams {
	firstID, firstTime := purchaseColumns(build.First)
	secondID, secondTime := purchaseColumns(build.Second)
	return db.CreateParticipantParams{
		MatchID:          matchID,
		ParticipantID:    int32(p.ParticipantID),
		Puuid:            p.Puuid,
		Team:             teamName(p.TeamID),
		TeamPosition:     p.TeamPosition,
		ChampionID:       int32(p.ChampionID),
		Win:              p.Win,
		FinalItems:       []int32{int32(p.Item0), int32(p.Item1), int32(p.Item2), int32(p.Item3), int32(p.Item4), int32(p.Item5), int32(p.Item6)},
		FirstItemID:      firstID,
		FirstItemTimeMs:  firstTime,
		SecondItemID:     secondID,
		SecondItemTimeMs: secondTime,
	}
}

// saveMatchWithParticipants writes the match and its participant rows in one
// transaction, so a match is never saved without participants (MatchExists
// would otherwise skip it forever).
func (c *Crawler) saveMatchWithParticipants(match *Match, builds map[int]Build, sourcePuuid string) error {
	return pgx.BeginFunc(c.Ctx, c.DB, func(tx pgx.Tx) error {
		queries := c.Queries.WithTx(tx)
		if err := saveMatch(c.Ctx, queries, match, sourcePuuid); err != nil {
			return fmt.Errorf("error saving match: %w", err)
		}
		for _, p := range match.Info.Participants {
			params := participantParams(match.Metadata.MatchID, p, builds[p.ParticipantID])
			if err := queries.CreateParticipant(c.Ctx, params); err != nil {
				return fmt.Errorf("error saving participant %d: %w", p.ParticipantID, err)
			}
		}
		return nil
	})
}

// fetchBuilds gets the timeline and extracts first/second completed items.
// Returns nil (all items NULL) on failure; the match is still worth saving.
func (c *Crawler) fetchBuilds(match *Match) map[int]Build {
	matchID := match.Metadata.MatchID

	catalog, err := c.Items.ForGameVersion(match.Info.GameVersion)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading item catalog for %s (%s): %v\n", matchID, match.Info.GameVersion, err)
		return nil
	}

	timelineData, err := c.Client.MatchTimeline(matchID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching timeline for %s: %v\n", matchID, err)
		return nil
	}

	var timeline Timeline
	if err := json.Unmarshal(timelineData, &timeline); err != nil {
		fmt.Fprintf(os.Stderr, "Error unmarshalling timeline for %s: %v\n", matchID, err)
		return nil
	}

	return ExtractBuilds(&timeline, catalog.IsCompleted)
}

func isRemake(match *Match) bool {
	for _, p := range match.Info.Participants {
		if p.GameEndedInEarlySurrender {
			return true
		}
	}
	return false
}

// Helper function to get champion information
func championID(match *Match, teamID int, position int) int32 {
	count := 0
	for _, participant := range match.Info.Participants {
		if participant.TeamID == teamID {
			count++
			if count == position {
				return int32(participant.ChampionID)
			}
		}
	}
	return 0
}

func getWinningTeam(match *Match) (string, error) {
	for _, team := range match.Info.Teams {
		if team.Win {
			if team.TeamID == 100 {
				return "blue", nil
			} else if team.TeamID == 200 {
				return "red", nil
			}
		}
	}
	return "", fmt.Errorf("no winning team found for match: %s, end of game result: %s", match.Metadata.MatchID, match.Info.EndOfGameResult)
}

func (c *Crawler) recentMatches(puuid string) ([]string, error) {
	var startTime int64
	if w := c.window(); !w.Start.IsZero() {
		startTime = w.Start.Unix()
	}
	body, err := c.Client.RecentMatches(puuid, 20, startTime)
	if err != nil {
		return nil, err
	}

	var matchIDs []string
	if err := json.Unmarshal(body, &matchIDs); err != nil {
		return nil, fmt.Errorf("error unmarshalling match IDs: %w", err)
	}

	return matchIDs, nil
}

// createMatch fetches and saves a match. sourcePuuid is the player whose match
// list it came from.
func (c *Crawler) createMatch(matchID string, sourcePuuid string) error {
	// Check if match already exists
	matchExists, err := c.Queries.MatchExists(c.Ctx, matchID)
	if err != nil {
		return fmt.Errorf("error checking if match exists: %w", err)
	}
	if matchExists {
		fmt.Println("Match already exists", matchID)
		return nil
	}

	matchData, err := c.Client.MatchDetails(matchID)
	if err != nil {
		return err
	}

	var match Match
	if err := json.Unmarshal(matchData, &match); err != nil {
		return fmt.Errorf("error unmarshalling match data: %w", err)
	}

	if match.Info.QueueID == 1700 {
		fmt.Println("Skipping ranked arena match", matchID)
		return nil
	}

	// The match list is already filtered by start time; this catches stragglers
	// (e.g. games on an old client right after a patch).
	if !c.window().allows(match.Info.GameVersion) {
		fmt.Println("Skipping old patch match", matchID, match.Info.GameVersion)
		return nil
	}

	if isRemake(&match) {
		fmt.Println("Skipping remake", matchID)
		return nil
	}

	builds := c.fetchBuilds(&match)

	if err := c.saveMatchWithParticipants(&match, builds, sourcePuuid); err != nil {
		return err
	}
	fmt.Println("Created match", matchID)

	return nil
}

func (c *Crawler) seedAccount() (SeedAccount, error) {
	return SeedAccountFor(c.Client.Region)
}

// SeedAccountFor returns the seed account for a routing region from config/seed_accounts.json.
func SeedAccountFor(region string) (SeedAccount, error) {
	data, err := os.ReadFile("config/seed_accounts.json")
	if err != nil {
		return SeedAccount{}, fmt.Errorf("error reading seed accounts: %v", err)
	}

	var seedAccounts map[string]SeedAccount
	if err := json.Unmarshal(data, &seedAccounts); err != nil {
		return SeedAccount{}, fmt.Errorf("error unmarshalling seed accounts: %v", err)
	}

	if _, ok := seedAccounts[region]; !ok {
		return SeedAccount{}, fmt.Errorf("no seed account found for region: %v", region)
	}

	return seedAccounts[region], nil
}

func (c *Crawler) shouldSearch(puuid string) (bool, error) {
	has_been_searched, err := c.Queries.PlayerHasBeenSearched(c.Ctx, puuid)
	if err != nil {
		return false, fmt.Errorf("error checking if player has been searched: %v", err)
	}
	if !has_been_searched {
		return true, nil
	}

	last_searched, err := c.Queries.LastSearched(c.Ctx, puuid)
	if err != nil {
		return false, fmt.Errorf("error getting last searched: %v", err)
	}

	fmt.Printf("PUUID: %s, Last searched: %s\n", puuid, last_searched.Time)

	// Search puuid if it's been longer than 48 hours since last search
	if time.Since(last_searched.Time) > 48*time.Hour {
		return true, nil
	}

	return false, nil
}

func (c *Crawler) extractPUUIDsFromMatch(match_id string) ([]string, error) {
	matchData, err := c.Client.MatchDetails(match_id)
	if err != nil {
		return nil, err
	}

	var matchPuuids MatchPuuids
	if err := json.Unmarshal(matchData, &matchPuuids); err != nil {
		return nil, fmt.Errorf("error unmarshalling match data: %w", err)
	}

	var puuids []string
	for _, puuid := range matchPuuids.Info.Participants {
		puuids = append(puuids, puuid.Puuid)
	}

	return puuids, nil
}

// This is a little confusing, because we are passing regions, but currently each region has one server
// and the server is what is stored in the matches table. So for a given region we will find the relevant
// server via the seed accounts, and then see if there are any matches from that server.
func (c *Crawler) findNextPlayer() (string, error) {
	seedAccount, err := c.seedAccount()
	if err != nil {
		return "", fmt.Errorf("error seeding account: %v", err)
	}
	server := seedAccount.Server

	// Fast path: pick a recently seen player straight from the participants table.
	puuid, err := c.Queries.NextPlayerFromServer(c.Ctx, server)
	if err == nil {
		return puuid, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("error finding next player from participants: %v", err)
	}

	// Fallback for the first run, or servers with no participant rows yet:
	// re-fetch a random saved match to get its players.
	any_matches, err := c.Queries.AnyMatchesFromServer(c.Ctx, server)
	if err != nil {
		return "", fmt.Errorf("error checking if any matches found for server: %v", err)
	}
	if !any_matches {
		fmt.Println("No matches found for server", server)
		return seedAccount.PUUID, nil
	}

	i := 0
	for i < 100 {
		match_id, err := c.Queries.RandomMatchIDFromServer(c.Ctx, server)
		if err != nil {
			return "", fmt.Errorf("error getting random match: %v", err)
		}

		puuids, err := c.extractPUUIDsFromMatch(match_id)
		if err != nil {
			return "", fmt.Errorf("error extracting PUUIDs from match: %v", err)
		}

		for _, puuid := range puuids {
			should_search, err := c.shouldSearch(puuid)
			if err != nil {
				return "", fmt.Errorf("error checking if player should be searched: %v", err)
			}
			if should_search {
				return puuid, nil
			}
		}

		i++
	}

	return "", fmt.Errorf("no new players found")
}
