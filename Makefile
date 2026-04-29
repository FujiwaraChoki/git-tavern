.PHONY: run runner build test tidy clean db-up db-down

run:
	set -a; [ ! -f .env ] || . ./.env; set +a; DATABASE_URL=$${DATABASE_URL:-postgres://gittavern:gittavern@127.0.0.1:55432/gittavern?sslmode=disable} go run ./cmd/gittavern

build:
	go build -o dist/gittavern ./cmd/gittavern
	go build -o dist/gittavern-runner ./cmd/gittavern-runner

runner:
	GITTAVERN_URL=$${GITTAVERN_URL:-http://127.0.0.1:8080} go run ./cmd/gittavern-runner start

test:
	TEST_DATABASE_URL=$${TEST_DATABASE_URL:-postgres://gittavern:gittavern@127.0.0.1:55432/gittavern?sslmode=disable} go test ./...

db-up:
	docker compose -f infra/docker-compose.yml up -d

db-down:
	docker compose -f infra/docker-compose.yml down

tidy:
	go mod tidy

clean:
	rm -rf dist .gittavern-data
