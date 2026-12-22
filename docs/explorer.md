# FERENGINAR(1)

## HOME

Run an offline property market.

### SYNOPSIS

    make -s tui

### COMMANDS

- `Up/Down` Select an action
- `Enter` Open the selection
- `t` Choose a saved trace
- `v` Show build details
- `q` Quit Ferenginar

### FIRST RUN

Choose New simulation. Press Enter
to run, then Enter to return and
Enter again to inspect the trace.

## EXPLORER

Inspect one game at a time.

### NAVIGATION

- `Up/Down` Select game or account
- `Enter` Open account or journal
- `Left` Return one level
- `n / p` Next or previous game
- `t` Switch trace
- `q` Leave the explorer

### VIEWS

- `m` Chart or transfer map
- `a` All journal events
- `d` Show declines only
- `g` Open paused playback
- `Space` Start playback

## JOURNAL

Inspect one recorded decision.

### COMMANDS

- `Up/Down` Select an event
- `PgUp/Dn` Move ten events
- `Home/End` First or last match
- `a` Clear account filters
- `d` Toggle declines only
- `n / p` Change game
- `g` Replay from selection
- `Esc` Return to previous view

### EXAMPLE

Press d to isolate declines. Press
g to inspect the positions when a
payment was declined.

## PLAYBACK

Inspect events in time order.

### COMMANDS

- `Space` Play or pause
- `Left/Right` Step one event
- `PgUp/Dn` Seek ten events
- `Home/End` First or last event
- `+ / -` Faster or slower
- `m` Chart or transfer map
- `t` Switch trace
- `Esc` Leave playback

### TIMING

Only events through the current
step count. Help and trace selection
pause playback. Space resumes it.

## TRACES

A trace stores one run as JSONL.

### SELECTION

- `t` List files in out/
- `Up/Down` Highlight a trace
- `Enter` Select the file
- `Esc` Keep the current file

The dot marks the current file.
Header values are previews only.

### SCOPE

Home keeps its own selection.
Explorer compares before switching.
A failed comparison keeps your view.

## SIMULATION

Choose New simulation on Home.

### OPTIONS

- `Seed` Reproduce site choices
- `Games` 1 to 64 per trace
- `Turns` 1 to 10,000 per game

Limit of 100,000 turns per trace.

### INPUT

- `Tab` Next field
- `Delete` Clear field
- `Enter` Run simulation
- `Esc` Cancel

Existing files are preserved.

## ACCOUNTING

Four players share four sites.

### EVENTS

- `Issue` Treasury pays 100 each
- `Buy` Pay 30 for a free site
- `Rent` Pay 5 to the owner
- `Stay` Own site, no payment
- `Decline` Too little cash, no move

### UNITS

10,000,000 stored units equal one
display unit. Positions sum to zero.
The map shows gross transfers.
The chart shows net positions.
Events 0 to 3 issue funds. Event 4
starts turn 0.

## VERIFICATION

### REPORT

Explorer and Human report compare
model output, rules and engine
bytes. The source revision can vary.

### STRICT REPLAY

    make replay FILE=out/run.jsonl

Requires the original Git revision.
Keep the trace if comparison fails.

### CHECKS

- `verify` Run model tests
- `verify-tui` Run viewer tests

Local checks grant no qualification.
No live money moves.
