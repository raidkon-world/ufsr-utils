.PHONY: test build install clean testdata cover

BIN := bin
TOOLS := ufsr ufcat ufls
VERSION := $(shell cat version.txt 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/raidkon-world/ufsr-utils/version.Version=$(VERSION)

test: testdata
	GOWORK=off go test ./cmd/ufsr/... ./cmd/ufcat/... ./cmd/ufls/... ./ufsr/... ./internal/codec/... ./internal/ufsrfs/...

cover: testdata
	GOWORK=off go test ./cmd/ufsr/... ./cmd/ufcat/... ./cmd/ufls/... ./ufsr/... ./internal/codec/... -coverprofile=coverage.out -covermode=atomic
	@pct=$$(GOWORK=off go tool cover -func=coverage.out | tail -1 | awk '{print $$3}' | tr -d '%'); \
	echo "total coverage: $${pct}%"; \
	awk "BEGIN { exit !($${pct} >= 100) }" || (echo "coverage below 100%"; exit 1)

testdata:
	@mkdir -p testdata
	GOWORK=off go run ./cmd/mktestdata

build: $(addprefix $(BIN)/,$(TOOLS))

$(BIN)/%:
	@mkdir -p $(BIN)
	GOWORK=off go build -ldflags="$(LDFLAGS)" -o $(BIN)/$@ ./cmd/$*

install: build
	install -m 0755 $(addprefix $(BIN)/,$(TOOLS)) $(DESTDIR)/usr/local/bin/

clean:
	rm -rf $(BIN) dist testdata/hello.ufsr testdata/hello-src
