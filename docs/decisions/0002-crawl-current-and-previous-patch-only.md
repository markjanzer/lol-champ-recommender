---
number: 0002
title: Crawl only the current and previous patch
date: 2026-11-29
status: accepted
---

## Context

Rate limits are fixed (100 requests / 2 min per region, the same for the personal key as the dev key), and the crawler already used about 90% of them. About 13% of matches crawled were from older patches that the readout ignores. Mark agreed to current-patch-only and asked for the last *two* patches: if the crawler starts on patch day, one patch wouldn't have much data yet. He said he was fine either way.

## Decision

The match list is requested with `startTime` = when the previous patch started, taken from the earliest `game_start` of that patch in our data. It's capped at 35 days back in case the "previous" patch is an old straggler, and refreshed every 10 minutes. Matches older than the previous patch are skipped on save. See `go/internal/crawler/patches.go`.

## Consequences

- Data for older patches stops growing. The readout only looks at one patch anyway.
- On a fresh database with one patch, the window falls back to 14 days.
