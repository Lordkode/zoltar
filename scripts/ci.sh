#!/usr/bin/env bash
# Étapes de CI appelées par le Jenkinsfile (ADR-0002). Reproductibles en local :
#   CI_CACHE=/tmp/zoltar-ci scripts/ci.sh go
#
#   go         gofmt, go vet, go test -race (image golang du Dockerfile)
#   lint       golangci-lint
#   db-tests   tests d'intégration (-tags integration) contre postgres:18 jetable,
#              sur un réseau Docker dédié supprimé à la fin
#   compat     compatibilité N-1 : migrate de l'arbre courant, puis l'image tree-<hash> de main
#              (la prochaine à servir en prod pendant migrate) doit encore servir /readyz,
#              /auth/login et /api sur ce schéma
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
CURL_IMAGE=curlimages/curl:8.23.0@sha256:3fb7e13e5d179a845c97d78204f3f1064d1907037f26a3ebf91710571151fd93   # même image que smoke.sh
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

# Postgres jetable sur le réseau Docker $1 (créé ici), conteneur "$1-db", mot de passe $2.
# L'appelant pose le trap qui supprime "$1-db" et le réseau.
start_db() {
  local id="$1" status=""
  docker network create "$id" >/dev/null
  docker run -d --name "$id-db" --network "$id" \
    -e POSTGRES_USER=zoltar -e POSTGRES_PASSWORD="$2" -e POSTGRES_DB=zoltar \
    --health-cmd 'pg_isready -h 127.0.0.1 -U zoltar -d zoltar' --health-interval 1s \
    "$POSTGRES_IMAGE" >/dev/null
  for _ in $(seq 1 60); do
    status="$(docker inspect -f '{{.State.Health.Status}}' "$id-db")"
    [[ "$status" == healthy ]] && return 0
    sleep 1
  done
  fail "postgres jamais prêt ($status)"
}

# Postgres jetable sur un réseau dédié, puis go test -tags integration dans
# l'image golang, sur le même réseau. Tout est supprimé à la sortie.
cmd_db_tests() {
  local id="zoltar-dbtests-$$" go_image
  go_image="$(go_image)"
  # shellcheck disable=SC2064  # $id est fixé ici, à dessein.
  trap "docker rm -f '$id-db' >/dev/null 2>&1 || true; docker network rm '$id' >/dev/null 2>&1 || true" EXIT
  start_db "$id" dbtests
  CONTAINER_ARGS=(--network "$id"
    -e PGHOST="$id-db" -e PGPORT=5432 -e PGDATABASE=zoltar -e PGUSER=zoltar -e PGPASSWORD=dbtests)
  in_container "$go_image" go test -race -count=1 -tags integration ./...
}

# Compatibilité N-1 (rétrospective de l'epic 1, F2). Le déploiement lance migrate pendant que
# l'image précédente sert encore, et un rollback remet l'image précédente sur le schéma migré :
# les migrations doivent rester « expand ». On le vérifie avec l'image de main : celle que la
# prochaine release remplace en prod (main peut être en avance sur la prod, jamais en retard).
cmd_compat() {
  local id="zoltar-compat-$$" go_image prev session out code
  go_image="$(go_image)"
  fetch_main
  prev="$IMAGE:tree-$(git rev-parse 'ci/main^{tree}')"
  digest_of "$prev" >/dev/null ||
    fail "$prev illisible : GHCR injoignable, paquet devenu privé, buildx absent, ou image de main jamais construite."
  # shellcheck disable=SC2064  # $id est fixé ici, à dessein.
  trap "docker rm -f '$id-api' '$id-db' >/dev/null 2>&1 || true; docker network rm '$id' >/dev/null 2>&1 || true" EXIT
  start_db "$id" compat
  local pg=(-e PGHOST="$id-db" -e PGPORT=5432 -e PGDATABASE=zoltar -e PGUSER=zoltar -e PGPASSWORD=compat)

  echo "== migrate de l'arbre courant ($TREE)"
  CONTAINER_ARGS=(--network "$id" "${pg[@]}")
  in_container "$go_image" go run ./cmd/zoltar-api migrate

  echo "== serve de l'image de main ($prev)"
  # Variables requises par l'arbre courant, valeurs factices. Une variable requise n'est jamais
  # retirée sans contrat : cet ensemble couvre l'image de main. Toute nouvelle variable requise
  # par serve s'ajoute ici et dans smoke.sh.
  docker run -d --name "$id-api" --network "$id" --memory 256m "${pg[@]}" \
    -e ZOLTAR_ENV=local -e ZOLTAR_API_PORT=8080 \
    -e ZOLTAR_PUBLIC_URL=https://zoltar.compat.example -e ZOLTAR_ALLOWED_EMAIL=moi@compat.example \
    -e ZOLTAR_LOGIN_OAUTH_CLIENT_ID=compat-client-id -e ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET=compat-client-secret \
    -e ZOLTAR_TOKEN_KEY=00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff \
    -e ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID=compat-source-client-id \
    -e ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET=compat-source-client-secret \
    "$prev" serve >/dev/null
  local health=""
  for _ in $(seq 1 60); do
    health="$(docker inspect -f '{{.State.Health.Status}}' "$id-api" 2>/dev/null)"
    [[ "$health" == healthy ]] && break
    # Arrêtée au démarrage (schéma refusé, variable manquante) : inutile d'attendre.
    [[ "$(docker inspect -f '{{.State.Running}}' "$id-api" 2>/dev/null)" == true ]] || { health=arrêtée; break; }
    sleep 1
  done
  [[ "$health" == healthy ]] || { docker logs "$id-api" 2>&1 | tail -20 >&2; fail "image de main jamais healthy ($health)"; }

  # Session posée en base, comme le fait /auth/callback (SHA-256 de la valeur du cookie).
  session="$(head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n')"
  docker exec "$id-db" psql -q -v ON_ERROR_STOP=1 -U zoltar -d zoltar -c \
    "INSERT INTO noyau.sessions (id_hash, email, created_at, last_seen_at)
     VALUES (sha256(convert_to('$session', 'UTF8')), 'moi@compat.example', now(), now())" >/dev/null ||
    fail "session impossible à poser : noyau.sessions a changé de forme"

  # Appel avec la session et l'en-tête anti-CSRF ; affiche « statut méthode route ».
  call() {
    local data=()
    [[ -n "${3:-}" ]] && data=(--data "$3")
    docker run --rm --network "$id" "$CURL_IMAGE" -s -o /dev/null -w '%{http_code}' -X "$1" \
      -H "Cookie: __Host-zoltar_session=$session" -H 'X-Zoltar-Request: 1' \
      -H 'Content-Type: application/json' "${data[@]}" "http://$id-api:8080$2"
  }
  local failed=0 check method route body
  # Routes présentes depuis v0.1.0. Elles lisent et écrivent chaque table du noyau par le code
  # de l'image de main : oauth_transactions (/auth/login), clients (déclaration, relue
  # ensuite), modules et flags (bascules), sessions (lecture à chaque appel, logout en dernier).
  # Hors champ : des lignes écrites par la nouvelle version (nouvelles valeurs) relues par l'ancienne.
  for check in "200 GET /readyz" "302 GET /auth/login" "200 GET /api/me" "200 GET /api/flags" \
    "200 GET /api/admin/clients" "200 GET /api/admin/modules" "200 GET /api/admin/flags" \
    "201 POST /api/admin/clients" "200 GET /api/admin/clients" \
    "200 POST /api/admin/modules/cockpit/disable" "200 POST /api/admin/modules/cockpit/enable" \
    "200 POST /api/admin/flags/cockpit_preview/enable" "200 POST /api/admin/flags/cockpit_preview/disable" \
    "204 POST /api/logout"; do
    read -r code method route <<<"$check"
    body=""
    [[ "$route" == /api/admin/clients && "$method" == POST ]] && body='{"name":"Client compat"}'
    out="$(call "$method" "$route" "$body")" || out="curl"
    if [[ "$out" == "$code" ]]; then echo "ok  $method $route : $out"
    else echo "KO  $method $route : $out au lieu de $code" >&2; failed=1; fi
  done
  if [[ "$failed" == 1 ]]; then
    docker logs "$id-api" 2>&1 | tail -20 >&2
    fail "l'image de main ne sert plus sur le schéma de l'arbre courant : migration non « expand » ?"
  fi
  echo "Compatibilité N-1 vérifiée."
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
  # Même client que digest_of, authentifié par « ci.sh login » : avec une seule source, l'index est
  # recopié tel quel, digest compris (vérifié juste après). Pas d'image d'outil à épingler.
  docker buildx imagetools create --tag "$IMAGE:$tag" "$IMAGE@$digest"
  tagged="$(digest_of "$IMAGE:$tag")"
  [[ "$tagged" == "$digest" ]] || fail "$IMAGE:$tag pointe sur $tagged au lieu de $digest."
  echo "$IMAGE:$tag = $IMAGE:tree-$TREE ($digest)"
}

cmd_digest() { digest_of "$IMAGE:tree-$TREE" || fail "$IMAGE:tree-$TREE introuvable."; }

case "${1:-}" in
  go|lint|login|promotion|image|require|release|digest) "cmd_$1" ;;
  db-tests) cmd_db_tests ;;
  compat) cmd_compat ;;
  *) fail "usage : $0 go|lint|db-tests|compat|login|promotion|image|require|release|digest" ;;
esac
