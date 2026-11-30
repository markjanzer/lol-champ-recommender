---
number: 0020
title: The readout includes the previous patch until the newest has 20,000 matches
date: 2026-11-30
status: accepted
---

## Context

`build_tier_list` showed only the newest patch, so on patch day the page switched to a patch with almost no games (LOL-3). The crawl keeps the current and previous patch (0002), so the data was already there. The ticket allowed either an automatic games threshold or a flag like `--patches 2`. Mark asked for the work but didn't pick between them or set a threshold. The choices below were the agent's.

## Decision

- Automatic by default. While the newest patch has fewer than `--pool-below` matches (default 20,000), the readout also includes the patch before it that has data. After that it shows the newest patch alone. `--patches N` forces N patches.
- 20,000 is about 3.5 hours of crawling at the 2026-11-30 rate (~5,700 matches an hour). It was a guess, meant to be tuned.
- The pooled games are added up as they are. Older-patch games are not down-weighted.
- The page header says "Patches 16.24 + 16.23" and adds a line explaining why the older patch is in.
- `draft_stats.json` uses the same patches, so the draft helper is useful on patch day too. Its `patch` field becomes the display label ("16.24 + 16.23"), so existing helper builds show it with no new .exe. A new `patches` list holds the patches themselves.
- Item names come from the newest patch, falling back to the older patch for items that were removed.
- `draft_matchups.json` keeps its own `--matchups-patches 2` (0014) and always pools two patches.

## Consequences

- For a few hours after a patch, rows mix old and new balance. A champion that was changed a lot reads closer to its old win rate until the new patch passes 20,000 matches.
- When the newest patch passes the threshold, the page drops to one patch and match counts fall at the next hourly run.

## Alternatives considered

- A flag only (`--patches 2`). It would need someone to change the timer on patch day and change it back later.
- Weighting the previous patch's games down. Simpler to leave out until we see it matter.
