.PHONY: build test vet fmt fmt-fix lint check tidy up status down

BIN := bin/kuberito

build:
	go build -trimpath -o $(BIN) ./cmd/kuberito

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

fmt:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

fmt-fix:
	gofmt -w .

lint: fmt vet
	@if [ -x "$$HOME/go/bin/staticcheck" ]; then $$HOME/go/bin/staticcheck ./...; else echo "staticcheck not installed, skipped"; fi

check: lint test build

tidy:
	go mod tidy

# Lab lifecycle through the built binary (needs a Docker engine: OrbStack, Colima, Docker Desktop).
up: build
	$(BIN) up

status: build
	$(BIN) status

down: build
	$(BIN) down --yes
