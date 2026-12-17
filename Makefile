.PHONY: run build test tidy migrate

DATABASE_URL ?= postgres://sinau:sinau@localhost:5433/sinau?sslmode=disable

run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./...

tidy:
	go mod tidy

migrate:
	go tool goose -dir migrations postgres "$(DATABASE_URL)" up
