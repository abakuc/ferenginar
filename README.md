# Ferenginar

Ferenginar is an original, deterministic property market for testing financial
software. A treasury issues funds to four participants. They purchase four
sites, pay rent, stay on their own sites or decline unaffordable payments.

## Try the offline model

From a clean Git checkout on Linux, install Git, Make, Go 1.27.4 and rustup.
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

## Scope

The [market rules](specs/market.md), [finite model](specs/market.allium),
[proof scope](proofs/README.md) and [walkthrough](docs/model.md) explain
what is covered. CI compares native Rust and Wasm outputs and records runtime
and memory measurements separately from the deterministic trace.

The default connected path deliberately refuses to run until the external
Latinum installation and authenticated client are available. No direct ledger,
broker or provider access. This is model evidence only. No customer data,
real funds, deployment, economic advice or independent qualification.

Public documentation is planned at https://abakuc.com/docs/ferenginar.
