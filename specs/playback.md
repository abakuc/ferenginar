# Offline explorer and playback contract

The Go host refuses mismatched trace bytes before opening the explorer. Report
comparison excludes source revision only. It never represents strict replay,
actual settlement, a live game or an independent verdict. Neither the terminal
nor a renderer can submit instructions. The viewer receives the compared bytes.

G opens the selected game paused at event zero (or at the selected journal
event). Space starts or pauses. While running one tick advances exactly one
event. Reaching the last event stops the clock. Seeking pauses it. Home, End
and arrows stay within this game. Escape returns to the prior selection.
Changing speed changes timing only. Issuance precedes turn zero.

For a visible index i, derive all positions, gross flows, title assignments,
counts and charts exclusively from events 0 through i inclusive. A decline or
stay moves zero. Charts can sample that prefix. The displayed event and
current positions must be exact. In the optional Mermaid view draw the
current action using fixed labels and exact units. A failed diagram must
leave the accounting data visible with an explicit unavailable indication.
The diagram has no authority to determine amounts or acceptance.

## Evidence boundary

The finite model abstracts index and last-event checks into a bounded, aligned
prefix input. A successful comparison is another input. The transitions check
admission, running, pause, step, finish and restart. Unavailable events leave
state unchanged. Concrete tests must check those inputs, paused ticks, exact
amounts, no future values, game boundaries and end handling. This model cannot
verify the parser, pixels, actual event timing or third-party renderers.
