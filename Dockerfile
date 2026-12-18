# syntax=docker/dockerfile:1
# Image de zoltar-api. Construite UNE fois par arbre Git, taguée tree-<hash>,
# puis promue telle quelle de staging en prod (ADR-0004 de zoltar-infra).
# Images de base épinglées par digest ; Dependabot propose les mises à jour.

FROM golang:1.27-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
ARG TREE=dev
ARG COMMIT=dev
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath \
      -ldflags="-s -w -X github.com/Lordkode/zoltar/internal/buildinfo.Tree=${TREE} -X github.com/Lordkode/zoltar/internal/buildinfo.Commit=${COMMIT}" \
      -o /out/zoltar-api ./cmd/zoltar-api

# distroless : ni shell, ni gestionnaire de paquets, utilisateur non root.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/zoltar-api /zoltar-api
USER nonroot:nonroot
EXPOSE 8080
# Contrat avec zoltar-infra : HEALTHCHECK dans l'image, sur /healthz.
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 CMD ["/zoltar-api", "healthcheck"]
ENTRYPOINT ["/zoltar-api"]
