#!/usr/bin/env bash
# Smoke test LOCAL de l'image : Postgres jetable + zoltar-api, sur un réseau Docker
# dédié. Tout est supprimé à la sortie. Ne touche à aucun serveur.
#   1. l'image construit ; une sous-commande inconnue sort avec le code 2 (sans variable
#      ni sortie standard) et --help affiche l'usage avec le code 0
#   2. le conteneur devient "healthy" (HEALTHCHECK distroless)
#   3. /healthz 200, /readyz 200, /version expose le tree hash
#   4. Postgres arrêté : /readyz 503 mais /healthz toujours 200
#   5. docker stop : arrêt propre (code 0)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ID="zoltar-smoke-$$"
IMAGE="zoltar-api:smoke"
TREE="$(git -C "$ROOT" rev-parse -q --verify 'HEAD^{tree}' || echo dev)"

cleanup() {
  docker rm -f "$ID-api" "$ID-db" >/dev/null 2>&1 || true
  docker network rm "$ID" >/dev/null 2>&1 || true
}
trap cleanup EXIT
fail() { printf 'ÉCHEC : %s\n' "$*" >&2; docker logs "$ID-api" 2>&1 | tail -20 >&2 || true; exit 1; }

# Appel HTTP depuis un conteneur du même réseau (aucun port publié, même en local).
http() { docker run --rm --network "$ID" curlimages/curl:latest -s -o /dev/null -w '%{http_code}' "http://$ID-api:8080$1"; }
body() { docker run --rm --network "$ID" curlimages/curl:latest -s "http://$ID-api:8080$1"; }

wait_health() {
  for _ in $(seq 1 30); do
    [[ "$(docker inspect -f '{{.State.Health.Status}}' "$1" 2>/dev/null)" == healthy ]] && return 0
    sleep 1
  done
  fail "$1 jamais healthy"
}

echo "== build (tree $TREE)"
docker build --progress=quiet --build-arg TREE="$TREE" --build-arg COMMIT=smoke -t "$IMAGE" "$ROOT" >/dev/null

# Aucune variable passée : le rejet doit avoir lieu avant la lecture de la configuration.
code=0
errfile="$(mktemp)"
out="$(docker run --rm "$IMAGE" foo 2>"$errfile")" || code=$?
err="$(cat "$errfile")"; rm -f "$errfile"
[[ "$code" == 2 ]] || fail "argument inconnu : code $code, 2 attendu"
[[ -z "$out" ]] || fail "argument inconnu : sortie standard non vide"
grep -q 'usage : zoltar-api' <<<"$err" || fail "argument inconnu : usage absent de la sortie d'erreur"
echo "ok  argument inconnu : code 2"

code=0
out="$(docker run --rm "$IMAGE" --help 2>/dev/null)" || code=$?
[[ "$code" == 0 ]] || fail "--help : code $code, 0 attendu"
grep -q '^usage : zoltar-api' <<<"$out" || fail "--help : usage absent de la sortie standard"
echo "ok  --help : usage sur la sortie standard, code 0"

echo "== démarrage"
docker network create "$ID" >/dev/null
docker run -d --name "$ID-db" --network "$ID" \
  -e POSTGRES_USER=zoltar -e POSTGRES_PASSWORD=smoke -e POSTGRES_DB=zoltar \
  --health-cmd 'pg_isready -U zoltar -d zoltar' --health-interval 1s \
  postgres:18 >/dev/null
wait_health "$ID-db"
docker run -d --name "$ID-api" --network "$ID" --memory 256m \
  -e ZOLTAR_ENV=local -e ZOLTAR_API_PORT=8080 \
  -e PGHOST="$ID-db" -e PGPORT=5432 -e PGDATABASE=zoltar -e PGUSER=zoltar -e PGPASSWORD=smoke \
  "$IMAGE" >/dev/null
wait_health "$ID-api"
echo "ok  conteneur healthy"

[[ "$(http /healthz)" == 200 ]] || fail "/healthz"
[[ "$(http /readyz)" == 200 ]] || fail "/readyz base démarrée"
grep -q "\"tree\":\"$TREE\"" <<<"$(body /version)" || fail "/version sans le tree hash"
echo "ok  /healthz, /readyz, /version"

docker stop "$ID-db" >/dev/null
[[ "$(http /readyz)" == 503 ]] || fail "/readyz devrait renvoyer 503 base arrêtée"
[[ "$(http /healthz)" == 200 ]] || fail "/healthz ne doit pas dépendre de la base"
echo "ok  base arrêtée : readyz 503, healthz 200"

docker stop "$ID-api" >/dev/null
[[ "$(docker inspect -f '{{.State.ExitCode}}' "$ID-api")" == 0 ]] || fail "arrêt non propre"
echo "ok  arrêt propre sur SIGTERM"

printf '\nSmoke test réussi.\n'
