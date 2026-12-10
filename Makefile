# The repository's one check: formatting, vet, the WebAssembly build, every
# test, and a report of each test that took as long as the limit every test
# is meant to stay under.
.PHONY: check wasm

check: wasm
	test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...
	gotestsum --jsonfile bin/test-results.json -- -trimpath ./...
	go run ./cmd/test-duration-limit bin/test-results.json

# The released plugin: bin/sqlc-gen-odin.wasm and its SHA-256 for sqlc.yaml.
# -buildvcs=false keeps the checkout's tags and state out of the module, so
# the same commit builds the same bytes wherever it is built.
wasm:
	GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -o bin/sqlc-gen-odin.wasm .
	sha256sum bin/sqlc-gen-odin.wasm
