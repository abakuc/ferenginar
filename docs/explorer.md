# Market Explorer

## What am I looking at?

A trace is one saved run of the offline property market. It can
contain several games. Each game starts with four participants,
four unowned sites and a treasury. You inspect recorded decisions
and their financial effects here. No live money moves.

Seed determines the sequence of sites. Games counts independent
games in the file. Turns per game excludes four issuance events.
Each game has its own accounts, sites and event numbers.

## Start from home

Choose New simulation. Tab moves between seed, games and turns.
Delete clears a field. Enter runs the model. Esc cancels editing.
Use 1 to 64 games and 1 to 10,000 turns per game, with at most
100,000 turns in total. Existing files are preserved.

Press Enter after a run, then Enter again to explore its trace.
V plays the Abakuc opening and shows the application version.
Q leaves the explorer or quits from home.

## Choose a trace

T lists saved JSONL files in out/. The dot marks the current file.
Use arrows or J/K to move, Home/End to jump and Enter to select.
Esc cancels. File details are previews from the recorded header.

At home, selecting a file prepares it for the next action.
In the explorer, Enter compares the selected trace with the model.
Success opens its first game. Failure keeps the previous run.
Switching in the explorer lasts until you return to home.

## Inspect a game

Up/Down selects a game. Enter opens its accounts. Choose an account
and press Enter again for its journal. Left or Esc goes back.
N/P changes game. A shows all events. D toggles declines only.
Page Up/Down moves ten rows. Home/End jumps to either end.
M switches between position history and the transfer map.

The chart shows how positions changed. The flow table shows gross
movements between accounts. A position is the net of all debits
and credits. The sum of all five signed positions stays zero.

## Follow a transfer

G opens paused playback at the selected journal event or the start
of a game. Space starts or pauses. Left/Right moves one event.
Page Up/Down seeks ten events. Home/End jumps to the first or last.
Plus/minus changes speed. M changes the chart. Esc returns.

Playback shows only events up to and including the current event.
Opening help or the trace list pauses playback. Space resumes it.

## Read the amounts

The treasury issues 100 units to each participant by transfer.
A purchase pays 30 to the treasury and gives the buyer the site.
Rent pays 5 to the owner. Staying on your own site and declining
an unaffordable payment move zero. The journal records both.

Scale 7 means 10,000,000 stored units equal one displayed unit.
The first four events are issuance. Event 4 is turn 0.

## Comparison and replay

Explorer and Human report compare the recorded model output,
rules and engine bytes while excluding the source Git revision.
Strict replay also requires that revision. If a comparison fails,
keep the original trace and check the build that produced it.

Verify model runs local model tests. Verify terminal checks the
viewer and playback. Neither issues an independent qualification.
