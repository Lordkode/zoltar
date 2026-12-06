# Validation locale, identique à la CI. Aucun serveur n'est touché.
GOLANGCI_VERSION := v2.15.0
SHELLCHECK_IMAGE := koalaman/shellcheck:v0.11.0
# Caches Go des conteneurs de scripts/ci.sh (surchargeable : CI_CACHE=... make check).
CI_CACHE ?= $(HOME)/.cache/zoltar-ci

.PHONY: check fmt vet lint test db-tests compat smoke shellcheck run

check: fmt vet lint test db-tests shellcheck smoke compat   ## tout, avant chaque commit

fmt:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "gofmt -w . à lancer"; exit 1; }

vet:
	go vet ./...

lint:
	docker run --rm -v "$(CURDIR)":/src -w /src -v "$$(go env GOMODCACHE)":/go/pkg/mod \
	  golangci/golangci-lint:$(GOLANGCI_VERSION) golangci-lint run ./...

test:
	go test -race -count=1 ./...

db-tests:   ## tests d'intégration contre postgres:18 jetable (épinglé dans scripts/ci.sh)
	CI_CACHE="$(CI_CACHE)" scripts/ci.sh db-tests

compat:   ## migrate de l'arbre courant, puis l'image de main (en prod) doit encore servir
	CI_CACHE="$(CI_CACHE)" scripts/ci.sh compat

shellcheck:
	docker run --rm -v "$(CURDIR)":/mnt -w /mnt $(SHELLCHECK_IMAGE) scripts/*.sh

smoke:
	scripts/smoke.sh

run:   ## api locale : Postgres zoltar-local-db, migrate puis serve, variables de .env
	scripts/run-local.sh
