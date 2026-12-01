export GOTOOLCHAIN ?= auto

VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
VERSION_PKG := github.com/ghchinoy/go-rmscene/internal/version
LDFLAGS := -s -w -X $(VERSION_PKG).Version=$(VERSION) -X $(VERSION_PKG).Commit=$(COMMIT) -X $(VERSION_PKG).Date=$(BUILD_DATE)

.PHONY: build test vet fmt lint vulncheck fetch-corpus test-corpus bench fuzz clean

build:
	mkdir -p bin
	go build -trimpath -ldflags="$(LDFLAGS)" -o bin/rmscene ./cmd/rmscene

test:
	go test -race -count=1 -v ./...

vet:
	go vet ./...

fmt:
	gofmt -s -w .

lint:
	golangci-lint run ./...

vulncheck:
	govulncheck ./...

fetch-corpus:
	./scripts/fetch-corpus.sh

test-corpus:
	RMS_CORPUS_DIR=testdata/corpus go test -v -run 'TestCorpus|TestWriteBlocks_CorpusRoundTrip' .

bench:
	go test -bench=. -benchmem -run=^$$ .

fuzz:
	go test -fuzz=FuzzReadTree -fuzztime=10s .
	go test -fuzz=FuzzParseMarkdown -fuzztime=10s .

clean:
	rm -rf bin dist testdata/corpus
