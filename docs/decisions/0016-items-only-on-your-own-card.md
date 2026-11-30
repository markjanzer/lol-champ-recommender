---
number: 0016
title: The draft helper only shows first items for your own pick
date: 2026-11-30
status: accepted
---

## Context

Mark: "The recommended items for your allies is interesting, but effectively, it's not really that important... maybe we could just start by removing the items for everybody except for you."

## Decision

Allies' and enemies' cards show the champion, role and win rate in the role. Only the local player's card shows the first-item table. The suggestions show one build per candidate (0015).

## Consequences

The page is shorter, so the suggestions sit higher. The item data for everyone is still in `/api/state` if we want it back.
