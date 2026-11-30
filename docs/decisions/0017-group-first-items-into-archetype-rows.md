---
number: 0017
title: Report builds as one row per item archetype (planned, LOL-7)
date: 2026-11-30
status: accepted
---

## Context

Decision 0001 splits builds by exact first completed item. Mark pointed out that some items are close substitutes and should count as the same build: Sunfire Aegis and Hollow Radiance (you go the MR one when the lane needs it), Heartsteel and Titanic Hydra on Sion, and Youmuu's Ghostblade and Profane Hydra for lethality Sion. Splitting them leaves each row with a smaller sample. Grouping them should give bigger samples and better results.

Not built yet. Tracked in LOL-7.

## Decision

When we build it, the readout shows **one row per archetype** (a group of similar first items) instead of one row per item. Mark picked this.

How items get grouped is still open. What's settled:

- The grouping has to be per champion. The same item can be a different build on different champions.
- It has to be refreshed every patch, as items change.
- Mark's idea: a model that groups a champion's items by build type, with runes as a strong hint (a bruiser build often goes Press the Attack, though not always).

## Consequences

- Real differences inside a group get hidden. For example, Hollow Radiance is probably bought into AP lanes, so part of its win rate comes from the matchup.
- If the grouping uses win rate as an input, the group win rates come out biased. The agent suggested grouping on what players build (runes, other items) and only then measuring win rate.

## Alternatives considered

- Keep one row per item, but shrink each item's win rate toward its archetype's instead of toward 50%. The agent suggested this. Mark chose archetype rows.
- Archetype rows with the items listed underneath.
