.PHONY: build test lint run

build:
	go build -o bin/smalltown ./cmd/smalltown

test:
	go test ./...

lint:
	gofmt -l . && test -z "$$(gofmt -l .)"
	go vet ./...

run: build
	./bin/smalltown run
