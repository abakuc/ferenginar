# Market vocabulary

Use one isolated synthetic game per tenant and ledger scope. The operator
binds the exact package digest to that scope. A game reference never grants
access. Each player maps to a participant account and each game to a treasury.
A title can have at most one owner. Multiple players can participate in the
same obligation. The graph neither determines who pays nor authorises payment.
The engine decides direction and amount. The ledger enforces financial policy.

The catalogue only projects templates. Removal must invalidate the projection
and preserve the original definition for audit. Reconstruct financial positions
from transfer references, asset, scale, debit and credit account IDs and whole
amounts independently of display labels. The fixture covers a synthetic journal
only. The connected adapter removes the projection before reading back statements and reconciling all five accounts.

Run `cd domain && go test -race ./...` against the pinned public Latinum
catalogue. This separate test module keeps the model usable without Latinum.
