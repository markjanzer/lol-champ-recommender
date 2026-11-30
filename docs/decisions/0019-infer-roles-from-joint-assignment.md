---
number: 0019
title: Infer unassigned roles from the team's joint role assignment
date: 2026-11-30
status: accepted
---

## Context

The client doesn't give enemy roles in champ select, or ally roles in blind pick. The helper used each champion's most-played role on its own (0011), so two enemies could both show "Top".

Mark (2026-11-30, LOL-6): "we know which role each champion played in every game we crawl, so we have a play rate per role. From that we can work out roles across the whole team's possible role assignments." The ticket points at DraftGap's role predictor for the method and asks for our own implementation.

The details below were the agent's choices while implementing LOL-6. Mark hasn't reviewed them.

## Decision

- `internal/roles` lists every way to give a team's unassigned champions distinct roles, weights each by the product of the champions' play rates in their roles, and normalises. Roles the client assigned to teammates are taken. Hovers count as champions. Empty slots are ignored.
- The role shown for a champion is its role in the single most likely assignment. That is what guarantees no two champions share a role. The percentage next to it is the champion's probability of that role over all assignments.
- When that probability is under 95%, the card also lists the next two most likely roles with their percentages, dimmer (`~Support 36% · Jungle 31% · Top 31%`). Mark, 2026-11-30: DraftGap shows how confident it is in each role, "that could be good", and "maybe if it's under 95%". Two roles, and nothing under 1%, were the agent's choices to keep the card to one line.
- Play rate is `(games in role + 1) / (games + 5)`. A role we have never seen a champion in is unlikely but possible, and a champion with no data is equally likely everywhere.
- Game counts come from `draft_matchups.json`. It already has a row for every champion/role with at least one game, pooled over two patches (0014), so no new file or field was needed. If it isn't loaded, the counts in `draft_stats.json` are used (rows with 30+ games only).
- Stats on a card are looked up for the inferred role. If that role has no row, the card says "not enough games for this role", the same as an assigned role (0011).
- In blind pick, "Auto" suggestions are for the local player's inferred role, so they match the card.
- Matchup and duo deltas don't use the probabilities. They are keyed by the other champion in any role (0013).

## Consequences

- Replaces the "most-played role" rule in 0011. The rest of 0011 stands.
- A champion's shown role isn't always its own most probable role. Enemy Pyke + Lulu shows Lulu Support 52% and Pyke Mid 32%, though Pyke alone is 48% support: one of them has to go elsewhere, and the low percentage is the signal that the guess is weak.
- Roles can change as more champions are picked. A lone enemy Malphite is Top 67%; add Garen and he becomes Jungle 31%.
- The +1 floor is small next to thousands of games. If off-role picks are guessed badly, a larger floor is the knob.
