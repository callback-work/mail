.PHONY: build test lint tidy

build:
	go build -trimpath -o callback-mail ./cmd/callback-mail

test:
	go test -race ./...

lint:
	golangci-lint run

tidy:
	go mod tidy
