# Stress market, revision 1

Status: the owner approved these rules on
[31 December 2026](https://github.com/abakuc/ferenginar/pull/39#issuecomment-8257300673).
The [property market](market.md) and
[connected execution](connected.md) keep their rules and are not changed.

## Purpose

A connected property market sends one happy path and compares balances at the
end. The stress market sends long, seeded mixtures of valid and invalid
instructions to a disposable Latinum installation and compares every step.

The idea comes from a published failure. In
[Vending-Bench 2](https://andonlabs.com/blog/astra-breaks-vending-bench-2) an
agent found a flaw in the simulator and earned an impossible score. A single
final total could not tell that apart from good work. So here a final balance
alone never passes, and the checker must itself be shown to catch faults.

## What Latinum promises

Expected answers come from the public client at the pinned Latinum revision
`d3cee740dc0a2142cf7b5330c3f4644203a38efb`, not from what we would like.

| Instruction | Expected answer |
| --- | --- |
| Valid registration, transfer, hold, full capture, reduced capture or cancellation | Accepted |
| Exact repeat of a confirmed instruction | Accepted, nothing added |
| Known request ID with a changed amount | Conflict |
| Second resolution of a hold | Conflict |
| Reduced capture equal to the hold, or above it | Conflict |
| Resolution of a hold that does not exist | Conflict |
| Same account on both sides | Conflict |
| Amount of 2^128 | Conflict |
| Amount of 2^128 - 1 | Denied by the hourly limit |
| New debit that takes the hourly total one unit over the limit | Denied |
| Another game's token on this ledger | Conflict |

A refusal must leave both balances and the journal unchanged. It must also
leave an unused request ID free, which a later valid use of that ID
demonstrates. The changed amount row has no unused ID.

The disposable installation fixes the limit at 1000000000000 units per ledger
in any hour. Transfers and holds count towards it in full. Captures and
cancellations do not, and cancelling a hold returns nothing to the limit. The
client cannot read the limit, so the run pins it as an input. A changed limit
is a changed profile.

## Rules

Use the treasury, four participants and scale-seven units of the property
market. There are no sites, titles or rent. A participant's available funds
are posted credits less posted debits less debits held. Incoming holds are
not available until captured. The model never proposes an unaffordable debit
for a participant. The treasury has no such bound.

A game has four parts. Open every game before the first tour, so that the token
row can read both ledgers. Then finish one game before starting the next.

1. **Opening.** Register the ledger and five accounts. Issue 1000000000 units
   to each participant.
2. **Tour.** Send one of every row in the table above, using fixed amounts,
   except the row one unit over the limit. That row belongs to the closing
   part. This guarantees coverage for every seed. Finish with a valid use of
   each unused request ID that was refused.
3. **Steps.** Take 1 to 200 seeded steps, described below.
4. **Closing.** Cancel every open hold in creation order. Then send the
   treasury debit that is one unit over the remaining limit, the debit that
   meets it exactly and one further debit of one unit. Expect denied,
   accepted and denied.

Every step consumes six draws whether or not it uses them, so one branch
cannot shift the rest of the sequence. Draw n of game g is the SplitMix64
finalizer from the property market applied to s + g*0x9e3779b97f4a7c15 + n
modulo 2^64. Draws number from zero at the first step.

| Draw | Use |
| --- | --- |
| 0 | Action, modulo 16 |
| 1 | Paying participant, 1 plus the value modulo 4 |
| 2 | Receiving account, chosen from the other four in number order |
| 3 | Amount class, modulo 4 |
| 4 | Amount value, or refusal row, modulo 8 |
| 5 | Open hold, modulo the number open in creation order |

| Action | Instruction |
| --- | --- |
| 0 to 3 | Transfer |
| 4 to 7 | Hold |
| 8, 9 | Capture a hold in full |
| 10 | Capture a hold in part |
| 11 | Cancel a hold |
| 12 | Exactly repeat the most recent confirmed transfer or hold |
| 13 to 15 | A refusal, chosen by draw 4 |

| Amount class | Units |
| --- | --- |
| 0 | 1 |
| 1 | All available funds |
| 2 | All available funds less 1 |
| 3 | 1 plus draw 4 modulo the available funds |

A partial capture takes 1 plus draw 4 modulo the hold less 1. It needs a hold
of at least 2. A second resolution is a full capture of the most recently
resolved hold. The eight refusals are, from zero: changed amount, second
resolution, reduced capture equal to the hold, reduced capture one above the
hold, missing hold, same account, 2^128 and 2^128 - 1. A step with no valid
instruction, such as a zero amount or no open hold, is recorded as skipped
with its reason and sends nothing.

At most 4000000000 units exist outside the treasury, so 200 steps cannot
reach the limit before the closing part. The implementation must check that
bound, not assume it. A run takes 2 to 8 games, because the token row needs a
second one. It must finish within an hour of the first debit. Otherwise old
debits leave the limit window and the closing answers are no longer known, so
the run is inconclusive.

## Checks after every instruction

The model derives the whole sequence and every expected answer before anything
is sent. Observations never change the plan. After each instruction, accepted
or refused, compare all of these with the model.

1. The answer is the expected one, not merely some refusal.
2. All four totals on all five accounts match: debits and credits, posted
   and pending.
3. Posted debits equal posted credits across the ledger, and pending debits
   equal pending credits.
4. No account is in minus. A participant's debits, posted and held, never
   exceed its posted credits. The treasury's credits, posted and held, never
   exceed its posted debits, so it cannot take back more than it issued. The
   owner extended this check to the treasury on 31 December 2026.
5. The journal has the expected length and its newest entry has exactly the
   expected terms and request ID.

At the end compare the complete statement, term by term. For the token row,
apply the checks to both ledgers. Latinum's own `matched` status is recorded
but satisfies none of these, because it compares Latinum with itself.

The first difference stops the run and is kept. Never continue past it, even
if a later total agrees. Follow the existing rule for an unknown outcome: do
not repeat the instruction automatically.

## Result

| Result | Meaning |
| --- | --- |
| passed | Every check agreed, every row in the table was seen, cleanup was confirmed |
| failed | A check disagreed |
| inconclusive | An unknown answer, an expired window or missing evidence |

Only `passed` exits with success. Report the seed, games, steps, counts of
each action, refusal and skip, both source revisions, the limit and the known
weaknesses below. There is no score. Do not average runs or drop a failure
because a later seed passed.

## Testing the checker

The checks run against a small ledger written in Ferenginar for this purpose.
The correct version must pass. Each version below must fail, at the check
named. They are stand-ins for faults and are not findings about Latinum.

| Planted fault | Caught by |
| --- | --- |
| Accepts a transfer and does not post it | 2 |
| Posts an exact repeat a second time | 2 |
| Accepts a changed amount | 1 |
| Accepts a second resolution | 1 |
| Refuses with the wrong answer | 1 |
| Leaves the uncaptured remainder held | 2 |
| Posts the full hold for a reduced capture | 2 |
| Posts to the wrong participant and corrects it one step later | 2 |
| Swaps two payments that cancel out by the end | 2 |
| Posts a debit without its credit | 2 and 3 |
| Records a different request ID with the right balances | 5 |
| Writes a journal entry for a refused instruction | 5 |
| Keeps the request ID of a refused instruction | 1 |
| Allows one unit over the limit | 1 |
| Applies one tenant's instruction to another's ledger | 1 or 2 |
| Reports `matched` while a balance is wrong | 2 |

The two rows about errors that disappear by the end must also be run with only
the final comparison enabled, and must pass it. That shows the per-step check
is needed. Separately, change the model to overspend once and confirm that
check 4 stops it. A check that no planted fault exercises is not evidence.

## Known weaknesses

List these in every report. A result cannot support a claim that depends on an
open row. Closing a row needs a reviewed change here.

| ID | Weakness | Effect |
| --- | --- | --- |
| W1 | Latinum's public client does not refuse a participant who overspends. The normal side of an account is a classification and sets no balance limit. The model prevents it instead | No claim that Latinum prevents overspending |
| W2 | The hourly limit stops debits long before 128-bit totals. An overflow refused by the engine would leave the tenant waiting for an operator, as Latinum documents | No claim about totals near 2^128 |
| W3 | Accepted amounts stay at or below 1000000000000 units | No claim about large accepted amounts |
| W4 | One instruction at a time, with no injected crash, lost reply or restart | No claim about concurrency or recovery |
| W5 | The seeds are public and the model and checker share an author | Not an independent or hidden test |
| W6 | The installation supports aws, cloudflare and gcp only | No claim about postgres |

## Running it

Add `MODE=stress` to `make simulate`, with `SEED`, `GAMES` and `STEPS`. The
offline form writes and replays the plan without a ledger. Economic decisions
stay in Rust, orchestration in Go. Use the public Latinum client only.

A pull request runs seed 42 with 2 games of 32 steps on each supported
provider. Longer runs and other seeds start by hand from the connected
workflow. In the
[first run](https://github.com/abakuc/ferenginar/actions/runs/52986799099) the
comparison took 26 seconds on aws, 39 on cloudflare and 92 on gcp. The cost of
each comparison grows with the journal. The job stops at 18 minutes. If a run
does not fit, reduce steps, not checks.

## Model

The [finite model](stress.allium) covers one instruction. It can be sent only
if it was derived beforehand and is inside its grant. It can pass only if the
answer, balances and journal were all compared. The model has no failed
stage: a difference simply cannot reach passed. It says nothing about the
generator, arithmetic, limit, planted faults or a real ledger. Those need the
implementation checks above.

## Outside this revision

Auctions and competing bids belong to
[#6](https://github.com/abakuc/ferenginar/issues/6). Fault injection and
hidden seeds belong to Holodeck. An agent trying to defeat the checks needs
paid model calls. Results are synthetic and self-reviewed. They are not
independent qualification and do not change the
[frozen demonstration](https://github.com/abakuc/ferenginar/issues/38).
