#!/usr/bin/env bash
# Lance zoltar-api sur le poste, comme en prod : migrate, puis serve.
#   - variables lues dans .env à la racine (jamais commité, aucune valeur de repli :
#     une variable vide ou absente fait échouer migrate ou serve avec un message clair) ;
#   - Postgres dans le conteneur zoltar-local-db, publié sur 127.0.0.1:$PGPORT et
#     gardé entre deux lancements (supprimer avec : docker rm -f zoltar-local-db).
# Ne touche à aucun serveur distant.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DB=zoltar-local-db
POSTGRES_IMAGE=postgres:18@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328   # même image que ci.sh db-tests

fail() { printf 'ÉCHEC : %s\n' "$*" >&2; exit 1; }

[[ -f "$ROOT/.env" ]] || fail ".env absent à la racine du repo (voir README, section Développement)"
set -a
# shellcheck source=/dev/null
source "$ROOT/.env"
set +a

command -v go >/dev/null || PATH="/usr/local/go/bin:$PATH"
for v in PGPORT PGUSER PGPASSWORD PGDATABASE; do
  [[ -n "${!v:-}" ]] || fail "$v requis dans .env (il configure aussi le conteneur $DB)"
done

if ! docker inspect "$DB" >/dev/null 2>&1; then
  echo "== création de $DB sur 127.0.0.1:$PGPORT"
  docker run -d --name "$DB" -p "127.0.0.1:$PGPORT:5432" \
    -e POSTGRES_USER="$PGUSER" -e POSTGRES_PASSWORD="$PGPASSWORD" -e POSTGRES_DB="$PGDATABASE" \
    --health-cmd "pg_isready -h 127.0.0.1 -U $PGUSER -d $PGDATABASE" --health-interval 1s \
    "$POSTGRES_IMAGE" >/dev/null
elif [[ "$(docker inspect -f '{{.State.Running}}' "$DB")" != true ]]; then
  echo "== redémarrage de $DB"
  docker start "$DB" >/dev/null
fi

for _ in $(seq 1 30); do
  [[ "$(docker inspect -f '{{.State.Health.Status}}' "$DB")" == healthy ]] && break
  sleep 1
done
[[ "$(docker inspect -f '{{.State.Health.Status}}' "$DB")" == healthy ]] || fail "$DB jamais prêt"

cd "$ROOT"
echo "== migrate"
go run ./cmd/zoltar-api migrate
echo "== serve sur ${ZOLTAR_PUBLIC_URL:-?} (Ctrl+C pour arrêter)"
exec go run ./cmd/zoltar-api serve
