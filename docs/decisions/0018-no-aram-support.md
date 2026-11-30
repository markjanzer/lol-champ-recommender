---
number: 0018
title: No ARAM or ARAM Mayhem pick suggestions
date: 2026-11-30
status: accepted
---

## Context

Mark asked whether the draft helper could suggest picks for ARAM Mayhem. We probed match-v5 with the personal key: `queue=2400` (ARAM: Mayhem in Riot's queues.json) returned no matches for about a dozen crawled NA players, even players with 24–83 regular ARAM (450) games in their last 100. A fan wiki (NamuWiki) also says Mayhem isn't in the public Match API. Regular ARAM matches are returned normally.

## Decision

Not pursued, and no issue was filed. Mayhem data doesn't appear to be available through match-v5. Regular ARAM data is, but Mark: "I don't play regular aram so I don't think we need to do this."

## Consequences

- The crawler stays on `type=ranked`.
- If Riot starts serving queue 2400 in match-v5, this is worth revisiting.
