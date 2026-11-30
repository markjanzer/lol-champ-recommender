---
number: 0014
title: Matchup and duo counts go in a separate draft_matchups.json, pooled over two patches
date: 2026-11-30
status: accepted
---

## Context

The pick suggestions (0013) need per-pair counts that `draft_stats.json` (0012) doesn't have. The session brief asked for them to be computed in the existing `build_tier_list` run, so the hourly `lol-tier-list.timer` picks them up with no systemd changes. It also asked for a separate file of reasonable size that the helper can do without, and left pooling patches to the agent. Whether to pool two patches was also an open question on LOL-5.

Mark hasn't weighed in on these details. The choices below were the agent's.

## Decision

- `build_tier_list` writes `readout/draft_matchups.json` (`--matchups-json`, format `draftstats.Matchups`) next to `draft_stats.json`. The helper fetches it from `--matchups-url` on the same schedule. Either file works without the other: without matchups there are no suggestions, and without stats the suggestions still show (they carry their own champion names).
- The file holds raw games and wins, not win rates, so the scoring can change without touching the data side. Per champion and role it has its own record, plus `vs` and `with` lists of `[other champion, games, wins]`. Keys are short (`c`, `r`, `n`, `w`, `vs`, `with`).
- It pools the current patch and the one before it that has data (`--matchups-patches 2`). The crawl only keeps those two (0002) anyway. Right after a patch, the new one has very few games, and pair effects should move less between patches than base win rates do. Today pooling adds 16.22's ~2k matches to 16.23's ~24k.
- Pairs under 10 games are left out (`--matchups-min-games 10`). With PairK 200, a 9-game pair can move a score by about 2 points at most.
- The suggestion's `base` comes from this pooled file, not from `draft_stats.json`'s current-patch-only rate, so the two numbers on the page can differ slightly.

## Consequences

- On 2026-11-30 the file is ~660 KB (~200 KB gzipped) with ~56k pairs. `python3 -m http.server` doesn't gzip, so the helper downloads it in full every 30 minutes. It grows with the data, up to roughly 2 MB when every pair passes the threshold. Raising `--matchups-min-games` is the knob if that matters.
- The self-join over `participants` takes about 3 seconds on today's data, inside the hourly run.
- The file is public, like the readout (0008). It holds aggregate counts only.
