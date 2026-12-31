# ADR 0003: Add a money lab and a reconciled benchmark

## Status

Accepted, 2026-12-31. The owner [approved the rules](https://github.com/abakuc/ferenginar/pull/41#issuecomment-8258382705).

## Context

The property market issues funds once and participants run out. Refilling them would create money without saying how. Latinum also has no recorded measurement of how its cost grows with the journal.

## Decision

Add a separate scenario in which banks and a central bank create and destroy money under explicit rules, starting with the published example in Modern Money Mechanics and a modern system beside it. Add a benchmark that reports times only for runs that reconcile.

Refilling the stress market from the treasury was rejected because it hides a monetary rule inside a test. Specifying six systems at once was rejected because four have no reviewed rules yet.

## Consequences

The lab covers part of [#7](https://github.com/abakuc/ferenginar/issues/7) and prepares [#8](https://github.com/abakuc/ferenginar/issues/8), without closing either. It shows consequences of stated rules and makes no forecast.

## Evidence

[Money lab](../../specs/money.md) and [benchmark](../../specs/benchmark.md) give the rules.

## Supersedes

None.
