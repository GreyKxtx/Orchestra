.PHONY: dev build test

dev:
	cd web && npm install
	GREENHOUSE_TOKEN=dev go run . -addr :8090 & cd web && npm run dev; kill %1

build:
	cd web && npm ci && npm run build
	go build -o greenhouse .

test:
	go vet ./...
	go test ./...
	cd web && npm test
