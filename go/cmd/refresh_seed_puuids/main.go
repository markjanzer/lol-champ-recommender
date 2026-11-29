// Refreshes the PUUIDs in config/seed_accounts.json for the current API key.
//
// Riot encrypts PUUIDs per application, so PUUIDs saved under one key fail with
// "400 Exception decrypting" under another. Run this after switching keys.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"

	"lol-champ-recommender/internal/api"

	"github.com/joho/godotenv"
)

const seedPath = "config/seed_accounts.json"

type seedAccount struct {
	Server   string `json:"server"`
	PUUID    string `json:"puuid"`
	Username string `json:"username"`
}

func main() {
	if err := godotenv.Load("../.env"); err != nil {
		log.Fatal("Error loading .env file")
	}
	ctx := context.Background()

	data, err := os.ReadFile(seedPath)
	if err != nil {
		log.Fatal(err)
	}
	var seeds map[string]seedAccount
	if err := json.Unmarshal(data, &seeds); err != nil {
		log.Fatal(err)
	}

	for region, seed := range seeds {
		gameName, tagLine, ok := strings.Cut(seed.Username, "#")
		if !ok {
			log.Fatalf("%s: username %q is not a Riot ID (name#tag)", region, seed.Username)
		}
		// account-v1 only serves americas, asia and europe; SEA accounts resolve via asia.
		accountRegion := region
		if region == "sea" {
			accountRegion = "asia"
		}
		client, err := api.NewRiotClient(os.Getenv("RIOT_API_KEY"), accountRegion, ctx)
		if err != nil {
			log.Fatal(err)
		}
		body, err := client.AccountByRiotID(url.PathEscape(gameName), url.PathEscape(tagLine))
		if err != nil {
			// Riot IDs can change. Keep going so the other regions still get refreshed.
			fmt.Fprintf(os.Stderr, "%s (%s): %v (update the username in %s and rerun)\n", region, seed.Username, err, seedPath)
			continue
		}
		var account struct {
			PUUID string `json:"puuid"`
		}
		if err := json.Unmarshal(body, &account); err != nil {
			log.Fatal(err)
		}
		seed.PUUID = account.PUUID
		seeds[region] = seed
		fmt.Printf("%s: %s refreshed\n", region, seed.Username)
	}

	out, err := json.MarshalIndent(seeds, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(seedPath, append(out, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}
