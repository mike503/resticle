APP      := resticle
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.6.0-dev)
# Strip leading v from semver tags for artifact names / embedded version.
VERSION_STRIPPED := $(patsubst v%,%,$(VERSION))
GOOS    ?= $(shell go env GOOS)
GOARCH  ?= $(shell go env GOARCH)
BIN     := bin/$(APP)
DISTDIR := dist
DISTBIN := $(DISTDIR)/$(APP)-$(VERSION_STRIPPED)-$(GOOS)-$(GOARCH)
LDFLAGS := -s -w -X main.Version=$(VERSION_STRIPPED)
GOFLAGS := -trimpath

export CGO_ENABLED := 0

.PHONY: all build test report vet fmt tidy smoke dist dist-all dist-windows clean install

all: test build

build:
	go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/resticle

test:
	go test ./...

# End-to-end scenarios against real restic and tmux, written up as one HTML file.
# BIN_UNDER_TEST=path tests an existing binary instead of building one.
REPORT ?= $(DISTDIR)/$(APP)-test-report.html
report:
	RESTICLE_BIN="$(abspath $(BIN_UNDER_TEST))" RESTICLE_REPORT="$(REPORT)" go test -tags=scenario -count=1 ./test/scenarios

vet:
	go vet ./...
	go vet -tags=scenario ./test/scenarios

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './.git/*')

tidy:
	go mod tidy

smoke: build
	$(BIN) -V
	$(BIN) help >/dev/null

dist:
	@mkdir -p $(DISTDIR)
	GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(DISTBIN) ./cmd/resticle
	cd $(DISTDIR) && sha256sum "$$(basename $(DISTBIN))" > "$$(basename $(DISTBIN)).sha256"
	@ls -l $(DISTBIN) $(DISTBIN).sha256

dist-windows:
	@mkdir -p $(DISTDIR)
	GOOS=windows GOARCH=amd64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' \
		-o $(DISTDIR)/$(APP)-$(VERSION_STRIPPED)-windows-amd64.exe ./cmd/resticle
	cd $(DISTDIR) && sha256sum $(APP)-$(VERSION_STRIPPED)-windows-amd64.exe \
		> $(APP)-$(VERSION_STRIPPED)-windows-amd64.exe.sha256

# Cross-compile targets used in CI / release (linux amd64/arm64 + windows amd64).
dist-all:
	$(MAKE) dist GOOS=linux GOARCH=amd64
	$(MAKE) dist GOOS=linux GOARCH=arm64
	$(MAKE) dist-windows

clean:
	rm -rf bin/ $(DISTDIR)/

install: build
	install -m 755 $(BIN) $${GOBIN:-$$HOME/go/bin}/$(APP)
