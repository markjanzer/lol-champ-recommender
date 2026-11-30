# Plan: Build-split tier list

## Goal

Champion tier lists hide the fact that one champion can be several different picks depending on the build. Example: Malphite jungle has a low overall win rate because the most common build is full AP (Malignance), while a Dusk and Dawn → tank build reportedly sits around 54%. Tank Scion jungle looks similar: Sunfire beats Heartsteel.

The MVP is a personal readout:

1. **Normal tier list.** Win rate by champion and role (the baseline).
2. **First-item split.** The same board, but each row is champion + role + first completed item. "Malphite JUNGLE / Dusk and Dawn" is its own row.
3. **Biggest build gaps.** Champion/role pairs sorted by the gap between their best and worst common first item. These are the placements a normal tier list gets most wrong.

"Build" = **first completed item** for now. It's the cleanest split statistically (bought at a similar time in every game) and it covers both examples above. Groupings like AP / tank / hybrid can come later as clusters of first items.

Order of work: **get the data first**, look at the tables, then decide on DraftGap integration (see Phase 4).

## Current state of the crawler (as of commit 3507b35)

- `matches` stores only the 10 champion IDs (by slot order within each team), the winning team, version, queue and server.
- No items, roles, timelines or player IDs are saved.
- `findNextPlayer` re-requests the full details of a random saved match just to get its player IDs. That's at least one extra API call per player picked.
- Roles are implied by participant order within a team, which Riot doesn't guarantee. Use `teamPosition` instead.
- `cmd/api_crawler/main.go` prints the Riot API key to stdout (`fmt.Println(apiKey)` in the region goroutine). Remove that.
- Data in the DB is from early 2025 and many patches old. Expect to crawl fresh.
- One `RiotClient` (100 req / 2 min) per routing region (americas, asia, europe, sea). Riot applies the limit per routing value, so the four regions crawl in parallel.

## Phase 1: Store participants and first items

### Schema (`db/schema.sql`)

```sql
-- One row per player per match. Powers build analysis (first item by role)
-- and lets the crawler pick its next player without re-fetching a match.
CREATE TABLE IF NOT EXISTS participants (
  id SERIAL PRIMARY KEY,
  match_id VARCHAR(255) NOT NULL REFERENCES matches(match_id) ON DELETE CASCADE,
  participant_id INTEGER NOT NULL,          -- 1-10, matches timeline participantId
  puuid VARCHAR(255) NOT NULL,
  team VARCHAR(8) NOT NULL,                 -- 'blue' | 'red'
  team_position VARCHAR(16) NOT NULL,       -- TOP, JUNGLE, MIDDLE, BOTTOM, UTILITY ('' if unknown)
  champion_id INTEGER NOT NULL,
  win BOOLEAN NOT NULL,
  final_items INTEGER[] NOT NULL,           -- item0..item6 from match details
  -- First and second completed (legendary) items from the match timeline.
  -- NULL when the player never finished one or the timeline couldn't be fetched.
  first_item_id INTEGER,
  first_item_time_ms INTEGER,
  second_item_id INTEGER,
  second_item_time_ms INTEGER,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (match_id, participant_id)
);

CREATE INDEX IF NOT EXISTS idx_participants_champion_role ON participants(champion_id, team_position);
CREATE INDEX IF NOT EXISTS idx_participants_puuid ON participants(puuid);
CREATE INDEX IF NOT EXISTS idx_player_search_log_player ON player_search_log(player_id, search_time);
```

Store only the derived first and second items, not the raw timeline. Timelines are large and we only need a couple of values from each.

Also add `participants` to the drop list in `cmd/reset_db`.

### Queries (`go/db/queries/participants.sql`, then `sqlc generate`)

```sql
-- name: CreateParticipant :exec
INSERT INTO participants (
    match_id, participant_id, puuid, team, team_position, champion_id, win,
    final_items, first_item_id, first_item_time_ms, second_item_id, second_item_time_ms
  )
  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
  ON CONFLICT (match_id, participant_id) DO NOTHING;

-- Random recently-seen player on this server not crawled in 48h.
-- Only looks at the newest participants so the crawl stays on the current patch.
-- name: NextPlayerFromServer :one
SELECT recent.puuid FROM (
  SELECT p.puuid FROM participants p
  JOIN matches m ON m.match_id = p.match_id
  WHERE m.server_id = $1
  ORDER BY p.id DESC
  LIMIT 2000
) recent
WHERE NOT EXISTS (
  SELECT 1 FROM player_search_log l
  WHERE l.player_id = recent.puuid
  AND l.search_time > NOW() - INTERVAL '48 hours'
)
ORDER BY RANDOM()
LIMIT 1;

-- name: ChampionRoleStats :many
SELECT p.champion_id, p.team_position,
  COUNT(*)::BIGINT AS games,
  SUM(CASE WHEN p.win THEN 1 ELSE 0 END)::BIGINT AS wins
FROM participants p
JOIN matches m ON m.match_id = p.match_id
WHERE m.game_version LIKE $1 AND p.team_position <> ''
GROUP BY p.champion_id, p.team_position;

-- name: FirstItemStats :many
SELECT p.champion_id, p.team_position,
  p.first_item_id::INTEGER AS first_item_id,
  COUNT(*)::BIGINT AS games,
  SUM(CASE WHEN p.win THEN 1 ELSE 0 END)::BIGINT AS wins,
  AVG(p.first_item_time_ms)::FLOAT8 AS avg_time_ms
FROM participants p
JOIN matches m ON m.match_id = p.match_id
WHERE m.game_version LIKE $1 AND p.team_position <> '' AND p.first_item_id IS NOT NULL
GROUP BY p.champion_id, p.team_position, p.first_item_id;

-- name: ParticipantGameVersions :many
SELECT DISTINCT m.game_version FROM matches m
WHERE EXISTS (SELECT 1 FROM participants p WHERE p.match_id = m.match_id);
```

(`$1` for the patch filter is like `'16.23.%'`.)

### Riot client (`internal/api/riot.go`)

Add `MatchTimeline(matchID)` → `GET /lol/match/v5/matches/{matchId}/timeline`. That's one extra call per match, which halves matches/minute (roughly 25/min per region on a personal key).

### Item catalog (new `internal/items` package)

Load Data Dragon `item.json` for the match's patch: `https://ddragon.leagueoflegends.com/cdn/{major}.{minor}.1/data/en_US/item.json`, the same version trick as `upsert_champions.go`. Cache per version behind a mutex (four region goroutines share it). If that version 404s (brand-new patch), fall back to the newest entry in `https://ddragon.leagueoflegends.com/api/versions.json`.

An item counts as **completed** when all of these hold:
- `maps["11"]` is true (Summoner's Rift; this also drops Arena/ARAM duplicates)
- `gold.purchasable` is true and `inStore` is not false
- `from` is non-empty (built from components)
- `gold.total >= 1600` (drops starters, Doran's, support-quest upgrades)
- tags don't include `Boots`, `Consumable` or `Trinket`
- no `requiredChampion` / `requiredAlly` (drops Ornn masterworks, Kalista and Gangplank specials)
- it has no `into` **after filtering `into` to targets that are themselves purchasable SR store items**. This keeps Manamune (its upgrade Muramana isn't purchasable) and items Ornn can upgrade.

Spot-check after first run: Dusk and Dawn, Malignance, Sunfire Aegis and Heartsteel should all be completed; Long Sword, Doran's, boots and World Atlas should not.

### First-item extraction from the timeline

Walk `info.frames[].events[]` in order, per `participantId`:
- `ITEM_PURCHASED` → append `{itemId, timestamp}`.
- `ITEM_UNDO` with `beforeId != 0` (undoing a purchase) → remove the most recent purchase of `beforeId` for that participant.
- Ignore `ITEM_SOLD` / `ITEM_DESTROYED` (selling doesn't change what was bought first; components being consumed are expected).

Then filter purchases to completed items: index 0 = first item, index 1 = second item (time = purchase timestamp in ms). Put this in a pure function with unit tests against a small fixture timeline, including an undo case.

### Crawler changes (`internal/crawler/crawler.go`)

1. Extend the `Match` struct's participants with `puuid`, `participantId`, `teamPosition`, `win`, `item0`..`item6`, `gameEndedInEarlySurrender`.
2. In `createMatch`, after the arena skip:
   - Skip remakes (any participant with `gameEndedInEarlySurrender`). They distort win rates.
   - Fetch the timeline and extract first/second items. If the timeline fails, log and continue with NULLs. Don't drop the match.
   - `saveMatch` as today, then insert 10 participant rows.
3. `findNextPlayer`: try `NextPlayerFromServer` first. On `pgx.ErrNoRows`, fall back to the existing random-match approach (needed for the very first run and for servers with no participant rows yet).
4. Add `Items *items.CatalogCache` to the `Crawler` struct, created once in `cmd/api_crawler/main.go` and shared across regions.
5. Remove `fmt.Println(apiKey)` from `main.go` and the raw body print in `recentMatches`.

Existing matches without participant rows are simply ignored by the new queries.

## Phase 2: Readout (`cmd/build_tier_list`)

Flags: `--patch` (default: newest patch in `ParticipantGameVersions`), `--min-games` (default 100 for split rows), `--out` (default `../readout/build_tier_list.html`).

Steps:
1. Run `ChampionRoleStats` and `FirstItemStats` for `'{patch}.%'`.
2. Names: champions from the `champions` table, items from the Data Dragon catalog.
3. Compute and write one static HTML page (no server, no deps; a role dropdown filter in vanilla JS). Also print a short text summary to stdout.

Per row, show: games, raw win rate, a 95% interval, **adjusted win rate**, pick rate within the champion/role, and (for item rows) the delta vs the champion/role baseline plus the average first-item completion time.

Adjusted win rate pulls small samples toward a prior so a 12-game 75% row doesn't top the list:
- champion/role rows: `(wins + k·0.5) / (games + k)`
- item rows: `(wins + k·baseline_wr) / (games + k)`, where `baseline_wr` is that champion/role's win rate
- start with `k = 100` and tune by eye.

Rank by adjusted win rate. "Biggest gaps" = for each champion/role with ≥2 qualifying first items, best adjusted minus worst adjusted, sorted descending.

## Phase 3: Sanity checks before trusting the numbers

- **Who plays the build:** Off-meta builds skew toward one-tricks. Later, add a "games on this champion in our data" column per puuid, or split by that, to see how much of a gap is the player rather than the item.
- **Game state:** A fast first item means you're already winning. Compare the average completion time across items for the same champion. If the "good" item is consistently finished 2+ minutes earlier, the gap is partly a snowball effect.
- **Rank:** Match data doesn't include rank, and the crawl snowballs from the seed accounts. Fine for a personal tool. If needed later, call league-v4 for a sample of puuids.
- **Queue:** Both solo (420) and flex (440) are crawled. Consider filtering to 420 if flex premades look different.

## Phase 4 (later): DraftGap

> Superseded: we built our own helper instead of forking. See decisions 0011 and 0012 (`go/cmd/draft_helper`).

DraftGap is open source and gets matchup and synergy data from u.gg. Plan: fork it, leave its draft math alone, and add a "best first item for this champion/role" line after a pick is locked, reading a JSON file exported from the readout (`cmd/build_tier_list --json`). Decide after looking at Phase 2 output whether the build gaps are big enough to be worth it.

## Run order once implemented

```bash
cd go
sqlc generate
go run cmd/api_crawler/main.go          # leave running; ~25 matches/min/region
go run cmd/build_tier_list/main.go      # any time; writes readout/build_tier_list.html
```
