GO ?= go

# VERSION labels the artifacts and `amtui version`. Defaults to the current tag,
# else the commit counted from the last one.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
DIST ?= dist
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: test test-race vet build verify dist dist-clean

test:
	$(GO) test ./...

test-race:
	CGO_ENABLED=1 $(GO) test -race ./...

vet:
	$(GO) vet ./...

build:
	CGO_ENABLED=0 $(GO) build ./...

verify: vet test test-race build

dist-clean:
	rm -rf "$(DIST)"

# dist builds the Linux release targets into $(DIST) and writes SHA256SUMS.
# CGO_ENABLED=0 keeps the binary static: the capture backend speaks the
# PulseAudio protocol in pure Go, so it runs on any glibc/musl distro.
dist: dist-clean
	@mkdir -p "$(DIST)"
	@for arch in amd64 arm64; do \
	  name="amtui-$(VERSION)-linux-$$arch"; \
	  echo "BUILD linux/$$arch"; \
	  CGO_ENABLED=0 GOOS=linux GOARCH=$$arch \
	    $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o "$(DIST)/$$name/amtui" . || exit 1; \
	  cp README.md LICENSE THIRD_PARTY_NOTICES.md docs/config.example.toml "$(DIST)/$$name/"; \
	  tar -czf "$(DIST)/$$name.tar.gz" -C "$(DIST)" "$$name"; \
	  rm -rf "$(DIST)/$$name"; \
	done
	@cd "$(DIST)" && sha256sum * > SHA256SUMS && cat SHA256SUMS
