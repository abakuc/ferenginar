# Market rules, revision 1

One game is a security scope with four numbered participants, four numbered
sites and one treasury. Everyone starts at zero, all sites unowned. Each player
receives a transfer of 1000000000 units from the treasury once. Only the
treasury can be negative. Values are whole scale-seven units, carried as
decimal strings. Every effect debits one account and credits another equally.
The sum of all five signed positions is zero at every prefix.

Take turns in participant order 1 through 4. Number games from 1 and turns
from 0. For seed s, game g and turn t, the site is 1 plus the low two bits
of SplitMix64's finalizer applied to s + g*0x9e3779b97f4a7c15 + t modulo
2^64. No wall clock, random device, scheduler or provider chooses a move.

- Unowned site: pay 300000000 to the treasury and assign the sole title
  in the same step. A title cannot be assigned a second time.
- Another player's site: pay the owner 50000000. Ownership stays fixed.
- Own site: stay. Insufficient cash: decline. Neither changes balances.
- A zero-based event index is unique within a game. Replay regenerates a
  fresh history from its inputs, never posts to an existing ledger and fails
  on changed, missing or extra bytes. A local transcript is not a signature.

Model limits are 1 to 64 games, 1 to 10000 turns per game and at most 100000
turns in total. The maximum total issued per game is 4000000000 units.
A payment cannot increase that total. Use checked integral arithmetic.

## Finite abstraction

The Allium session covers one title and one proposed effect from an authorised
scope. Available and balanced are input facts. The abstraction checks the
guards that admit a transfer and creation of a single title, with no other
ownership transition. Numeric conservation and the actual generator need
separate implementation comparisons. No lending, insolvency, auctions, linked
trades, provider adapter or approval policy is in this revision.
