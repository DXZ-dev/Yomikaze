VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build run test vet release clean
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/mangaku ./cmd/mangaku

run: build
	MANGAKU_DATA=./data MANGAKU_LIBRARY=./library ./bin/mangaku

test:
	go vet ./... && go test ./...

# Cross-compile the artifacts that install.sh downloads from GitHub Releases.
release:
	rm -rf dist && mkdir -p dist
	for arch in amd64 arm64; do \
	  CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o dist/mangaku ./cmd/mangaku && \
	  tar -C dist -czf dist/mangaku_linux_$$arch.tar.gz mangaku && rm dist/mangaku; \
	done
	cd dist && sha256sum mangaku_linux_*.tar.gz > checksums.txt

clean:
	rm -rf bin dist
