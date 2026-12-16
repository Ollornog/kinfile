# kinfile build targets. Requires Go (see go.mod for the version).
.PHONY: all test lint build clean golden

all: lint test build

test:
	go test ./...

lint:
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	go vet ./...

build:
	go build -trimpath -ldflags "-s -w" -o bin/kinfile ./cmd/kinfile

# Rewrite testdata/golden after an intended change; review the diff before committing.
golden:
	go test ./internal/cli -run Golden -update

clean:
	rm -rf bin
