---
number: 0013
title: Score pick suggestions as base win rate plus shrunk matchup and duo deltas
date: 2026-11-30
status: partly superseded by 0015 (the 30-game minimum)
---

## Context

LOL-5 asks the draft helper to suggest picks from our own matchup and duo data. The ticket left open "how to combine matchups and duos (the old `recommender` package just averages them)". The session brief asked for something simple and working for Mark to try this evening, with small samples shrunk toward a prior like the readout's adjusted win rate, and roughly DraftGap's additive model. Data is thin: ~27k matches over 16.23 and 16.22.

Mark hasn't weighed in on the model details. Everything below was the agent's choice and is meant to be tuned.

## Decision

`internal/suggest` scores each candidate champion for the local player's role:

    score = base + sum over enemies of vsDelta + sum over allies of withDelta

- `base` is the champion's win rate in that role, shrunk toward 50% with `BaseK = 100` games. That's the readout's adjusted win rate and k.
- A pair's delta is measured against what the two champions' own win rates predict, and shrunk toward 0 with `PairK = 200` games:
  - against an enemy: `expected = base + (0.5 - enemyWR)`
  - with an ally: `expected = base + (allyWR - 0.5)`
  - `delta = (wins - games * expected) / (games + PairK)`

  `enemyWR` and `allyWR` are the other champion's win rate over all roles, shrunk with `BaseK`. This is the readout's `(wins + k*prior)/(games + k)` with the expected rate as the prior, minus that prior. Measuring against the expected rate means a strong enemy doesn't read as a "bad matchup" for every candidate.
- PairK 200 is stronger than the readout's 100 because a pair's real effect is usually a few points, and at 100 games noise alone is about ±5 points.
- The other champion is keyed by champion only, in any role, for enemies and allies alike. Enemy roles are unknown in champ select, and pooling roles gives more games per pair. Joint role inference is a separate ticket. Allies' roles are known, but keying them the same way keeps the model and the file simpler.
- Candidates need 30 games in the role, the same as `draft_stats.json`'s `--json-min-games`.
- Excluded: completed bans, every champion picked on either team, and allies' hovers. The local player's own hover or pick is kept, and it's shown even when it ranks below the top 10.
- Allies count once they've selected a champion (picking or locked). Hovers don't count.
- Role: the role chosen on the page, else the assigned position, else the most-played role of the local player's hover or pick. With none of those, the page asks for a role.
- Each suggestion shows its three largest deltas by absolute value, with games, so Mark can sanity-check them.

## Consequences

- The score is not a calibrated win probability. It leaves out the enemies' and allies' own strength, which is the same for every candidate. Only the ranking and the deltas mean much.
- Deltas add up without any cap or interaction terms. With five enemies and four allies, many small deltas can stack up.
- Niche off-role picks with ~30 to 150 games can still rank high on `base`. Raising `BaseK` or `MinGames` is the knob for that.
- The knobs are `suggest.DefaultOptions`, compiled into the helper. The data file holds raw counts, so changing them needs a new .exe but no rebuild of the data.
