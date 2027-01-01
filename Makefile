.PHONY: run build test test-race vet fmt verify tidy clean

BINARY := bin/addis-eats

run:
	go run ./cmd/api

build:
	go build -o $(BINARY) ./cmd/api

test:
	go test -v ./...

test-race:
	go test -race -v ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w ./cmd ./internal

tidy:
	go mod tidy

verify: fmt vet test build

clean:
	rm -rf bin uploads coverage.txt
