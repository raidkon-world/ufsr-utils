.PHONY: test build install clean testdata cover

SRC := src
BIN := bin
TOOLS := ufsr ufcat ufls
VERSION := $(shell cat VERSION 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/raidkon-world/ufsr-utils/version.Version=$(VERSION)

test: testdata
	cd $(SRC) && GOWORK=off go test ./cmd/ufsr/... ./cmd/ufcat/... ./cmd/ufls/... ./ufsr/...

cover: testdata
	cd $(SRC) && GOWORK=off go test ./cmd/ufsr/... ./cmd/ufcat/... ./cmd/ufls/... ./ufsr/... -coverprofile=coverage.out -covermode=atomic
	@cd $(SRC) && GOWORK=off go tool cover -func=coverage.out | tail -1 | awk '{print $$3}' | tr -d '%' | awk '$$1>=100 {ok=1} END { if (!ok) { print "coverage below 100%"; exit 1 } }'
	@echo "coverage: 100%"

testdata:
	@mkdir -p $(SRC)/testdata
	cd $(SRC) && GOWORK=off go run ./cmd/mktestdata

build: $(addprefix $(BIN)/,$(TOOLS))

$(BIN)/%:
	@mkdir -p $(BIN)
	cd $(SRC) && GOWORK=off go build -ldflags="$(LDFLAGS)" -o ../$@ ./cmd/$*

install: build
	install -m 0755 $(addprefix $(BIN)/,$(TOOLS)) $(DESTDIR)/usr/local/bin/

clean:
	rm -rf $(BIN) $(SRC)/dist $(SRC)/testdata/hello.ufsr $(SRC)/testdata/hello-src
