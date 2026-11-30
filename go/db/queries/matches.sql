-- name: CreateMatch :exec
INSERT INTO matches (
    match_id, 
    game_start, 
    game_version, 
    winning_team, 
    queue_id,
    server_id,
    blue_1_champion_id, 
    blue_2_champion_id, 
    blue_3_champion_id, 
    blue_4_champion_id, 
    blue_5_champion_id, 
    red_1_champion_id, 
    red_2_champion_id, 
    red_3_champion_id, 
    red_4_champion_id, 
    red_5_champion_id,
    source_puuid
  ) 
  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17) RETURNING id;

-- name: LastMatchesFromServer :many
SELECT matches.match_id FROM matches WHERE server_id = $1 ORDER BY created_at DESC LIMIT 10;

-- name: LastMatch :one
SELECT * FROM matches ORDER BY created_at DESC LIMIT 1;

-- name: AnyMatchesFromServer :one
SELECT EXISTS(SELECT 1 FROM matches WHERE server_id = $1);

-- name: MatchExists :one
SELECT EXISTS(SELECT 1 FROM matches WHERE match_id = $1);

-- name: Match :one
SELECT * FROM matches WHERE id = $1;

-- Need to cast integer due to https://github.com/sqlc-dev/sqlc/issues/3169
-- name: MatchAtPercentileID :one
SELECT id
FROM (
  SELECT id, NTILE(100) OVER (ORDER BY id) AS tile
  FROM matches
) subq
WHERE tile = $1::INTEGER
ORDER BY id DESC
LIMIT 1;

-- name: MatchIDsUpToID :many
SELECT matches.id FROM matches WHERE id <= $1;

-- name: GameVersions :many
SELECT DISTINCT game_version FROM matches;

-- name: RandomMatchIDFromServer :one
SELECT matches.match_id FROM matches WHERE server_id = $1 ORDER BY RANDOM() LIMIT 1;


-- Start time of the two newest patches seen (newest first), used to limit
-- crawling to the current and previous patch.
-- name: RecentPatchStarts :many
SELECT split_part(game_version, '.', 1)::INTEGER AS major,
  split_part(game_version, '.', 2)::INTEGER AS minor,
  MIN(game_start)::TIMESTAMP AS started
FROM matches
GROUP BY 1, 2
ORDER BY 1 DESC, 2 DESC
LIMIT 2;

-- Matches on the readout's patches by the solo tier of the player they were
-- found through. 'UNKNOWN' = no rank lookup (older matches), '' = unranked in
-- solo queue. @patterns is a list of LIKE patterns, e.g. '{16.23.%}'.
-- name: MatchRankDistribution :many
SELECT COALESCE(r.solo_tier, 'UNKNOWN')::TEXT AS tier, COUNT(*)::BIGINT AS matches
FROM matches m
LEFT JOIN LATERAL (
  SELECT pr.solo_tier FROM player_ranks pr
  WHERE pr.puuid = m.source_puuid
  ORDER BY pr.fetched_at DESC
  LIMIT 1
) r ON true
WHERE m.game_version LIKE ANY(@patterns::TEXT[])
GROUP BY 1;
