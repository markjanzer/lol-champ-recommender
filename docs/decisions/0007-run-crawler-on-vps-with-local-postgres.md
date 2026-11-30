---
number: 0007
title: Run the crawler on the VPS with a local Postgres, under systemd
date: 2026-11-29
status: accepted
---

## Context

Mark wanted the always-on VPS, not his laptop, to run the crawler.

## Decision

- Postgres 18 runs as the user service `lol-postgres` on localhost:54329, with data in `~/.local/share/lol-postgres`. Its binaries came from the embedded-postgres builds, because there's no sudo.
- The crawler runs as `lol-crawler` (rebuilt on start, restarts on failure). Lingering is on, so services survive logout and reboot.
- The key is a **personal API key**, so it doesn't expire. `.env` is gitignored and mode 600.

## Consequences

- The data lives on the VPS only. Nothing backs it up yet.
- PUUIDs are encrypted per API key. Switching keys means running `cmd/refresh_seed_puuids` and re-fetching stored PUUIDs (see README).
