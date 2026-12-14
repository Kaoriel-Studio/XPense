.PHONY: dev-api dev-web build test lint check docker

dev-api:
	go run ./cmd/xpense

dev-web:
	cd web && npm run dev

build:
	cd web && npm ci && npm run build
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o xpense ./cmd/xpense

test:
	go test ./...
	cd web && npm run typecheck && npm test

lint:
	golangci-lint run ./...
	cd web && npm run lint

check: lint test

docker:
	docker compose up -d --build
