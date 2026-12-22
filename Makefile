MODE ?= connected
SEED ?= 42
GAMES ?= 1
TURNS ?= 32
FILE ?= out/market.jsonl
HUMAN ?= 0
HUMAN_FLAG = $(if $(filter 1 true yes,$(HUMAN)),--human)
export MODE SEED GAMES TURNS FILE
.PHONY: build simulate replay report tui verify verify-tui
build:
	cargo build --locked --release --lib --target wasm32-unknown-unknown
	mkdir -p out
	go build -trimpath -ldflags "-X main.revision=$$(git rev-parse HEAD)" -o out/market ./cmd/market
simulate: build
	@test "$$MODE" = model && test -z "$$LATINUM_URL" || { echo "Connected mode unavailable. Use MODE=model for offline simulation." >&2; exit 1; }
	./out/market -mode model -seed "$$SEED" -games "$$GAMES" -turns "$$TURNS" -file "$$FILE" $(HUMAN_FLAG)
replay: build
	./out/market -mode replay -file "$$FILE" $(HUMAN_FLAG)
report: build
	@./out/market -mode report -file "$$FILE"
tui: build
	@cargo build --quiet --locked --manifest-path explorer/Cargo.toml
	@./out/market --mode report --tui --file "$$FILE"
verify-tui:
	cargo fmt --manifest-path explorer/Cargo.toml --check
	cargo clippy --locked --manifest-path explorer/Cargo.toml --all-targets -- -D warnings
	cargo test --locked --manifest-path explorer/Cargo.toml
verify: build
	cargo fmt --check
	cargo clippy --locked --all-targets -- -D warnings
	cargo test --locked
	cargo run --locked --quiet --bin trace >out/native.trace
	cmp scenarios/first.trace out/native.trace
	go vet ./...
	go test -count=1 -race ./...
