# Reading a market run

Run `make simulate MODE=model SEED=42 GAMES=1 TURNS=32` in a clean checkout.
A game has five accounts. Index zero in the positions array is the treasury.
Participants occupy indices one through four. Site numbers begin at one.
The first four events debit the treasury, crediting 1000000000 units to
each participant. No opening balances are assigned.

In this run the first purchase is site two by participant one. Its 300000000
units represent 30 major units. The final state is:

| Account | Signed position in whole units | Site held |
| --- | ---: | ---: |
| Treasury | -2800000000 | — |
| 1 | 700000000 | 2 |
| 2 | 600000000 | 1 |
| 3 | 850000000 | 4 |
| 4 | 650000000 | 3 |

Add the five positions to obtain zero. A stay or decline has zero amount
and creates no financial posting. The event index counts decisions including
these no-ops. A replay has no financial side effects.

Use `make replay` to reproduce the trace and `make verify` to compare
the frozen native and Wasm examples. The corpus includes rejected duplicates
and unaffordable rent. A replay failure means the bytes differ, the inputs
are unavailable, or the build differs. Keep both copies for investigation.

Connected emulators, customer-managed installations and independent
qualification remain separate future paths. They require their own evidence.
