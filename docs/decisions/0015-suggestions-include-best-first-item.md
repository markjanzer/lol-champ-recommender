---
number: 0015
title: Pick suggestions add the champion's best first item; candidates need 100 games
date: 2026-11-30
status: accepted
---

## Context

Mark, on seeing v1 of the suggestions (0013): the point of the project is that a champion's overall win rate hides its builds. "Let's say typically Malphite wins 50% of the time. Against these champions, it wins 49% of the time. With the Dusk and Dawn item, it wins 54% of the time. So we round down the 54 to 53, and thus Malphite becomes a good recommendation. This is the core logic that DraftGap is missing, where it will never recommend me Malphite because people play bad Malphite builds."

He also agreed to only suggest champions with at least 100 games in the role. At 30, off-role picks with ~110–300 games (Morgana and Tryndamere mid) topped the list.

## Decision

- Each candidate's score adds its best first item's delta: that item's adjusted win rate minus the champion's win rate in the role, from `draft_stats.json`. The suggestion names that item, e.g. "Vladimir · Cosmic Drive +7.0". This only happens if some item's delta is positive. Otherwise the candidate shows "any build" and its score is unchanged.
- Matchup and duo deltas stay per champion, not per build (0013).
- `suggest.DefaultOptions.MinGames` goes from 30 to 100.

## Consequences

- Taking the best of several items favors whichever one got lucky. The item rows are already shrunk toward the champion's win rate (k=100) and need 30 games, which limits it but doesn't remove it.
- The item delta comes from the current patch (`draft_stats.json`). Base and pair deltas pool two patches (0014).
- The advanced version, matchups per build (does Dusk and Dawn Malphite do better into this comp than AP Malphite?), needs far more games. It's filed separately.
- 0013 is still the model for base and pairs. Only its 30-game minimum is replaced.
