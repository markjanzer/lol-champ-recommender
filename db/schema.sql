CREATE TABLE IF NOT EXISTS matches (
  id SERIAL PRIMARY KEY,
  match_id VARCHAR(255) NOT NULL UNIQUE,
  game_start TIMESTAMP NOT NULL,
  game_version VARCHAR(255) NOT NULL,
  winning_team VARCHAR(255) NOT NULL,
  queue_id INTEGER NOT NULL,
  server_id VARCHAR(255) NOT NULL,
  red_1_champion_id INTEGER NOT NULL,
  red_2_champion_id INTEGER NOT NULL,
  red_3_champion_id INTEGER NOT NULL,
  red_4_champion_id INTEGER NOT NULL,
  red_5_champion_id INTEGER NOT NULL,
  blue_1_champion_id INTEGER NOT NULL,
  blue_2_champion_id INTEGER NOT NULL,
  blue_3_champion_id INTEGER NOT NULL,
  blue_4_champion_id INTEGER NOT NULL,
  blue_5_champion_id INTEGER NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS champions (
  id SERIAL PRIMARY KEY,
  name VARCHAR(255) NOT NULL,
  api_id INTEGER UNIQUE NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS player_search_log (
  id SERIAL PRIMARY KEY,
  player_id VARCHAR(255) NOT NULL CHECK (player_id <> ''),
  search_time TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS champion_stats (
  id SERIAL PRIMARY KEY,
  data JSONB NOT NULL,
  last_match_id INTEGER NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_match_id ON matches(match_id);
CREATE INDEX IF NOT EXISTS idx_match_server_id ON matches(server_id);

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

-- The player whose match list a match was found through. Their rank at crawl
-- time (player_ranks) approximates the match's rank, since matchmaking pairs
-- similar MMR. NULL for matches saved before this column existed.
ALTER TABLE matches ADD COLUMN IF NOT EXISTS source_puuid VARCHAR(255);

-- A player's rank when the crawler visited them (league-v4). Riot only exposes
-- current rank, so this is "rank around when these games were played".
-- Tier/division are '' and LP 0 when unranked in that queue.
CREATE TABLE IF NOT EXISTS player_ranks (
  id SERIAL PRIMARY KEY,
  puuid VARCHAR(255) NOT NULL,
  solo_tier VARCHAR(16) NOT NULL,           -- IRON..CHALLENGER
  solo_division VARCHAR(4) NOT NULL,        -- I..IV ('' for master+)
  solo_lp INTEGER NOT NULL,
  flex_tier VARCHAR(16) NOT NULL,
  flex_division VARCHAR(4) NOT NULL,
  flex_lp INTEGER NOT NULL,
  fetched_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_player_ranks_puuid ON player_ranks(puuid, fetched_at);
