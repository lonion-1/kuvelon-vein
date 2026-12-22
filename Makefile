.PHONY: build test-race vet lint

build:
	go build ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

lint:
	@test -z "$$(gofmt -l .)" || (gofmt -l .; exit 1)
