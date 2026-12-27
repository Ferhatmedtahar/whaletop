.PHONY: run demo test build

run:
	go run ./cmd/pipdock

demo:
	go run ./cmd/pipdock --demo

test:
	go vet ./...
	go test ./...

build:
	go build -o pipdock ./cmd/pipdock
