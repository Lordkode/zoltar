# Validation locale, identique à la CI. Aucun serveur n'est touché.
GOLANGCI_VERSION := v2.15.0
SHELLCHECK_IMAGE := koalaman/shellcheck:v0.11.0

.PHONY: check fmt vet lint test smoke shellcheck run

check: fmt vet lint test shellcheck smoke   ## tout, avant chaque commit

fmt:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "gofmt -w . à lancer"; exit 1; }

vet:
	go vet ./...

lint:
	docker run --rm -v "$(CURDIR)":/src -w /src -v "$$(go env GOMODCACHE)":/go/pkg/mod \
	  golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint run ./...

test:
	go test -race -count=1 ./...

shellcheck:
	docker run --rm -v "$(CURDIR)":/mnt -w /mnt $(SHELLCHECK_IMAGE) scripts/*.sh

smoke:
	scripts/smoke.sh
