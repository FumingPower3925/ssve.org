# Everything goes through the Go toolchain: cmd/build makes the site, the
# rest are plain go commands. FLAGS are the ones cmd/build compiles with
# (a test of cmd/build holds the two together).
FLAGS := -trimpath -buildvcs=false -tags mygo_noinspector -ldflags="-s -w -X github.com/egoist/mygo.production=1"

# For "make smoke": a Chromium to drive, and --experimental-websocket for
# Node 20 (Node 22 and later need no flag).
CHROME ?= chrome-headless-shell
NODEFLAGS ?=

.PHONY: all site pages wasm native serve test vet smoke clean

all: site

# The whole site, in dist/.
site:
	go run ./cmd/build

# The pages and scripts again, around the editor already in dist/.
pages:
	go run ./cmd/build -site-only

# The editor alone, compiled for the browser: does it build, how large is it.
wasm:
	GOOS=js GOARCH=wasm go build $(FLAGS) -o bin/ssve.wasm ./cmd/editor

# The editor as a desktop program.
native:
	go build $(FLAGS) -o bin/ssve-editor ./cmd/editor

# Build the site and serve it as its host would.
serve:
	go run ./cmd/build -serve 127.0.0.1:8080

# The tests, natively with the race detector and in WebAssembly under Node.
test:
	go test -race -count=1 ./...
	PATH="$$PATH:$$(go env GOROOT)/lib/wasm" GOOS=js GOARCH=wasm go test -count=1 ./internal/...

vet:
	test -z "$$(gofmt -l .)"
	go vet ./...
	GOOS=js GOARCH=wasm go vet -tags mygo_noinspector ./...

# The built site in a real browser: make smoke CHROME=/path/to/chrome
smoke: site
	node $(NODEFLAGS) scripts/smoke.mjs dist "$(CHROME)"

clean:
	rm -rf dist bin
