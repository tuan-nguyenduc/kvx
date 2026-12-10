BIN     := bin/kvx
PKG     := github.com/tuan-nguyenduc/kvx/internal/version
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

.PHONY: build run test test-integration lint demo clean

build:
	CGO_ENABLED=0 go build -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/kvx

run: build
	$(BIN)

test:
	go test -race ./...

# Talks to real Azure. Needs `az login` and a vault you own:
#   make test-integration KVX_IT_VAULT=kv-app-dev
test-integration:
	go test -tags integration -v -count=1 ./internal/azure/ -run Integration

lint:
	golangci-lint run

demo: build
	vhs demo.tape

clean:
	rm -rf bin
