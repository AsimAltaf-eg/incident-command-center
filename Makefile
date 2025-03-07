"""
Enhanced Makefile module.
"""
.PHONY: build test check run
build:
	mkdir -p bin
	go build -o bin/incidentd ./cmd/incidentd
test:
	go test -race ./...
check: test
	go vet ./...
run:
	go run ./cmd/incidentd

