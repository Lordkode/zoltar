# Validation locale, identique à la CI. Aucun serveur n'est touché.
GOLANGCI_VERSION := v2.15.0
ACTIONLINT_VERSION := 1.7.12

.PHONY: check fmt vet lint test smoke actionlint run

check: fmt vet lint test actionlint smoke   ## tout, avant chaque commit

fmt:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "gofmt -w . à lancer"; exit 1; }

vet:
	go vet ./...

lint:
	docker run --rm -v "$(CURDIR)":/src -w /src -v "$$(go env GOMODCACHE)":/go/pkg/mod \
	  golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint run ./...

test:
	go test -race -count=1 ./...

actionlint:
	docker run --rm -v "$(CURDIR)":/repo -w /repo rhysd/actionlint:$(ACTIONLINT_VERSION) -no-color

smoke:
	scripts/smoke.sh
