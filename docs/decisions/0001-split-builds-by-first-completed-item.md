---
number: 0001
title: Define a "build" as the first completed item
date: 2026-11-29
status: accepted
---

## Context

From `docs/build-tier-list-plan.md` (Mark's plan, commit ca2ea8a). A tier list hides that one champion can be several different picks depending on the build, for example AP vs Dusk and Dawn → tank Malphite jungle, or Sunfire vs Heartsteel tank Scion.

## Decision

A build is the **first completed item**. The plan's reasons: it's the cleanest split statistically, because it's bought at about the same point in every game, and it covers both examples. "Completed" is defined in `go/internal/items` (Summoner's Rift, purchasable, built from components, ≥1600 gold, not boots, consumables or trinkets, not champion-specific, and no purchasable upgrade).

## Consequences

- Each participant stores `first_item_id`/`second_item_id` from the match timeline, which costs an extra API call per match.
- Groupings like AP / tank / hybrid can come later as clusters of first items.

## Alternatives considered

- Full item sets or archetype clusters: deferred by the plan.
