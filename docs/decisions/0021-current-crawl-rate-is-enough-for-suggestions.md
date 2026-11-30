---
number: 0021
title: The current crawl rate is enough for pick suggestions; no more keys or regions
date: 2026-11-30
status: accepted
---

## Context

LOL-5 was left open on "decide how much data is enough, and scale the crawl to get there". When it was written, 16.23 had ~23k matches. On 2026-11-30 it had ~67k, and the crawler was adding ~5,700 matches an hour (~135k a day) with no changes.

Matchup pairs are the thin part. Pairs grow in proportion to matches, so we projected from 16.23's pairs (champion and role against an enemy champion). The table gives the share of pairs you'd actually meet in a draft (weighted by how often they occur) that have 200+ games, which is PairK (0013):

| matches | pairs with 200+ games, draft-weighted |
|---|---|
| 67k (today) | 29% |
| 135k (~1 day) | 56% |
| 500k (~4 days) | 88% |
| 1M (~1 week) | 94% |
| 1.9M (~2 weeks, one patch) | 97% |

## Decision

Don't add API keys or regions. Mark (2026-11-30): "I don't think that it will be inhibiting if I get 135K matches a day. We're gonna have plenty of data."

Mark also accepted the scoring settings the agent picked in 0013 and 0015 ("I generally trust you"): shrinking small samples toward average, the 100-game minimum for suggested champions, and pooling two patches for matchups ("very reasonable"). Pooling more patches may be worth it later, "but I just don't think that point is now."

## Consequences

- For the first few days of a patch, most matchup effects are still mostly shrunk away. The pooled previous patch (0014) fills in some of that.
- The settings are still `suggest.DefaultOptions`, so revisiting them means a new helper .exe.
