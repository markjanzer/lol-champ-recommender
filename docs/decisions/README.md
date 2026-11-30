# Decision records

One file per non-obvious choice: what forced it, what we picked, and what lost. They exist so a future session knows *why* something is the way it is, and doesn't "fix" something deliberate by accident.

**A log, not a law** ([0010](0010-decision-records-are-a-log-not-a-law.md)). A record doesn't stop a change. If a change goes against one, name it in one line and go ahead. A reversal gets a new record, and the old record's `status` becomes `superseded by NNNN`. Never edit a past record to reflect a new decision.

Use the user's own reasons in Context. Don't invent rationale. If a choice was the agent's, say so.

Work to do lives in Linear (team `LOL`), not here.

## Index

| # | Title | Date | Status |
|---|---|---|---|
| [0001](0001-split-builds-by-first-completed-item.md) | Define a "build" as the first completed item | 2026-11-29 | accepted |
| [0002](0002-crawl-current-and-previous-patch-only.md) | Crawl only the current and previous patch | 2026-11-29 | accepted |
| [0003](0003-crawl-both-solo-and-flex.md) | Keep crawling both solo (420) and flex (440) queue | 2026-11-29 | accepted |
| [0004](0004-approximate-match-rank-by-source-player.md) | Approximate a match's rank by the crawled player's current rank | 2026-11-29 | accepted |
| [0005](0005-readout-averages-all-ranks.md) | The readout averages all ranks | 2026-11-29 | accepted |
| [0006](0006-no-completion-time-analysis-yet.md) | Don't analyse first-item completion time yet | 2026-11-30 | accepted |
| [0007](0007-run-crawler-on-vps-with-local-postgres.md) | Run the crawler on the VPS with a local Postgres, under systemd | 2026-11-29 | accepted |
| [0008](0008-serve-readout-publicly-over-http.md) | Serve the readout over plain HTTP on port 8080, regenerated hourly | 2026-11-29 | accepted |
| [0009](0009-track-work-in-linear-decisions-in-repo.md) | Track work in Linear (team LOL); keep decisions in docs/decisions | 2026-11-30 | accepted |
| [0010](0010-decision-records-are-a-log-not-a-law.md) | Decision records are a log, not a law | 2026-11-30 | accepted |
| [0011](0011-draft-helper-from-scratch-as-go-exe.md) | Build the draft helper from scratch as a Go .exe with a local browser page | 2026-11-30 | partly superseded by 0019 |
| [0012](0012-draft-helper-fetches-stats-from-vps.md) | The draft helper fetches its stats as JSON from the public readout server | 2026-11-30 | accepted |
| [0013](0013-pick-suggestions-additive-shrunk-deltas.md) | Score pick suggestions as base win rate plus shrunk matchup and duo deltas | 2026-11-30 | partly superseded by 0015 |
| [0014](0014-draft-matchups-json-pools-two-patches.md) | Matchup and duo counts go in a separate draft_matchups.json, pooled over two patches | 2026-11-30 | accepted |
| [0015](0015-suggestions-include-best-first-item.md) | Pick suggestions add the champion's best first item; candidates need 100 games | 2026-11-30 | accepted |
| [0016](0016-items-only-on-your-own-card.md) | The draft helper only shows first items for your own pick | 2026-11-30 | accepted |
| [0017](0017-group-first-items-into-archetype-rows.md) | Report builds as one row per item archetype (planned, LOL-7) | 2026-11-30 | accepted |
| [0018](0018-no-aram-support.md) | No ARAM or ARAM Mayhem pick suggestions | 2026-11-30 | accepted |
| [0019](0019-infer-roles-from-joint-assignment.md) | Infer unassigned roles from the team's joint role assignment | 2026-11-30 | accepted |
| [0020](0020-readout-pools-previous-patch-until-20k-matches.md) | The readout includes the previous patch until the newest has 20,000 matches | 2026-11-30 | accepted |
| [0021](0021-current-crawl-rate-is-enough-for-suggestions.md) | The current crawl rate is enough for pick suggestions; no more keys or regions | 2026-11-30 | accepted |
