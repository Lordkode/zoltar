#!/usr/bin/env bash
# Étapes de CI appelées par le Jenkinsfile (ADR-0002). Reproductibles en local :
#   CI_CACHE=/tmp/zoltar-ci scripts/ci.sh go
#
#   go         gofmt, go vet, go test -race (image golang du Dockerfile)
#   lint       golangci-lint
#   db-tests   tests d'intégration (-tags integration) contre postgres:18 jetable,
#              sur un réseau Docker dédié supprimé à la fin
#   login      connexion à GHCR (GHCR_USER, GHCR_TOKEN)
#   promotion  PR vers main : source develop ou hotfix/*, main ancêtre de la branche ;
#              develop -> l'image doit exister, hotfix/* -> elle est construite
#   image      construit et pousse IMAGE:tree-<hash> si elle n'existe pas (develop)
#   require    IMAGE:tree-<hash> doit exister, jamais de rebuild (main)
#   release    tag vX.Y.Z sur main : tag de version sur le MÊME digest
#   digest     affiche le digest de IMAGE:tree-<hash>
# Docker s'adresse au démon de DOCKER_HOST (en CI : le démon de build de Jenkins).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

IMAGE=ghcr.io/lordkode/zoltar
SOURCE_URL=https://github.com/Lordkode/zoltar
GOLANGCI_IMAGE=golangci/golangci-lint:v2.15.0   # même version que le Makefile
POSTGRES_IMAGE=postgres:18@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328   # même image que smoke.sh
SKOPEO_IMAGE=quay.io/skopeo/stable:v1.25.1@sha256:446f5586fa46be7df118732ee3ca8dd622b812f85fd82fef1350b6720ef80189
TREE="$(git rev-parse 'HEAD^{tree}')"
COMMIT="$(git rev-parse HEAD)"

fail() { printf 'ÉCHEC : %s\n' "$*" >&2; exit 1; }

# Options « docker run » ajoutées par in_container (réseau, variables) ; vide par défaut.
CONTAINER_ARGS=()

# Conteneur avec le dépôt monté. Les chemins doivent exister côté démon Docker :
# en CI, jenkins_home (workspace et caches) est monté au même chemin dans le démon de build.
in_container() {
  local image="$1"; shift
  local cache="${CI_CACHE:?CI_CACHE requis : dossier de caches visible par le démon Docker}"
  mkdir -p "$cache"
  docker run --rm --user "$(id -u):$(id -g)" \
    -v "$ROOT:/src" -w /src -v "$cache:/cache" \
    -e HOME=/tmp -e GOCACHE=/cache/go-build -e GOMODCACHE=/cache/go-mod \
    -e GOLANGCI_LINT_CACHE=/cache/golangci-lint \
    "${CONTAINER_ARGS[@]}" "$image" "$@"
}

digest_of() { docker buildx imagetools inspect "$1" --format '{{.Manifest.Digest}}' 2>/dev/null; }
image_exists() { digest_of "$IMAGE:tree-$TREE" >/dev/null; }

fetch_main() { git fetch --no-tags --quiet "$SOURCE_URL.git" +refs/heads/main:refs/remotes/ci/main; }

go_image() {
  local image
  image="$(awk '$1 == "FROM" && $2 ~ /^golang:/ {print $2; exit}' Dockerfile)"
  [[ -n "$image" ]] || fail "image golang introuvable dans le Dockerfile"
  printf '%s' "$image"
}

cmd_go() {
  local go_image
  go_image="$(go_image)"
  # Script évalué dans le conteneur : pas d'expansion ici.
  # shellcheck disable=SC2016
  in_container "$go_image" sh -c '
    set -e
    unformatted="$(gofmt -l .)"
    if [ -n "$unformatted" ]; then echo "Fichiers non formatés : $unformatted" >&2; exit 1; fi
    go vet ./...
    go test -race -count=1 ./...'
}

# Postgres jetable sur un réseau dédié, puis go test -tags integration dans
# l'image golang, sur le même réseau. Tout est supprimé à la sortie.
cmd_db_tests() {
  local id="zoltar-dbtests-$$" go_image
  go_image="$(go_image)"
  # shellcheck disable=SC2064  # $id est fixé ici, à dessein.
  trap "docker rm -f '$id-db' >/dev/null 2>&1 || true; docker network rm '$id' >/dev/null 2>&1 || true" EXIT
  docker network create "$id" >/dev/null
  docker run -d --name "$id-db" --network "$id" \
    -e POSTGRES_USER=zoltar -e POSTGRES_PASSWORD=dbtests -e POSTGRES_DB=zoltar \
    --health-cmd 'pg_isready -h 127.0.0.1 -U zoltar -d zoltar' --health-interval 1s \
    "$POSTGRES_IMAGE" >/dev/null
  local status=""
  for _ in $(seq 1 60); do
    status="$(docker inspect -f '{{.State.Health.Status}}' "$id-db")"
    [[ "$status" == healthy ]] && break
    sleep 1
  done
  [[ "$status" == healthy ]] || fail "postgres jamais prêt ($status)"
  CONTAINER_ARGS=(--network "$id"
    -e PGHOST="$id-db" -e PGPORT=5432 -e PGDATABASE=zoltar -e PGUSER=zoltar -e PGPASSWORD=dbtests)
  in_container "$go_image" go test -race -count=1 -tags integration ./...
}

cmd_lint() { in_container "$GOLANGCI_IMAGE" golangci-lint run ./...; }

cmd_login() {
  printf '%s' "${GHCR_TOKEN:?GHCR_TOKEN requis}" |
    docker login ghcr.io -u "${GHCR_USER:?GHCR_USER requis}" --password-stdin
}

cmd_image() {
  if image_exists; then
    echo "$IMAGE:tree-$TREE existe déjà : pas de rebuild."
    return
  fi
  docker build --build-arg TREE="$TREE" --build-arg COMMIT="$COMMIT" \
    --label "org.opencontainers.image.source=$SOURCE_URL" \
    -t "$IMAGE:tree-$TREE" .
  docker push "$IMAGE:tree-$TREE"
}

cmd_require() {
  image_exists || fail "$IMAGE:tree-$TREE introuvable : cet arbre n'a pas été construit sur develop ni sur une PR de hotfix. On ne reconstruit jamais pour la prod."
  echo "$IMAGE:tree-$TREE existe."
}

cmd_promotion() {
  local src="${CHANGE_BRANCH:?CHANGE_BRANCH requis : étape réservée aux PR}"
  case "$src" in
    develop|hotfix/*) echo "Source $src autorisée vers main." ;;
    *) fail "Seules develop et hotfix/* peuvent viser main (reçu : $src)." ;;
  esac
  fetch_main
  git merge-base --is-ancestor ci/main HEAD ||
    fail "main n'est pas ancêtre de $src : fais le back-merge main -> develop (ou mets la branche hotfix à jour). Sinon l'arbre fusionné n'aura jamais été construit."
  if [[ "$src" == develop ]]; then cmd_require; else cmd_image; fi
}

cmd_release() {
  local tag="${TAG_NAME:?TAG_NAME requis : étape réservée aux tags}" digest tagged
  [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "tag $tag invalide : attendu vX.Y.Z."
  fetch_main
  git merge-base --is-ancestor HEAD ci/main || fail "$tag ne pointe pas sur un commit de main."
  digest="$(digest_of "$IMAGE:tree-$TREE")" ||
    fail "$IMAGE:tree-$TREE introuvable : rien à promouvoir, et on ne reconstruit jamais."
  # skopeo lit l'authentification écrite par « ci.sh login » (DOCKER_CONFIG).
  docker run --rm -v "${DOCKER_CONFIG:?DOCKER_CONFIG requis}/config.json:/auth.json:ro" \
    "$SKOPEO_IMAGE" copy --authfile /auth.json --preserve-digests \
    "docker://$IMAGE@$digest" "docker://$IMAGE:$tag"
  tagged="$(digest_of "$IMAGE:$tag")"
  [[ "$tagged" == "$digest" ]] || fail "$IMAGE:$tag pointe sur $tagged au lieu de $digest."
  echo "$IMAGE:$tag = $IMAGE:tree-$TREE ($digest)"
}

cmd_digest() { digest_of "$IMAGE:tree-$TREE" || fail "$IMAGE:tree-$TREE introuvable."; }

case "${1:-}" in
  go|lint|login|promotion|image|require|release|digest) "cmd_$1" ;;
  db-tests) cmd_db_tests ;;
  *) fail "usage : $0 go|lint|db-tests|login|promotion|image|require|release|digest" ;;
esac
