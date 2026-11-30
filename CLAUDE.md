# CLAUDE.md

## Where things live

- **Why things are the way they are:** `docs/decisions/` (numbered records, index in its README). Grep it before changing a subsystem. Records are a log, not a law (0010): if a request goes against one, say so in one line and do what was asked.
- **Work to do:** Linear, team "LoL Champ Recommender" (key `LOL`). Issues use `## Context` / `## Done when` / `## Notes`. Move an issue to In Progress when you start, and to Done with the commit SHA when it lands on `main`. Mention `LOL-n` in commit messages.
- **Plans:** `docs/*-plan.md`.

## Writing decisions

When a non-obvious choice is made in a session (a dependency, a schema shape, a tradeoff, something deliberately *not* done), add a record to `docs/decisions/` in that session and add it to the index. Use the user's reasons. Don't invent rationale.

## Running on the VPS

The crawler, Postgres, the readout HTTP server and the hourly readout timer run as systemd **user** services: `lol-crawler`, `lol-postgres`, `lol-readout-http`, `lol-tier-list.timer`. See decisions 0007 and 0008. Go and sqlc aren't on the default PATH: `export PATH=$HOME/.local/goroot/bin:$HOME/go/bin:$PATH`.

DB integration tests use a separate database: `TEST_DATABASE_URL=postgres://lol:lol@localhost:54329/lol_test?sslmode=disable go test ./...`. Never point tests at the live `lol` DB.
