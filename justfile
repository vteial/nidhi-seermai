# Default recipe lists available commands.
default:
    @just --list

# Build the oorangadi server binary.
build:
    go build -o bin/oorangadi ./cmd/server

# Build and run the server locally.
run: build
    ./bin/oorangadi

# Run all Go tests.
test:
    go test ./...

# Fail if any Go source file is not gofmt-formatted.
fmt-check:
    @unformatted="$(gofmt -l .)"; if [ -n "$unformatted" ]; then echo "Unformatted Go files:"; echo "$unformatted"; exit 1; fi

# Run go vet across all packages.
vet:
    go vet ./...

# Run all CI gates in order.
gates: fmt-check vet test build
