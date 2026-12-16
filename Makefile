# kinfile build targets. Requires Go (see go.mod for the version).
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/Ollornog/kinfile/internal/cli.Version=$(VERSION)

.PHONY: all test lint build clean golden

all: lint test build

test:
	go test ./...

lint:
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	go vet ./...

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/kinfile ./cmd/kinfile

# Rewrite testdata/golden after an intended change; review the diff before committing.
golden:
	go test ./internal/cli -run Golden -update

clean:
	rm -rf bin
