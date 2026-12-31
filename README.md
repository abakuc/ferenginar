# Ferenginar

Ferenginar is an original, deterministic property market for testing financial
software. A treasury issues funds to four participants. They purchase four
sites, pay rent, stay on their own sites or decline unaffordable payments.

Run `make -s energy` for a separate [synthetic EV charging replay](specs/energy.md).

## Terminal home

Run `make -s tui GRAPHS=1` for the terminal menu with optional diagrams,
or `make -s tui` for the standard viewer. No trace is needed to start.
On a clean checkout choose **New simulation**. Tab between fields, Delete
to clear, then Enter to run. Existing traces are never overwritten. After
a run, press Enter to return, then Enter to open **Market Explorer**.
Press **?** for the [manual](docs/explorer.md) beside the current view.
Left and Right switch sections. Up and Down scroll. Esc, q or ? closes
the manual. Playback stays paused until Space. Press **t** to browse
saved traces from home, inside Market Explorer or during playback.
Use the arrows and Enter to choose. Esc cancels. Inside the explorer a
switch runs report comparison before replacing the current view. Home
keeps its own selection. **f** still cycles files at home. **q** leaves the
explorer and returns to the menu. The other actions execute the listed
Make targets, including local verification. They cannot issue a proof receipt.

The explorer imports [Origin](https://github.com/abakuc/design-system/tree/bd6089c06eef95c3d5c2ca8fdc5ec09dc0f39786/terminal/origin) from the Abakuc design system. The explorer pins the component revision in Cargo and supplies its own version, revision and links.

The menu opens immediately. Press **v** for Version.
The 18.5-second ASCII opening follows a dot into a rotating spiral
that flattens into a brain.
The brain becomes a whale swimming past galaxies.
It dives between chips and breaks into butterflies that slowly form the wave.
The sequence ends with the Abakuc
light wave above the build details and links. Press a key to skip to the
wave and another to return. Set `REDUCE_MOTION=1` for the still screen or
`NO_COLOR=1` for monochrome ASCII. Redirected version output is plain text.
Sound is opt-in.
`SOUND=1` uses FFplay and caches the checksum-verified terminal
[Origin cut and score](https://github.com/abakuc/design-system/tree/e69a81b50029ca1da0d5c9dfdbfd6379c8846644/media/origin/v1)
on first playback. The full film remains available there.

```sh
make -s version                 # animated version screen
make -s version SOUND=1         # with the full score at double speed
make -s tui INTRO=1             # play before home unless REDUCE_MOTION=1
make -s explore GRAPHS=1        # directly open the selected trace
```

## Run against a disposable Latinum installation

On Linux x86-64 with the model toolchain, Docker Compose, OpenSSL, curl,
tar and unzip, use a fresh output path for each run.

```sh
make simulate PROVIDER=aws SEED=42 GAMES=2 TURNS=96 FILE=out/connected.jsonl
```

Choose aws, cloudflare or gcp. The connected default checks the pinned
Latinum archive, starts a private installation and verifies scoped TLS
readiness. No cloud account is needed. Wait for the final comparison and
cleanup before using the results. The JSONL file is the model input.
Its .receipts companion records accepted requests and reconciliation
after package removal. Keep .install.log private. A failure preserves
diagnostics and never switches to offline success. Do not resubmit an
unknown outcome. Reconcile the original request first.

For an operator-managed synthetic target, set LATINUM_URL and independently
approve the same HTTPS origin in LATINUM_ALLOWED_ORIGIN. Set LATINUM_TOKENS_FILE
to a private JSON array of scoped bearer sessions, in synthetic-1,
synthetic-2 order. The operator handles renewal. No external target is
started or stopped. Use fresh scopes per run. Game N uses ledger 80000+N.
The current bound is 1024 instructions per game, including registrations
and both steps of each purchase. See [connected execution](specs/connected.md).

### Stress market

The stress market sends seeded mixtures of valid and invalid instructions and
compares Latinum's answer, balances and journal after every one. It stops at
the first difference. There is no score.

```sh
make simulate MODE=stress PROVIDER=aws SEED=42 GAMES=2 STEPS=32
make simulate MODE=stress-model SEED=7 STEPS=200 FILE=out/plan.jsonl
make replay MODE=stress FILE=out/plan.jsonl
```

The second and third commands plan and replay offline. A connected run ends as
passed, failed or inconclusive, and lists what it cannot show. Every run also
tries to overspend and fails unless Latinum refuses. Read
[the rules](specs/stress.md) before relying on a result.

### Money lab

The money lab runs two small economies through Latinum. In both, banks create
money by lending. One is limited by reserves and must reproduce the totals in
[Modern Money Mechanics](https://en.wikisource.org/wiki/Modern_Money_Mechanics).
The other is limited by bank capital. After every event the books of both banks
and the central bank must agree, and every change in money must be explained.

```sh
make simulate MODE=money SYSTEM=reserve PROVIDER=aws
make simulate MODE=money SYSTEM=modern SEED=2047 LENGTH=12
make simulate MODE=money-model SYSTEM=reserve LENGTH=300 FILE=out/full.jsonl
```

It is not a forecast and ranks no system. See [the rules](specs/money.md).

### Benchmark

`make benchmark WORKLOAD=plain PROVIDER=aws` times answers and reconciliation in
three fresh installations. A run that does not reconcile completely gives no
times. See [the rules](specs/benchmark.md).

## Try the offline model

From a clean Git checkout on Linux, install Git, Make, Go 1.27.4 and rustup.
The optional explorer uses Rust 1.99.0. Install it with `rustup toolchain install 1.99.0 --profile minimal --component rustfmt,clippy`.

The pinned Rust 1.85.1 toolchain includes the wasm32-unknown-unknown target.
The first build downloads the toolchain and Go dependencies. Running the
compiled simulation uses no network, credentials, cloud account or ledger.

```sh
make simulate MODE=model SEED=42 GAMES=1 TURNS=32
make replay
make verify
```

Inspect `out/market.jsonl`. The header binds the seed, limits, Git revision,
rules and Wasm bytes. Each event identifies the game, index, site and two
accounts. The final line records positions and owners. Use a new path for
each run. Existing files are never overwritten.

```sh
make simulate MODE=model GAMES=4 TURNS=500 FILE=out/four.jsonl
make replay FILE=out/four.jsonl
```

Add `HUMAN=1` to simulation or replay for activity counts, exact scale-seven
positions and site ownership. The launcher also accepts `--human`.

```sh
make -s simulate MODE=model HUMAN=1 FILE=out/example.jsonl
make -s replay HUMAN=1 FILE=out/example.jsonl
make -s report FILE=out/market.jsonl
```

Report reads an existing trace and compares the engine, rules, events and
positions with a fresh model run. It excludes the source revision so an older
trace can be displayed. Use replay for the strict comparison.

Replay compares the complete file against a fresh execution using its recorded
inputs and the current build. Keep the original clean checkout and compiler
versions. Preserve the printed digest separately if origin or tamper evidence
matters. A matching replay alone cannot authenticate a scenario.

## Explore a saved trace

Run `make -s explore` or `make -s explore FILE=out/four.jsonl` from the checkout.
Use a Linux terminal at least 78 columns by 24 rows. At 34 rows or 156
columns the position history and transfer map appear together. The first
build needs curl, tar, xz, sha256sum and network access for the pinned
Gooey sources, Zig toolchain and Rust crates. No display server is needed.

Select Game 2 with Down, press Enter to see the accounts and press Enter
again to inspect P1’s events. Press `d` to isolate declines involving P1.
The lower panel shows the before and after positions of both parties.
The market table divides declines by all turns, including stays. The map
shows gross amounts paid from rows to columns. Sparklines sample positions
at the end of each interval. Inspect the journal for exact intermediate values.

| Key | Action |
| --- | --- |
| ↑ ↓ or k j | Move selection |
| Enter or → | Open game, then account |
| ← or Esc | Go back |
| m | Switch history and transfer map |
| a | Open all events for the current game |
| d | Toggle declined payments for the current selection |
| n or p | Next or previous game |
| Home, End, PgUp, PgDn | Jump to a boundary or move ten rows |
| q | Quit |

This is a read-only report. The Go launcher compares the exact trace bytes
with a model run, excluding the source revision, before passing those same
bytes to the viewer. Strict replay remains separate.

The experimental [Gooey](https://github.com/duanebester/gooey/tree/8ef2587163accb0b2ecdd604cdc336cd8cd464a3)
layout adapter computes the panel geometry in terminal cells through its
pinned internal Zig layout engine. Ratatui paints cells and Crossterm handles
input. This adapter is local to Ferenginar. The model requires none of these
dependencies. Run `make verify-tui` for the explorer checks.

### Play a recorded game

Press `g` to inspect event zero, or the currently selected journal event.
Space plays or pauses. Left and right step one event, Page Up and Page Down
step ten. Home and End seek to the first or last event. Use `+` or `-` for
1–32 events per second (target rate). Escape returns to the previous view.
Space at the end restarts. Playback covers the entire game even when opened
from a filtered journal. The first four events are issuance. Turn zero follows.

During playback the balances, counts, site titles and transfer map reflect
only the prefix through the visible event. The diagram shows the parties
and amount moved. Decline and Stay always move zero.

Run `make -s tui GRAPHS=1` for optional [graphs-tui](https://github.com/decisiongraph/graphs-tui)
Mermaid diagrams. Only generated Mermaid text is sent to the standalone
[helper](mermaid/README.md). The linked helper includes an AGPL dependency.
The plain viewer works without it. See the [playback specification](specs/playback.md)
and [proof scope](proofs/README.md).

## Scope

The [market rules](specs/market.md), [finite model](specs/market.allium),
[proof scope](proofs/README.md) and [walkthrough](docs/model.md) explain
what is covered. CI compares native Rust and Wasm outputs and records runtime
and memory measurements separately from the deterministic trace.

Synthetic fixtures only. No real funds, production support, economic advice or independent qualification.

Public documentation is planned at https://abakuc.com/docs/ferenginar.
