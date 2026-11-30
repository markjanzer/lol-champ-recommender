---
number: 0003
title: Keep crawling both solo (420) and flex (440) queue
date: 2026-11-29
status: accepted
---

## Context

Flex was about 11% of crawled matches. The plan suggested considering 420 only, in case flex premades behave differently.

## Decision

Keep both. Mark: "I think they should have negligible differences, so if we ever need more games we can pull from that queue."

## Consequences

- The readout mixes both queues. Filtering by `queue_id` later is one SQL condition.
