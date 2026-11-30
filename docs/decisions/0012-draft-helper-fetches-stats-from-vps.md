---
number: 0012
title: The draft helper fetches its stats as JSON from the public readout server
date: 2026-11-30
status: accepted
---

## Context

The helper runs on Mark's PC, and the data lives in the VPS Postgres. The options were to fetch a JSON file from the VPS or to bundle one into the .exe. Mark chose to fetch it from the VPS. He didn't give a reason.

## Decision

`build_tier_list` also writes `readout/draft_stats.json` (`--json`, format in `internal/draftstats`). The hourly `lol-tier-list.timer` regenerates it, and `lol-readout-http` serves it on :8080 (see 0008). The helper fetches it at startup and every 30 minutes.

The JSON uses its own lower threshold, `--json-min-games` (default 30, versus 100 for the HTML), because the helper shows the game count next to each number. That threshold was the agent's choice.

## Consequences

- The file is public, like the readout. It holds aggregate stats only, no PUUIDs.
- If the VPS is down, the helper still shows picks but no stats.
