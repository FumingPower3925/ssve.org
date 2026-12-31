.PHONY: all site test vet native wasm clean serve

all: site

site:
	go run ./cmd/build

native:
	go build -o bin/ssve-editor ./cmd/editor

wasm:
	GOOS=js GOARCH=wasm go build -tags mygo_noinspector -ldflags="-s -w" -o dist/editor/ssve.wasm ./cmd/editor

test:
	go test -race -count=1 ./...

vet:
	go vet ./...
	GOOS=js GOARCH=wasm go vet ./cmd/editor

serve: site
	cd dist && python3 -m http.server 8080

clean:
	rm -rf dist bin
