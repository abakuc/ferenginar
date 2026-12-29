# ADR 0001: Replay a metered charging session

## Status

Proposed, 2026-12-29. Owner review pending.

## Context

The property market exercises transfers but has no ordered meter observations. Reusing purchases to represent charging would couple a new scenario to title and rent rules.

## Decision

Specify one separate deterministic trace in Rust with Go orchestration. Keep expected decisions independent of observed effects. Defer a shared scenario framework until common requirements are demonstrated.

## Consequences

The scenario needs its own controls and comparison cases. Existing property replay stays unchanged. A synthetic register cannot validate a physical meter.

## Evidence

[Property rules](../../specs/market.md) and [connected comparison](../../specs/connected.md) describe the baseline. [EV-01](../../specs/energy.md) specifies the proposed replay.

## Supersedes

None.
