# Lol Champ Recommender
This takes the current ally and enemy champions and recommends champions to play.

## Organization
`/go`  populates the database with matches, and generates the champion_stats data that is used by the statistical model.

`/python` validates the the model accuracy by looking at full matches and their results and using the models to predict the winner. This has several currently defunct machine learning models.

`/next` is the website.

## Usage
To run go commands, navigate to the go directory and run
```bash
go run cmd/<command>/main.go
```

To run a python model, navigate to the python directory and run
```bash
pipenv run python3 -m lolrecommender.models.<model_name>
```

## Updating the website's data
```bash
cd go
go run cmd/api_crawler/main.go # Run this for however long to seed data
go run cmd/create_champion_stats/main.go
go run cmd/write_json_to_next/main.go
git push # Automatically triggers a vercel deploy if pushing to main branch
```

## Go commands
These are largely internal notes for me to keep track of what I'm doing.

**create_champions**
This reads from a online file and creates the champions with a name and a api id.

**api_crawler**
This crawls the API for new matches and saves them.

It keeps track of which players have been crawled and how recently. Will crawl them again after 21 days.
It starts searching for new players to crawl from the existing saved matches. If there is none then it uses a seed player from the seed_accounts.json file.
When it finds a player it iterates over its past matches and saves them. They look like this:
```
type CreateMatchParams struct {
	MatchID         string
	GameStart       pgtype.Timestamp
	GameVersion     string
	WinningTeam     string
	Blue1ChampionID int32
	Blue2ChampionID int32
	Blue3ChampionID int32
	Blue4ChampionID int32
	Blue5ChampionID int32
	Red1ChampionID  int32
	Red2ChampionID  int32
	Red3ChampionID  int32
	Red4ChampionID  int32
	Red5ChampionID  int32
}
```
Right now only ranked matches are saved, and only from the current and previous patch (worked out from the patches already in the database, and refreshed every 10 minutes).

For every match it also saves one `participants` row per player (role, win, final items, and first/second completed item from the match timeline).
When it visits a player it records their current solo/flex rank in `player_ranks` (league-v4, which has its own rate limit separate from match-v5), and stores that player as the match's `source_puuid`. Riot only exposes current rank, so this approximates the rank of the games.


**create_champion_stats**
This reads all of the existing matches and creates a new ChampionStats object.
The jsonb of this object looks like this:
```
{
  01: {
    Matchups: {
      02: {
        Wins: 10,
        Games: 20
      },
      03: {...}
    },
    Synergies: {
      02: {
        Wins: 10,
        Games: 20
      },
      03: {...}
    }
  }
}
```


**champ_recommender**
This reads from the last champion stats object.
It looks at all of the selected champions (with and against) and then (right now) it average the winrates for all synergies and matchups to determine the winrate for the given champion with this composition.
For each champion it returns the overall averaged winrate, and then the synergies and matchups with their winrates.

**reset_db**
This drops all of the tables and creates new ones (except for champions)

**write_json_to_next**
This writes the champions and champion_stats to the nextjs data folder to be used by the website.

**refresh_seed_puuids**
Riot encrypts PUUIDs per API key, so PUUIDs saved under one key fail with "400 Exception decrypting" under another.
After switching keys, run this to look up the seed accounts by Riot ID and rewrite their PUUIDs in `config/seed_accounts.json`.
If a seed's Riot ID has changed, update its `username` and rerun.

**build_tier_list**
Writes `readout/build_tier_list.html`: win rates by champion and role, split by first completed item, plus the biggest gaps between builds. Flags: `--patch`, `--min-games`, `--k`, `--out`.
Also writes `readout/draft_stats.json` for the draft helper (`--json`, `--json-min-games`), and `readout/draft_matchups.json` with matchup and duo counts over the current and previous patch (`--matchups-json`, `--matchups-min-games`, `--matchups-patches`).

**draft_helper**
Runs on the PC with League. It reads champ select from the League client and shows our win rate and best first items for every pick, in a local browser page (http://127.0.0.1:7878/). Stats come from `draft_stats.json` on the VPS. It also ranks champions to pick for your role, from `draft_matchups.json` (model in `internal/suggest`, decision 0013).
```bash
GOOS=windows GOARCH=amd64 go build -o draft_helper.exe ./cmd/draft_helper
```
Flags: `--stats-url`, `--matchups-url`, `--addr`, `--lockfile` (if the client isn't found), `--no-browser`, and `--lcu-url`/`--lcu-password` for testing against a fake client.
