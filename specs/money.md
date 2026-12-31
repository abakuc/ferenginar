# Money lab, revision 1

Status: the owner approved these rules on
[31 December 2026](https://github.com/abakuc/ferenginar/pull/41#issuecomment-8258382705).
Both systems of this revision are built. The [property market](market.md) and
the [stress market](stress.md) keep their rules.

## Purpose

The property market has one treasury that issues funds once. Participants pay
it back and eventually run out, because money returned to its issuer ceases to
exist. That is correct bookkeeping and raises the real question: where does new
money come from? The answer depends on the monetary system.

The lab runs small synthetic economies under different money rules through
Latinum. It has two uses.

1. Show how each system creates and destroys money, with every balance sheet
   agreeing at every event.
2. Give Latinum realistic linked entries to post and reconcile, and give the
   [benchmark](benchmark.md) a workload with known answers.

It is not a forecast. Behaviour such as who borrows is an assumption that we
choose. A result shows what follows from the stated rules, not what a country
should do or what will happen.

## Systems

| System | New money comes from | Limited by | Status |
| --- | --- | --- | --- |
| Fractional reserve | Bank loans | Reserves and the required ratio | This revision |
| Modern banking | Bank loans | Bank capital, borrowers and the policy rate | This revision |
| Fixed supply | Nowhere, or slow mining | The supply rule | Later revision |
| Currency-issuing government | Public spending, removed by tax | Policy | Later revision |
| Currency union member | Tax, borrowing or exports. It cannot issue | Lenders and trade | Later revision |
| Mutual credit | Loans between members | Agreed credit lines | Later revision |

Each later system needs its own reviewed rules. The table does not approve
them.

## Accounts

Use one ledger, two banks and a central bank. One model dollar is 1000000
units. Every account names whose book it is in.

| Book | Debit-normal | Credit-normal |
| --- | --- | --- |
| Central bank | securities, lending to a, lending to b | due to a, due to b |
| Bank a, bank b | reserves, loans | deposits, borrowing, equity |

The public has no book here. Its deposits and debts are the mirror of the
banks' deposits and loans. A complete public sector belongs to a later
revision.

One real event often needs several entries in several books. Latinum can link
two, so an event may take more than one instruction. Every instruction must
balance. Agreement between books is checked when the event ends.

| Event | Entries, debit then credit |
| --- | --- |
| Central bank buys securities from a customer of bank a | securities / due to a, linked with a reserves / a deposits |
| Bank a lends | a loans / a deposits |
| Customer of a pays customer of b | a deposits / a reserves, linked with due to a / due to b, then b reserves / b deposits |
| Bank a borrows from the central bank | lending to a / due to a, linked with a reserves / a borrowing |
| Customer of a repays | a deposits / a loans |
| Customer of a pays interest | a deposits / a equity |
| Bank a writes off a loan | a equity / a loans |
| Customer of a buys shares in bank a | a deposits / a equity |

Lending and buying securities create deposits. Repayment, interest and buying
bank shares destroy them. A payment moves them.

## System one: fractional reserve

This reproduces the worked example in
[Modern Money Mechanics](https://en.wikisource.org/wiki/Modern_Money_Mechanics),
published by the Federal Reserve Bank of Chicago, 1994 edition. It is a
teaching model. The booklet itself calls a fixed multiplier an
oversimplification.

1. The central bank buys 10000 dollars of securities from a customer of bank a.
2. The bank that last received reserves lends its whole excess. Excess is
   reserves less 10 percent of deposits, with the requirement rounded up to a
   unit.
3. The borrower pays the full amount to a customer of the other bank.
4. Repeat steps 2 and 3 until the excess is zero.

The booklet uses a new group of banks for each stage. Two alternating banks
give the same totals, because each has no excess after lending.

| After stage | Total deposits in the booklet, dollars |
| --- | --- |
| 0 | 10000 |
| 1 | 19000 |
| 2 | 27100 |
| 3 | 34390 |
| 10 | 68619 |
| 20 | 89058 |
| Final | 100000, with loans of 90000 |

A separate calculation with these rounding rules matches every row to the
dollar. It stops after 224 stages and 673 instructions, with 13 units less in
deposits than 100000 dollars. Its debits total 379999999948 units, which is
below the installation's hourly limit.

Then run the reverse case. The central bank sells 10000 dollars of securities,
and banks call in loans until the required ratio holds again. No bank can settle
a sale larger than its reserves, so customers of bank a buy up to its reserves
and customers of bank b buy the rest. That takes back every reserve, so both
banks must call every loan and all money disappears. Every account must end at
zero.

## System two: modern banking

There is no reserve ratio. The United States has had a
[zero requirement](https://www.federalreserve.gov/monetarypolicy/reservereq.htm)
since March 2020. The
[Bank of England](https://www.bankofengland.co.uk/quarterly-bulletin/2014/q1/money-creation-in-the-modern-economy)
describes most money as created by commercial banks making loans, without
multiplying up central bank money. No published figures give known answers
here. The numbers below are chosen for the test and describe no real bank.

Opening: the central bank buys 10000 dollars of securities from customers of
each bank, and customers of each bank buy 200 dollars of its shares. The owner lowered this from
1000 on 31 December 2026, because no bank then ever came near its capital limit.

Run 1 to 60 periods. In each period take bank a, then bank b, in this order.

1. **Request.** A customer asks for 1 to 1000 whole dollars. The bank lends if
   its equity is at least 8 percent of loans after lending. Otherwise it
   declines and the reason is recorded.
2. **Payment.** For an odd draw, the borrower pays the amount to a customer of
   the other bank. If reserves are short, the bank first borrows exactly the
   shortage from the central bank.
3. **Interest.** Customers pay half a percent of outstanding loans, rounded
   down to a unit.
4. **Repayment.** Customers repay 0 to 10 percent of outstanding loans, in
   whole percent, rounded down to a unit.
5. **Default.** One draw in sixteen writes off 1 to 100 whole dollars, up to
   the outstanding loans.

A step whose amount would exceed available deposits uses what is available,
and says so. A write-off larger than equity ends the run as `bank-failed`,
which is a valid result. Settling the failed bank belongs to
[#8](https://github.com/abakuc/ferenginar/issues/8).

Every period consumes eight draws per bank, from the generator in the stress
market with game number 1 for bank a and 2 for bank b. In order they decide
request size, payment, repayment percent, whether a default occurs, default
size, and three unused.

### Comparing the two systems

Give both systems the same loan requests. Show each of these.

- With ample capital and no excess reserves, system one stops lending and
  system two continues.
- With ample reserves and no spare capital, system two stops lending and
  system one continues.
- Repaying a loan reduces deposits in both.

These follow from the rules. They are tests of the implementation and not
discoveries about economies.

## Checks

The model derives every event and total before anything is sent. After every
instruction apply the five checks of the [stress market](stress.md), with its
rules on stopping, unknown outcomes and results. At the end of every event
also require all of these from Latinum's own balances.

6. **Mirrors agree.** Each bank's reserves equal what the central bank owes
   it. Each bank's borrowing equals the central bank's lending to it.
7. **Balance sheets balance.** Assets equal liabilities plus equity in each
   bank and in the central bank.
8. **Money is explained.** The change in total deposits equals the loans and
   purchases in that event, less repayments, interest and share purchases.
9. **No account in minus.** This covers every account of every book, after
   every instruction and not only at the end of an event. A credit-normal
   account never has more debits, posted and held, than credits posted. A
   debit-normal account never has more credits, posted and held, than debits
   posted. There are no exceptions, including the central bank.

10. **Published totals.** For system one, deposits after stages 0, 1, 2, 3, 10
    and 20 equal the booklet to the dollar.

The central bank's balance sheet in check 7 repeats what the others imply. If
every entry balances and both banks balance, it must too. It is kept because it
is cheap to read.

Plant at least these faults in the test ledger, each caught by the check
named: post only one book of an event (6), lose a write-off (2), create a
deposit without a loan (8), pay between banks without moving reserves (6),
round the reserve requirement down (2), settle a payment before borrowing the
missing reserves (9), repay more than is owed (9) and write off more than the
equity (9).

The hourly limit of the installation is 1000000000000 units. The
implementation must check before sending that a run stays below it and within
1024 instructions. Reduce the length, never the checks.

Some of these are mistakes a wrong plan and a wrong ledger could share. Test
them that way too: change both alike, so that checks 1 to 5 agree, and confirm
that only the named check objects.

## Refusal by Latinum

Latinum [refuses](https://github.com/abakuc/latinum/pull/123) any entry that
would put an account in minus. Every run attempts four, each one unit too much,
and requires the exact reason. System one makes them after its last stage and
system two after its opening.

1. A payment above the bank's reserves.
2. A repayment above the loans.
3. A write-off above the equity.
4. A sale of securities the central bank does not hold.

A refused pair must leave both halves unposted. A write-off that fails a bank is
also sent, and must be refused.

## Running it

Add `MODE=money` and `MODE=money-model` to `make simulate`, with
`SYSTEM=reserve` or `SYSTEM=modern`. Economic decisions stay in Rust,
orchestration in Go. `LENGTH` sets the most stages or the number of periods. A
pull request runs system one to stage 20 and system two for 12 periods with seed
2047, once each. That seed declines loans, has a default and ends when a bank
fails. Longer runs start by hand.

The report gives deposits, loans, reserves, borrowing, equity, declines and
defaults for every event. It has no score and ranks no system.

## Known weaknesses

The weaknesses of the stress market apply. In addition:

| ID | Weakness | Effect |
| --- | --- | --- |
| M1 | Demand, repayment and default are random draws and do not react to rates or prices | No claim about behaviour or stability |
| M2 | There are no prices, output, wages, government or trade | No claim about inflation or growth |
| M3 | An event across books can take two instructions | Books may disagree between them |
| M4 | Only system one has published answers | System two is checked for consistency, not realism |
| M5 | Some events are rare. In 40000 seeds of 60 periods, a bank failed in 541 and borrowed reserves in 769. No bank borrowed within 12 periods | Borrowing is tested in the model. A run through Latinum shows it only with a longer, chosen seed |

## Model

The [finite model](money.allium) covers one event. It is applied only if the
rules permit it and it is funded. It is complete only if the books agree and
the change in money is explained. It proves nothing about arithmetic, the
generator or an economy.
