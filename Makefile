MODE ?= connected
PROVIDER ?= aws
SEED ?= 42
ifneq ($(filter stress%,$(MODE)),)
GAMES ?= 2
FILE ?= out/stress.jsonl
endif
ifneq ($(filter money%,$(MODE)),)
FILE ?= out/money.jsonl
endif
SYSTEM ?= reserve
LENGTH ?= $(if $(filter modern,$(SYSTEM)),12,20)
export SYSTEM LENGTH
GAMES ?= 1
TURNS ?= 32
STEPS ?= 32
FILE ?= out/market.jsonl
HUMAN ?= 0
HUMAN_FLAG = $(if $(filter 1 true yes,$(HUMAN)),--human)
export MODE PROVIDER SEED GAMES TURNS STEPS FILE
.PHONY: build simulate replay report tui explore intro version verify verify-tui
export FERENGINAR_REVISION := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
export FERENGINAR_VERSION := $(shell awk -F'"' '/^version = /{print $$2;exit}' Cargo.toml)
build:
	cargo build --locked --release --lib --target wasm32-unknown-unknown
	mkdir -p out
	go build -trimpath -ldflags "-X main.revision=$$(git rev-parse HEAD)" -o out/market ./cmd/market
simulate: build $(if $(filter stress%,$(MODE)),stress-build) $(if $(filter money%,$(MODE)),money-build)
	@case "$$MODE" in \
	  model) test -z "$$LATINUM_URL" && ./out/market -mode model -seed "$$SEED" -games "$$GAMES" -turns "$$TURNS" -file "$$FILE" $(HUMAN_FLAG) ;; \
	  connected) set -e; \
	    (cd domain && GOWORK=off go build -mod=readonly -trimpath -o ../out/connect ./cmd/connect); \
	    env -u LATINUM_URL ./out/market -mode model --prepare -seed "$$SEED" -games "$$GAMES" -turns "$$TURNS" -file "$$FILE" $(HUMAN_FLAG); \
	    exec ./out/connect "$$FILE" "$$PROVIDER" ;; \
	  stress-model) test -z "$$LATINUM_URL" && ./out/stress -mode model -seed "$$SEED" -games "$$GAMES" -steps "$$STEPS" -file "$$FILE" ;; \
	  stress) set -e; \
	    (cd domain && GOWORK=off go build -mod=readonly -trimpath -o ../out/connect ./cmd/connect); \
	    env -u LATINUM_URL ./out/stress -mode model -seed "$$SEED" -games "$$GAMES" -steps "$$STEPS" -file "$$FILE"; \
	    exec ./out/connect stress "$$FILE" "$$PROVIDER" ;; \
	  money-model) test -z "$$LATINUM_URL" && ./out/money -mode model -system "$$SYSTEM" -seed "$$SEED" -length "$$LENGTH" -file "$$FILE" ;; \
	  money) set -e; \
	    (cd domain && GOWORK=off go build -mod=readonly -trimpath -o ../out/connect ./cmd/connect); \
	    env -u LATINUM_URL ./out/money -mode model -system "$$SYSTEM" -seed "$$SEED" -length "$$LENGTH" -file "$$FILE"; \
	    exec ./out/connect money "$$FILE" "$$PROVIDER" ;; \
	  money-complete) set -e; \
	    (cd domain && GOWORK=off go build -mod=readonly -trimpath -o ../out/connect ./cmd/connect); \
	    env -u LATINUM_URL ./out/money -mode model -system reserve -seed "$$SEED" -length 300 -file "$$FILE"; \
	    exec ./out/connect money-complete "$$FILE" "$$PROVIDER" ;; \
	  compete) set -e; \
	    (cd domain && GOWORK=off go build -mod=readonly -trimpath -o ../out/connect ./cmd/connect); \
	    test ! -e "$$FILE"; ./out/connect compete-plan >"$$FILE"; \
	    exec ./out/connect compete "$$FILE" "$$PROVIDER" ;; \
	  *) echo 'Expected MODE=model, connected, stress, stress-model, money, money-model, money-complete or compete' >&2; exit 2 ;; \
	esac
replay: build $(if $(filter stress%,$(MODE)),stress-build) $(if $(filter money%,$(MODE)),money-build)
	$(if $(filter money%,$(MODE)),./out/money -mode replay -file "$$FILE",$(if $(filter stress%,$(MODE)),./out/stress -mode replay -file "$$FILE",./out/market -mode replay -file "$$FILE" $(HUMAN_FLAG)))
report: build
	@./out/market -mode report -file "$$FILE"
intro: version
version:
	@cargo +1.99.0 build --quiet --locked --manifest-path explorer/Cargo.toml
	@./explorer/target/debug/market-explorer --version
export INTRO SOUND REDUCE_MOTION
tui explore: build
ifeq ($(GRAPHS),1)
	@cargo build --quiet --locked --manifest-path mermaid/Cargo.toml
endif
	@cargo +1.99.0 build --quiet --locked --manifest-path explorer/Cargo.toml
	@export FERENGINAR_GRAPHS=$(if $(filter 1,$(GRAPHS)),1,0); \
	if [ "$@" = tui ]; then ./explorer/target/debug/market-explorer --home; \
	else ./out/market --mode report --tui --file "$$FILE"; fi
verify-tui: build
	cargo fmt --manifest-path mermaid/Cargo.toml --check
	cargo build --locked --manifest-path mermaid/Cargo.toml
	printf "flowchart LR\n A[P1] --> B[Rent 5]\n B --> C[P2]\n" | mermaid/target/debug/mermaid-cells | grep -F "Rent 5"
	cargo +1.99.0 fmt --manifest-path explorer/Cargo.toml --check
	cargo +1.99.0 clippy --locked --manifest-path explorer/Cargo.toml --all-targets -- -D warnings
	cargo +1.99.0 test --locked --manifest-path explorer/Cargo.toml
	@set -eu; d=$$(mktemp -d); trap 'rm -f "$$d/trace" "$$d/invalid" "$$d/refused"; rmdir "$$d"' EXIT; \
	./out/market -mode model -seed 42 -games 4 -turns 500 -file "$$d/trace"; \
	./out/market --mode report --compared-jsonl --file "$$d/trace" | cmp "$$d/trace" -; \
	head -n 1 "$$d/trace" >"$$d/invalid"; \
	if ./out/market --mode report --compared-jsonl --file "$$d/invalid" >"$$d/refused" 2>/dev/null; then exit 1; fi; \
	test ! -s "$$d/refused"; \
	PLAYBACK_FIXTURE="$$d/trace" cargo +1.99.0 test --locked --manifest-path explorer/Cargo.toml every_playback_prefix -- --ignored
verify: build energy-build stress-build money-build
	cargo fmt --check
	cargo clippy --locked --all-targets -- -D warnings
	cargo test --locked
	cargo run --locked --quiet --bin trace >out/native.trace
	cmp scenarios/first.trace out/native.trace
	go vet ./...
	go test -count=1 -race ./...

.PHONY: energy energy-build
energy-build:
	cargo build --locked --release --bin energy --target wasm32-unknown-unknown
	mkdir -p out
	go build -trimpath -o out/energy ./cmd/energy
energy: energy-build
	@./out/energy

.PHONY: benchmark
# Three fresh installations each. Start it by hand; pull requests never do.
WORKLOAD ?= plain
export WORKLOAD
benchmark: STEPS = 200
benchmark: stress-build money-build
	@set -e; plan="out/benchmark-$$WORKLOAD-$$PROVIDER.plan.jsonl"; \
	if [ "$$WORKLOAD" = money ]; then ./out/money -mode model -system reserve -length 300 -file "$$plan"; fi; \
	if [ "$$WORKLOAD" = stress ]; then ./out/stress -mode model -seed "$$SEED" -games 2 -steps "$$STEPS" -file "$$plan"; fi; \
	(cd domain && GOWORK=off go build -mod=readonly -trimpath -o ../out/connect ./cmd/connect); \
	exec ./out/connect benchmark "$$WORKLOAD" "$$plan" "$$PROVIDER" "$$(git rev-parse HEAD)"

.PHONY: money-build
money-build:
	cargo build --locked --release --bin money --target wasm32-unknown-unknown
	mkdir -p out
	go build -trimpath -ldflags "-X main.revision=$$(git rev-parse HEAD)" -o out/money ./cmd/money

.PHONY: stress-build
stress-build:
	cargo build --locked --release --bin stress --target wasm32-unknown-unknown
	mkdir -p out
	go build -trimpath -ldflags "-X main.revision=$$(git rev-parse HEAD)" -o out/stress ./cmd/stress
