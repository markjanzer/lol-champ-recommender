---
number: 0008
title: Serve the readout over plain HTTP on port 8080, regenerated hourly
date: 2026-11-29
status: accepted
---

## Context

Mark wanted to open the readout in a browser without copying files, and approved HTTP on the VPS.

## Decision

`lol-readout-http` serves only `readout/` on 0.0.0.0:8080 with Python's `http.server`. `lol-tier-list.timer` regenerates `readout/build_tier_list.html` hourly. It's reachable at http://192.99.71.205:8080/, and on Tailscale at 100.106.115.1:8080.

## Consequences

- The page is public. It only shows aggregate win rates, with no PUUIDs.
- `http.server` isn't hardened. If that matters, restrict it to Tailscale or put a real server in front.
