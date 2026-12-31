# Ledger benchmark, revision 1

Status: the owner approved these rules on
[31 December 2026](https://github.com/abakuc/ferenginar/pull/41#issuecomment-8258382705).
The `plain` and `stress` workloads are built. `money` waits for the money lab.

## Purpose

Measure how long Latinum's public client takes to answer and to reconcile as a
journal grows, on a disposable installation. A time counts only if the same run
also reconciled completely. A fast wrong ledger has no result.

## What is already known

The [longer stress run](https://github.com/abakuc/ferenginar/actions/runs/52987662653)
recorded times for 209 instructions on each provider profile. A check is one
reconciliation and two statement reads. Times are in milliseconds.

| Profile | Answer, median | Answer, 95th percentile | Check, median | Check, first 20 in game 1 | Check, last 20 in game 1 |
| --- | --- | --- | --- | --- | --- |
| aws | 8 | 36 | 218 | 78 | 338 |
| cloudflare | 11 | 50 | 351 | 112 | 529 |
| gcp | 29 | 159 | 1149 | 332 | 1698 |

Answers stayed quick over 104 instructions. Checks grew more than fourfold.
The host reads the whole journal again for every reconciliation, which would
explain it. One run on a shared runner cannot settle that. The benchmark tests
it.

## Workloads

| Name | Contents | Why |
| --- | --- | --- |
| `plain` | 1000 transfers between two accounts | Simplest case and longest journal |
| `stress` | The stress market plan | Refusals and holds |
| `money` | The money lab, once built, system one to completion | Linked entries with published totals |

Plans are derived beforehand and are identical between runs. Each uses a fresh
installation.

## Method

1. Send the plan one instruction at a time and record each answer time.
2. Reconcile when the journal reaches 100, 250, 500, 750 and 1000 entries,
   where the plan is that long. At each point take five reconciliations and
   five statement reads. Skip the per-instruction checks, which would hide the
   answer times.
3. At the end compare every balance and the complete statement with the plan.
4. Do the whole run three times on each profile.

Report the median and 95th percentile of answer times by kind of instruction,
the median reconciliation and statement time at each length, and the three
runs separately. Also report instructions per second for the sending part.
Record both source revisions, the plan digest, the provider image digests, the
runner type and its processor count.

Never remove a slow sample. Mark a run `invalid` if any comparison fails, any
outcome is unknown or cleanup is not confirmed, and publish no times from it.

## Reading the result

Compare only runs on the same runner type, profile and plan. This revision sets
no pass mark, because there is no history to base one on. After ten recorded
results, propose a limit for review.

Two questions have a definite answer.

- **Does reconciliation time grow in proportion to the journal?** Compare the
  time at 1000 entries with the time at 250. A ratio near 4 says yes.
- **Does an answer slow down as the journal grows?** Compare the median of the
  first and last 100 instructions.

## Limits

- The providers are local emulators. Times say nothing about real cloud
  services.
- The host handles one request at a time and holds at most 1024 instructions
  for a tenant. This does not measure TigerBeetle, which is built for far
  larger loads, or concurrent use.
- Shared runners vary. Three runs show some of that, not all.

## Running it

Use `make benchmark WORKLOAD=plain PROVIDER=aws`. `stress` takes 2 games of 200
steps, to get the longest journals. A statement read is the first page, which
has at most 64 entries. A percentile is the nearest measured time, never an
average of two. It starts by hand only, so pull requests do not get slower. In
the connected workflow, choose the workload. Timing uses the runner's monotonic clock and
includes the client.

A change that makes reconciliation faster belongs to Latinum and needs its own
review. It must not skip evidence. For example, a remembered total may not
replace a comparison with the engine.
