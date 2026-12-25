.PHONY: run build test lint

run:
	set -a; [ ! -f .env ] || . ./.env; go run ./cmd/parcels

build:
	go build -o bin/parcels ./cmd/parcels

test:
	go test ./...

lint:
	go vet ./...
	test -z "$$(gofmt -l .)"
