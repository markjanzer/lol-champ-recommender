---
number: 0011
title: Build the draft helper from scratch as a Go .exe with a local browser page
date: 2026-11-30
status: partly superseded by 0019
---

## Context

LOL-1: Mark wants his own DraftGap-style helper that runs during champ select. Phase 4 of `docs/build-tier-list-plan.md` planned a fork of DraftGap. The ticket weighed that against building from scratch, which Mark thought "might be the easier place to start".

Checked on 2026-11-30: DraftGap is MIT now. It's a Bun/SolidJS/Tauri monorepo. Its matchup and duo stats now come from scraping lolalytics (not u.gg as the plan says), served from DraftGap's own bucket. Reading the draft from the client is a small part of it: find `LeagueClientUx`, take `--app-port` and `--remoting-auth-token`, and GET `lol-champ-select/v1/session` on 127.0.0.1.

On scope, Mark chose "build data now, recommender later": v1 shows our win rate and first-item stats for each picked champion. Pick suggestions from our own matchup/synergy data come later (there's too little data for them today: ~23k matches on 16.23).

On tech, Mark asked whether a Go .exe could work with the client. Since it can, he took it as "a good first initial pass, and then I could decide between Electron and Tauri."

## Decision

- Build from scratch, don't fork DraftGap. No DraftGap code or data is used.
- `go/cmd/draft_helper`: one Go binary, cross-compiled to Windows from the VPS. It reads champ select through `internal/lcu` and serves a page on `127.0.0.1:7878` that it opens in the default browser.
- These details were the agent's choice:
  - The page is a browser tab, not a window.
  - Credentials come from the process command line first, then the lockfile.
  - Enemy roles (and allies with no assigned position) use the champion's most-played role in our data, marked with `~`.
  - An ally with an assigned role but no data for it shows "not enough games" rather than another role's numbers.

## Consequences

- No installer, no always-on-top window and no overlay. If that matters, the Electron vs Tauri choice is still open. The page and `/api/state` can carry over to either.
- Windows SmartScreen will probably warn on first run, because the .exe is unsigned.
- Only Mark can test against a real client. On the VPS it's tested with a fake TLS server (`--lcu-url`).
- The plan's Phase 4 "fork DraftGap" is not being followed.
