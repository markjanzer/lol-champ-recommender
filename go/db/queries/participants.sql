-- name: CreateParticipant :exec
INSERT INTO participants (
    match_id, participant_id, puuid, team, team_position, champion_id, win,
    final_items, first_item_id, first_item_time_ms, second_item_id, second_item_time_ms
  )
  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
  ON CONFLICT (match_id, participant_id) DO NOTHING;

-- Random recently-seen player on this server not crawled in 48h.
-- Only looks at the newest participants so the crawl stays on the current patch.
-- search_time is a TIMESTAMP (no tz) written with CURRENT_TIMESTAMP, so compare
-- against LOCALTIMESTAMP to stay in the same time zone.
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
  AND l.search_time > LOCALTIMESTAMP - INTERVAL '48 hours'
)
ORDER BY RANDOM()
LIMIT 1;

-- @patterns is a list of LIKE patterns for the readout's patches, e.g.
-- '{16.23.%}' or '{16.24.%,16.23.%}' right after a patch.
-- name: ChampionRoleStats :many
SELECT p.champion_id, p.team_position,
  COUNT(*)::BIGINT AS games,
  SUM(CASE WHEN p.win THEN 1 ELSE 0 END)::BIGINT AS wins
FROM participants p
JOIN matches m ON m.match_id = p.match_id
WHERE m.game_version LIKE ANY(@patterns::TEXT[]) AND p.team_position <> ''
GROUP BY p.champion_id, p.team_position;

-- @patterns as for ChampionRoleStats.
-- name: FirstItemStats :many
SELECT p.champion_id, p.team_position,
  p.first_item_id::INTEGER AS first_item_id,
  COUNT(*)::BIGINT AS games,
  SUM(CASE WHEN p.win THEN 1 ELSE 0 END)::BIGINT AS wins,
  AVG(p.first_item_time_ms)::FLOAT8 AS avg_time_ms
FROM participants p
JOIN matches m ON m.match_id = p.match_id
WHERE m.game_version LIKE ANY(@patterns::TEXT[]) AND p.team_position <> '' AND p.first_item_id IS NOT NULL
GROUP BY p.champion_id, p.team_position, p.first_item_id;

-- Matches per full game version, counting only matches with participant data.
-- name: ParticipantGameVersions :many
SELECT m.game_version, COUNT(*)::BIGINT AS matches FROM matches m
WHERE EXISTS (SELECT 1 FROM participants p WHERE p.match_id = m.match_id)
GROUP BY m.game_version;

-- Draft helper matchups and duos (draft_matchups.json). @patterns is a list of
-- LIKE patterns for the patches to pool, e.g. '{16.23.%,16.22.%}'.

-- Games and wins per champion and role, over the pooled patches.
-- name: PooledChampionRoleStats :many
SELECT p.champion_id, p.team_position,
  COUNT(*)::BIGINT AS games,
  SUM(CASE WHEN p.win THEN 1 ELSE 0 END)::BIGINT AS wins
FROM participants p
JOIN matches m ON m.match_id = p.match_id
WHERE m.game_version LIKE ANY(@patterns::TEXT[]) AND p.team_position <> ''
GROUP BY p.champion_id, p.team_position;

-- Champion in a role against an enemy champion in any role (enemy roles are
-- unknown in champ select). Wins are the first champion's.
-- name: MatchupStats :many
SELECT a.champion_id, a.team_position,
  b.champion_id AS other_champion_id,
  COUNT(*)::BIGINT AS games,
  SUM(CASE WHEN a.win THEN 1 ELSE 0 END)::BIGINT AS wins
FROM participants a
JOIN participants b ON b.match_id = a.match_id AND b.team <> a.team
JOIN matches m ON m.match_id = a.match_id
WHERE m.game_version LIKE ANY(@patterns::TEXT[]) AND a.team_position <> ''
GROUP BY a.champion_id, a.team_position, b.champion_id
HAVING COUNT(*) >= @min_games::BIGINT;

-- Champion in a role with an allied champion in any role.
-- name: DuoStats :many
SELECT a.champion_id, a.team_position,
  b.champion_id AS other_champion_id,
  COUNT(*)::BIGINT AS games,
  SUM(CASE WHEN a.win THEN 1 ELSE 0 END)::BIGINT AS wins
FROM participants a
JOIN participants b ON b.match_id = a.match_id AND b.team = a.team AND b.participant_id <> a.participant_id
JOIN matches m ON m.match_id = a.match_id
WHERE m.game_version LIKE ANY(@patterns::TEXT[]) AND a.team_position <> ''
GROUP BY a.champion_id, a.team_position, b.champion_id
HAVING COUNT(*) >= @min_games::BIGINT;
