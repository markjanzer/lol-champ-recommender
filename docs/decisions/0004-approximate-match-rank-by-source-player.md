---
number: 0004
title: Approximate a match's rank by the crawled player's current rank
date: 2026-11-29
status: accepted
---

## Context

Mark wanted player tiers stored now, as long as it didn't eat into the match budget. Riot only exposes **current** rank, not rank at play time, which Mark pointed out. league-v4 runs on the platform host (na1, kr, ...), which has its own 100 requests / 2 min limit. That's about 50 lookups a minute, while ranking all 10 participants would need about 210 a minute per server.

## Decision

The crawler records the current solo/flex rank of each player it visits (`player_ranks`), and each match stores `source_puuid`, the player whose match list it came from. That player's rank stands in for the match's rank, because matchmaking pairs similar MMR. This design was the agent's proposal, and Mark accepted it.

## Consequences

- One league-v4 call per crawled player, about 1/min per server, with no effect on match throughput.
- Ranks lag by up to about the patch window (two patches), since crawled games are recent.
- Matches saved before 2026-11-29 have no `source_puuid`.

## Alternatives considered

- **Rank all 10 participants:** about 4× the platform budget.
