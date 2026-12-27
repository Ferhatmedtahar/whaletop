.PHONY: run demo test build web art

run:
	go run ./cmd/pipdock

demo:
	go run ./cmd/pipdock --demo

test:
	go vet ./...
	go test ./...

build:
	go build -o pipdock ./cmd/pipdock

# the live demo on the website: Pip compiled to WebAssembly
web:
	GOOS=js GOARCH=wasm go build -ldflags="-s -w" -trimpath -o site/public/pip.wasm ./cmd/pipweb
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" site/public/

# the website's mood pictures and favicon, drawn from the real sprites
art:
	PIP_ART=$(CURDIR)/site/public go test ./internal/scene -run TestExportArt -count=1
