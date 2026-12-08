.PHONY: clean test build publish help

help:
	@echo "Available commands:"
	@echo "  make clean      - Remove Cargo build artifacts"
	@echo "  make test       - Run wox-plugin unit tests"
	@echo "  make build      - Test and verify crate package"
	@echo "  make publish    - Test and publish wox-plugin to crates.io"

clean:
	cargo clean

test:
	@command -v cargo >/dev/null 2>&1 || { echo "cargo is required to test/publish Rust SDK" >&2; exit 1; }
	# Isolate wox-plugin from workspace example members during test and packaging.
	cargo test -p wox-plugin

build: test
	cargo package -p wox-plugin --allow-dirty

# make sdk bumps Cargo.toml before publishing without committing first, so allow-dirty is intentional.
publish: test
	cargo publish -p wox-plugin --allow-dirty
