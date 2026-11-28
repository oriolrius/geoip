GO        ?= go
LINT      ?= golangci-lint
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
CITY_DB   ?= /data/GeoLite2-City.mmdb
LDFLAGS   := -s -w -X main.version=$(VERSION)

.PHONY: all build test cover lint fmt vuln docker run clean

all: lint test build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o bin/geoip ./cmd/geoip

test:
	$(GO) test -race -count=1 ./...

cover:
	$(GO) test -covermode=atomic -coverprofile=coverage.out ./... && $(GO) tool cover -func=coverage.out | tail -1

lint:
	$(LINT) run ./...

fmt:
	$(LINT) fmt

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

docker:
	docker build --build-arg VERSION=$(VERSION) -t geoip:$(VERSION) .

run: build
	./bin/geoip -listen 127.0.0.1:8080 -city-db $(CITY_DB) -log-format text -pretty

clean:
	rm -rf bin coverage.out
