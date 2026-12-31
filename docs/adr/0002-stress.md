# ADR 0002: Compare every step of a seeded stress market

## Status

Accepted, 2026-12-31. The owner [approved the specification](https://github.com/abakuc/ferenginar/pull/39#issuecomment-8257300673).

## Context

The connected property market sends only instructions that should succeed and compares balances once, at the end. An error that cancels out is invisible, and no refusal is exercised. [Vending-Bench 2](https://andonlabs.com/blog/astra-breaks-vending-bench-2) shows how a flawed simulator with a single final score can report an impossible result as a success.

## Decision

Add a separate seeded scenario that mixes valid and invalid instructions and compares answers, balances and journal after each one. Test the checker with planted faults and list its known weaknesses in every report. Take expected refusals from the behaviour Latinum documents.

Extending the property market was rejected because its rules are being frozen as a demonstration. A second generator inside Latinum was rejected because this repository already has one, and an outside consumer sees only what the public client shows.

## Consequences

The scenario needs its own model, planted faults and connected comparison. Per-step comparison costs more time than a final one, so its length must be measured. Latinum's public client does not refuse overspending, so this work cannot show that it does.

## Evidence

[Stress market](../../specs/stress.md) gives the rules. [Connected execution](../../specs/connected.md) describes the baseline.

## Supersedes

None.
