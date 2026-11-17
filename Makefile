.PHONY: build test vet fmt fmt-fix lint check tidy up status down lab-test lab-test-restart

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
PROFILE ?= mini

up: build
	$(BIN) up --profile $(PROFILE)

status: build
	$(BIN) status

down: build
	$(BIN) down --yes

# Checks a running lab against its truth files (skips when no lab is up).
lab-test:
	go test -tags lab -count=1 -v ./test/lab/

# Same, plus a stop/start of both nodes (about a minute).
lab-test-restart:
	KUBERITO_TEST_RESTART=1 go test -tags lab -count=1 -v -timeout 10m ./test/lab/
