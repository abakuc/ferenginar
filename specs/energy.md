# EV-01 deterministic replay

Proposed scenario under [ADR 0001](../docs/adr/0001-energy.md).
Use [the synthetic vector](ev-01.json) independently of the existing
[property rules](market.md). Run the offline comparison from the repository root.

## Offline trace

Read only the inputs when generating decisions. Keep the expected section
for independent comparison. One session binds a dedicated register and
vehicle. Assignment and fixed tariff cover the entire interval. Use UTC,
whole Wh readings and checked integer arithmetic. No clock, random draw,
provider response or battery estimate may choose the credit.

| Event | Deterministic result |
| --- | --- |
| Open | Remember the baseline and ordered register identity |
| Close | Derive 33000 Wh and propose one delivery of 330000000 scale-seven KWH units |
| Eligible assignment with fixed tariff | Propose one credit of 33000 × 700000 / 1000 = 23100000 scale-seven GBP units, conditional on confirmed delivery |
| Identical close again | Preserve both instruction identities and counts |

Initial positions are zero. The two debit-normal sources record supplied energy
and allocated expense. Each credit-normal destination records the matching
quantity. With credits positive and debits negative the signed sum per asset
must be zero at every prefix. The vehicle account records consumption only.

## Optional disposable comparison

Follow the isolation and readback rules in [connected execution](connected.md).
Require separate authorised books and immediate posting support before starting.
Use scoped stable identities derived from scenario revision, run, session,
ledger and purpose. Keep run identity across restarts. Freeze and recompute
the offline trace before sending. Apply faults to the host separately.

1. Confirm delivery, then commit the credit and suppress its reply.
2. Record credit as unknown and restart from durable intent. Look up the
   original credit. An unavailable lookup must keep the run unresolved.
3. On exact readback compare both statements, all fields, posted counts,
   pending totals and the send log. Require one send per purpose. Reconcile
   only when the complete observed trace matches the offline expectation.

## Additional comparison cases

| Change to the vector | Expected outcome |
| --- | --- |
| Omit close or replace it with battery percentage | No delivery or credit |
| Close equals open | Zero consumption and no postings |
| Close below open or register changed | Quarantine the interval |
| Reuse close ID with changed content after posting | Preserve history, flag conflict and block reconciliation |
| Missing tariff or ambiguous assignment | Delivery only, credit unresolved |
| Explicitly ineligible assignment | Delivery only, credit excluded |
| Restart after delivery before credit intent | Confirm original delivery and derive the same credit once |
| Read back a different asset or two balanced credits | Fail comparison |

## Reproduce the comparison

```sh
make verify
./out/energy > out/ev01.json
```

The second command writes a single JSON plan to a disposable output path.
Use a fresh path to keep a previous result. The Go host instantiates the
energy Wasm twice, compares both plans and checks the expected postings.
The evidence digest covers the accepted ordered readings, session, register,
vehicle, assignment, tariff and scenario revision. An identical redelivery
leaves this digest unchanged. The fault schedule describes the separate
ledger comparison. The offline command has no network or payment authority.

The implementation accepts one fixed synthetic fixture. The test cases
exercise unresolved and excluded credits independently of the successful
fixture. Only the complete EV-01 plan is supported by the connected comparison.
See [proof scope](../proofs/README.md) for the finite model boundary.
