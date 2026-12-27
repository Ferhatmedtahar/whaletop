.PHONY: run demo test build web art

run:
	go run ./cmd/whaletop

demo:
	go run ./cmd/whaletop --demo

test:
	go vet ./...
	go test ./...

build:
	go build -o whaletop ./cmd/whaletop

# the live demo on the website: Whaletop compiled to WebAssembly
web:
	GOOS=js GOARCH=wasm go build -ldflags="-s -w" -trimpath -o site/public/whaletop.wasm ./cmd/web
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" site/public/

# the website's mood pictures and favicon, drawn from the real sprites
art:
	WHALETOP_ART=$(CURDIR)/site/public go test ./internal/scene -run TestExportArt -count=1
