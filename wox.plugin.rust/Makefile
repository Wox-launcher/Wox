.PHONY: clean test build publish help

CARGO := $(shell if [ -x "$$HOME/.cargo/bin/cargo" ]; then echo "$$HOME/.cargo/bin/cargo"; else echo cargo; fi)

help:
	@echo "Available commands:"
	@echo "  make clean      - Remove Cargo build artifacts"
	@echo "  make test       - Run wox-plugin unit tests"
	@echo "  make build      - Test the SDK, build the WASM fixture, and verify the crate package"
	@echo "  make publish    - Run build checks and publish wox-plugin to crates.io"

clean:
	$(CARGO) clean

test:
	@command -v "$(CARGO)" >/dev/null 2>&1 || { echo "cargo is required to test/publish Rust SDK" >&2; exit 1; }
	$(CARGO) test -p wox-plugin

build: test
	$(CARGO) check --target wasm32-wasip1 -p wox-plugin
	$(CARGO) build --release --target wasm32-wasip1 -p test-fixture-wasm
	$(CARGO) package -p wox-plugin --allow-dirty

# make sdk bumps Cargo.toml before publishing without committing first, so allow-dirty is intentional.
publish: build
	$(CARGO) publish -p wox-plugin --allow-dirty
