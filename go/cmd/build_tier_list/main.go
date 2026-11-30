// Writes the build-split tier list as a static HTML page.
//
// Also writes the draft helper's stats JSON and its matchup/duo JSON (see
// internal/draftstats).
//
//	go run cmd/build_tier_list/main.go [--patch 16.23] [--min-games 100] [--k 100] [--out ../readout/build_tier_list.html]
//	    [--json ../readout/draft_stats.json] [--json-min-games 30]
//	    [--matchups-json ../readout/draft_matchups.json] [--matchups-min-games 10] [--matchups-patches 2]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"lol-champ-recommender/db"
	"lol-champ-recommender/internal/database"
	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/items"
	"lol-champ-recommender/internal/tierlist"
	"lol-champ-recommender/internal/version"
)

func main() {
	patch := flag.String("patch", "", "patch as major.minor, e.g. 16.23 (default: newest patch with participant data)")
	minGames := flag.Int64("min-games", 100, "minimum games for a row to be shown")
	k := flag.Float64("k", 100, "prior strength (in games) for adjusted win rate")
	out := flag.String("out", "../readout/build_tier_list.html", "output HTML path")
	jsonOut := flag.String("json", "../readout/draft_stats.json", "draft helper stats JSON path (empty to skip)")
	jsonMinGames := flag.Int64("json-min-games", 30, "minimum games for a row in the draft helper JSON")
	matchupsOut := flag.String("matchups-json", "../readout/draft_matchups.json", "draft helper matchup/duo JSON path (empty to skip)")
	matchupsMinGames := flag.Int64("matchups-min-games", 10, "minimum games for a matchup or duo pair in the matchup JSON")
	matchupsPatches := flag.Int("matchups-patches", 2, "how many patches to pool for the matchup JSON (--patch and the ones before it that have data)")
	flag.Parse()

	ctx := context.Background()
	dbConn, err := database.Initialize(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer dbConn.Close(ctx)
	q := dbConn.Queries

	versions, err := q.ParticipantGameVersions(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if *patch == "" {
		latest, err := version.GetLatest(versions)
		if err != nil {
			log.Fatalf("no participant data yet: %v", err)
		}
		*patch = fmt.Sprintf("%d.%d", latest.Major, latest.Minor)
	}
	pattern := *patch + ".%"

	roleStats, err := q.ChampionRoleStats(ctx, pattern)
	if err != nil {
		log.Fatal(err)
	}
	itemStats, err := q.FirstItemStats(ctx, pattern)
	if err != nil {
		log.Fatal(err)
	}

	champions, err := q.AllChampions(ctx)
	if err != nil {
		log.Fatal(err)
	}
	champNames := make(map[int32]string, len(champions))
	for _, c := range champions {
		champNames[c.ApiID] = c.Name
	}
	champName := func(id int32) string {
		if n, ok := champNames[id]; ok {
			return n
		}
		return fmt.Sprintf("Champion %d", id)
	}

	catalog, err := items.NewCatalogCache().ForGameVersion(*patch + ".0.0")
	if err != nil {
		log.Fatalf("loading item names: %v", err)
	}
	itemName := func(id int32) string { return catalog.Name(int(id)) }

	report := tierlist.Build(*patch, roleStats, itemStats, champName, itemName,
		tierlist.Options{MinGames: *minGames, K: *k})

	rankRows, err := q.MatchRankDistribution(ctx, pattern)
	if err != nil {
		log.Fatal(err)
	}
	report.Ranks = tierlist.RankShares(rankRows)

	if err := os.MkdirAll(filepath.Dir(*out), 0755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := tierlist.RenderHTML(f, report); err != nil {
		f.Close()
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}

	printSummary(report)
	abs, _ := filepath.Abs(*out)
	fmt.Printf("\nWrote %s\n", abs)

	if *jsonOut != "" {
		jsonReport := tierlist.Build(*patch, roleStats, itemStats, champName, itemName,
			tierlist.Options{MinGames: *jsonMinGames, K: *k})
		stats := tierlist.DraftStats(jsonReport, champNames, time.Now())
		if err := writeJSON(*jsonOut, stats); err != nil {
			log.Fatal(err)
		}
		abs, _ := filepath.Abs(*jsonOut)
		fmt.Printf("Wrote %s (%d champion/role rows)\n", abs, len(stats.ChampRoles))
	}

	if *matchupsOut != "" {
		patches, err := tierlist.PoolPatches(versions, *patch, *matchupsPatches)
		if err != nil {
			log.Fatal(err)
		}
		m, err := buildMatchups(ctx, q, patches, champNames, *matchupsMinGames)
		if err != nil {
			log.Fatal(err)
		}
		if err := writeJSON(*matchupsOut, m); err != nil {
			log.Fatal(err)
		}
		var pairs int
		for _, r := range m.Rows {
			pairs += len(r.Vs) + len(r.With)
		}
		abs, _ := filepath.Abs(*matchupsOut)
		fmt.Printf("Wrote %s (patches %v, ~%d matches, %d champion/role rows, %d pairs)\n", abs, patches, m.Matches, len(m.Rows), pairs)
	}
}

func buildMatchups(ctx context.Context, q *db.Queries, patches []string, champNames map[int32]string, minGames int64) (draftstats.Matchups, error) {
	patterns := tierlist.LikePatterns(patches)
	roles, err := q.PooledChampionRoleStats(ctx, patterns)
	if err != nil {
		return draftstats.Matchups{}, err
	}
	vs, err := q.MatchupStats(ctx, db.MatchupStatsParams{Patterns: patterns, MinGames: minGames})
	if err != nil {
		return draftstats.Matchups{}, err
	}
	with, err := q.DuoStats(ctx, db.DuoStatsParams{Patterns: patterns, MinGames: minGames})
	if err != nil {
		return draftstats.Matchups{}, err
	}
	return tierlist.DraftMatchups(patches, roles, vs, with, champNames, minGames, time.Now()), nil
}

// writeJSON writes via a temp file and rename so the HTTP server never serves
// a half-written file.
func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func printSummary(r tierlist.Report) {
	fmt.Printf("Patch %s: ~%d matches, %d champion/role rows, %d first-item rows (min %d games)\n",
		r.Patch, r.Matches, len(r.ChampRoles), len(r.Items), r.MinGames)

	if len(r.Ranks) > 0 {
		fmt.Print("Sample by rank:")
		for _, rs := range r.Ranks {
			fmt.Printf(" %s %.0f%%", rs.Tier, rs.Share*100)
		}
		fmt.Println()
	}

	if len(r.Gaps) == 0 {
		fmt.Println("No build gaps yet (need two first items over the minimum for the same champion/role).")
		return
	}
	fmt.Println("\nBiggest build gaps:")
	for i, g := range r.Gaps {
		if i == 10 {
			break
		}
		fmt.Printf("  %+5.1f  %-14s %-8s %s %.1f%% (%d) vs %s %.1f%% (%d)\n",
			g.Gap*100, g.Champion, g.Role,
			g.Best.Item, g.Best.Adjusted*100, g.Best.Games,
			g.Worst.Item, g.Worst.Adjusted*100, g.Worst.Games)
	}
}
