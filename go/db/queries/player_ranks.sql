-- name: CreatePlayerRank :exec
INSERT INTO player_ranks (puuid, solo_tier, solo_division, solo_lp, flex_tier, flex_division, flex_lp)
VALUES ($1, $2, $3, $4, $5, $6, $7);
