# Connected economy demonstration, revision 1

Status: the owner
[approved](https://github.com/abakuc/ferenginar/pull/47#issuecomment-8264399178)
revision 1 on 31 December 2026 for
[#38](https://github.com/abakuc/ferenginar/issues/38), and
[approved](https://github.com/abakuc/ferenginar/pull/48#issuecomment-8264766742)
the change to part C below on the same day. It [passed on aws, cloudflare and
gcp](https://github.com/abakuc/ferenginar/issues/38#issuecomment-8265973000) that evening, on the first counted run. Self-reviewed. It changes no rule of
the [property market](market.md), [stress market](stress.md) or
[money lab](money.md), and no gate. Synthetic data only.

## Claim

A simulated economy runs through Latinum's public client, and every balance
equals what the plan says. Repeated, refused and competing instructions never
create, lose or double money. One tenant cannot touch another's. Afterwards
nothing of the installation remains.

## What is frozen

| Item | Value |
| --- | --- |
| Latinum | `cbc7ba4515e43a5285de490363cfb96bcc572288`, tree `1d6d51738d2a6e853cc2e48714112886c5146520`, the subject of its [recovery demonstration](https://github.com/abakuc/latinum/blob/main/contracts/recovery-demonstration.md) |
| Ferenginar | `7a1f68fa86dcbf92d7a744fffd04fc7f54b3e4e9`, tree `5a16384ceaa299b1bbbb13b8b746d4894949010b`. The commit that runs may differ from it only in this page and in the time limit for pull request checks |
| Profiles | aws, cloudflare and gcp, all local emulators |
| Tenants | One grant and one ledger for each game, as the installation issues them |

| Plan | SHA-256 |
| --- | --- |
| A, rows after the first line | `79421f0bd1bd7f0ea5afd6a1bcd2233ff68a82709750b66bdde57fb4f19d7f9f` |
| B | `f3532b694118d5acd118cfb503fa99c9716cb86c46eb7bfed6674d5b7bafa6e6` |
| C | `7f22a9f155eff8628cab173186943fe963d523ca076ba5aedae9a5c18d3744c7` |
| D | `751f48c35e3969046ea63ad96e06ec475a23ecaf766677ba1aa3b5350007eeaf` |
| E | `15ff43ded98e38b9a3dcd2c8e294fd6ddb0381ea3672d6dd26f30c2159508536` |

The first line of plan A names the commit that ran, so it is left out.

**Correction after the run.** The first lines of plans B, C and D name the commit
too. Their digests above are for the frozen commit, so the files from the run do
not match them. Every other line is identical, and putting the frozen commit
back into the first line gives these digests exactly.

A failure is kept and reported. A fix makes a new commit, and every part runs
again on every profile.

## Parts

| Part | Input | Shows |
| --- | --- | --- |
| A. Property market | Seed 42, 2 games, 96 turns | The compared plan and Latinum agree at the end, after the presentation package is removed |
| B. Stress market | Seed 42, 2 games, 200 steps | Repeated and refused instructions, overspending and another tenant's token, checked after every instruction |
| C. Money lab, fractional reserve | Seed 2047, `LENGTH=300`, which runs to completion | Linked entries and the published totals, with every account back at zero |
| D. Money lab, modern banking | Seed 2047, 12 periods | Declined loans, a default and a failed bank |
| E. Competing instructions | Fixed, below | Two instructions that cannot both succeed |

**Change to part C.** Checking all 697 rows on gcp would take about three hours,
because each check reads the whole journal, and the spending limit is only
predictable for one hour. So part C checks after every instruction up to stage
20, then at the end of every 25th stage, after every attempted overspend and
every step of the reverse half. The complete statement and every balance are
compared at the end, as in the other parts. A fault between two checks is found
at the next one, but the exact instruction that caused it is not named.

Parts A to D exist. Their plans are derived again from the seed and must match
byte for byte before and after the run.

## Part E: competing instructions

Every existing run sends one instruction at a time. Part E sends two at once,
on two connections, both ready before either is sent.

It uses its own tenant and ledger, with a treasury, a buyer and two sellers.
For each trial the treasury first gives the buyer exactly 200 units.

| Pair | Allowed outcome | Trials |
| --- | --- | --- |
| Two purchases of 200, one from each seller | One accepted, the other `refused` for `exceeds_credits` | 20 |
| Two holds of 200, one for each seller | The same. The accepted hold is then captured | 20 |
| Capture and cancellation of one hold of 200 | One accepted, the other a conflict | 20 |
| The same purchase twice, same request ID | Both accepted, one effect | 20 |
| Two purchases with one request ID and different sellers | One accepted, the other a conflict | 20 |

Either instruction may win. The plan lists both complete results for each
trial, and after both answers the ledger must equal one of them exactly, the one
that fits the answers. The five checks of the stress market apply. Then empty the
buyer's account, so that every trial starts from the same position. An
unknown answer makes the run inconclusive.

Latinum handles one request at a time, so this shows that the outcome is right
when two arrive together. It does not show two running inside Latinum at
once. Report how often each side won and how often the two requests overlapped
at the client. A pair that did not overlap is repeated with new request IDs, up to 30
attempts for each row. That is at most 600 instructions, within the journal's 1024. Fewer than 20 overlaps is inconclusive.

## Proof that the checks work

These must fail for the stated reason. A setup error does not count.

| Fault | Where | Caught by |
| --- | --- | --- |
| Both purchases succeed | Test ledger | Check 1, 2 or 4 |
| Neither purchase succeeds | Test ledger | Check 1 |
| The loser leaves funds held | Test ledger | Check 2 |
| The same purchase posts twice | Test ledger | Check 2 |
| The answers name one winner and the ledger holds the other | Test ledger | Check 2 |
| A plan with one amount wrong by one unit | Real Latinum, on each profile | Check 2 |

The planted faults of parts B to D run again in the same workflow.

## Change after the counted run

The owner [approved](https://github.com/abakuc/ferenginar/pull/53#issuecomment-8269379893)
this change on 1 January 2027.
The run above is finished and its record does not change. Latinum has since
[changed one answer](https://github.com/abakuc/latinum/pull/144#issuecomment-8266955113):
whoever loses the third pair, capture against cancellation, is `refused` instead
of getting a conflict. Later runs of part E expect that, and check that the
refusal is listed with the right reason: `pending_transfer_already_posted` if the
capture won, `pending_transfer_already_voided` if the cancellation did.

Latinum now keeps a queue for each tenant and may put both instructions of a
pair into one batch. The allowed results stay the same.

## Clean disposal

List the runner's containers, volumes, networks and private directories before
the first installation and after the last. The two lists must be equal. This
adds an outside check to Latinum's own `Cleaned` message.

## Counted run

A person starts it by hand from main, once for each profile. Keep one read-only
archive for each attempt outside Git. It holds both commits and trees, digests
of every plan, program and image, every answer and reading, the failures of the
wrong plan and the disposal lists. Publish the archive digest and a summary on
#38. Failed and cancelled attempts stay in the record.

A part with a missing reading or unconfirmed disposal is **unknown**, not a
pass.

## What it will not show

- Independent review. One person wrote the plan, the checks and the ledger, so
  results are self-reviewed.
- Recovery from a crash. Latinum's demonstration covers that.
- Real cloud services, real money or real customers.
- Bidding, collateral, taxes or insolvency, which have their own issues.
- Anything about how a real economy behaves.
- Speed. The [benchmark](benchmark.md) measures that.

## Order of work

1. Approve this page.
2. Build part E, its test ledger faults, the wrong plan and the disposal lists.
3. Record the frozen Ferenginar commit here.
4. Run once on each profile and record the result on #38.
