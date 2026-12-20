# SPDX-License-Identifier: MIT
# Development helpers. The release artefacts come from CI, not from here.

GO      ?= go
DIST    := dist

.PHONY: all check fmt vet test guards build cli pdf clean

all: check

check: fmt vet test guards

fmt:
	gofmt -l . | tee /tmp/columgo-gofmt.txt
	@test ! -s /tmp/columgo-gofmt.txt

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

guards:
	python3 scripts/check-architecture.py --self-test
	python3 scripts/check-architecture.py
	python3 scripts/check-headers.py --self-test
	python3 scripts/check-headers.py
	python3 scripts/check-links.py --self-test
	python3 scripts/check-links.py
	python3 scripts/check-neutral.py --self-test
	python3 scripts/check-neutral.py
	python3 scripts/package-portable.py --self-test
	python3 scripts/package-portable.py --platform windows check-readme --file PORTABLE.md
	python3 scripts/package-portable.py --platform linux-arm64 check-readme --file PORTABLE.md

build:
	$(GO) build -o $(DIST)/columgo ./cmd/columgo

cli:
	CGO_ENABLED=0 $(GO) build -o $(DIST)/columgo-cli ./cmd/columgo-cli

pdf:
	$(GO) run ./cmd/columgo-cli pdf --out $(DIST)/pedigree.pdf

clean:
	rm -rf $(DIST)
