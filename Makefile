APP      := resticle
VERSION  := $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.0-dev)
LDFLAGS  := -s -w -X main.Version=$(VERSION)
GOFLAGS  := -trimpath
export CGO_ENABLED := 0

.PHONY: all build test vet clean cross \
	linux-amd64 linux-arm64 windows-amd64 darwin-arm64

all: build

build:
	go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o bin/$(APP) ./cmd/resticle

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin dist

cross: linux-amd64 linux-arm64 windows-amd64 darwin-arm64

linux-amd64:
	GOOS=linux GOARCH=amd64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' \
		-o dist/$(APP)-linux-amd64 ./cmd/resticle

linux-arm64:
	GOOS=linux GOARCH=arm64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' \
		-o dist/$(APP)-linux-arm64 ./cmd/resticle

windows-amd64:
	GOOS=windows GOARCH=amd64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' \
		-o dist/$(APP)-windows-amd64.exe ./cmd/resticle

darwin-arm64:
	GOOS=darwin GOARCH=arm64 go build $(GOFLAGS) -ldflags '$(LDFLAGS)' \
		-o dist/$(APP)-darwin-arm64 ./cmd/resticle
