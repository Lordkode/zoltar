#!/usr/bin/env bash
# Smoke test LOCAL de l'image : Postgres jetable + zoltar-api, sur un réseau Docker
# dédié. Tout est supprimé à la sortie. Ne touche à aucun serveur.
#   1. l'image construit ; une sous-commande inconnue sort avec le code 2 (sans variable
#      ni sortie standard) et --help affiche l'usage avec le code 0
#   2. migrate sans variable PG* : code 1, toutes les variables citées
#   3. le conteneur devient "healthy" (HEALTHCHECK distroless) sur une base vide :
#      /healthz 200, mais /readyz et /api 503 schema_incompatible
#   3bis. serve sans ZOLTAR_ALLOWED_EMAIL, puis sans ZOLTAR_TOKEN_KEY : code 1,
#      variable citée, aucun secret dans le message
#   4. migrate (conteneur éphémère, PG* seules) : /readyz passe à 200 sans
#      redémarrer l'api ; /api reste fermée (GET et POST 401 unauthenticated,
#      /api/me 401) et /webhooks répond 404 ; /auth/login redirige vers Google
#      (PKCE S256) avec un cookie de transaction HttpOnly, Secure, SameSite=Lax ;
#      /auth/callback sans cookie : 400 login_state_invalid ;
#      clients : session posée par psql, /api/admin/clients sans session 401,
#      avec session 200 et le contexte perso ; déclaration d'un client fictif
#      201 ; retrait du perso 409 personal_context_immutable ;
#      flags : /api/flags liste chaque flag déclaré, désactivé, et sa route
#      répond 404 feature_disabled ; activé, elle répond 200 ; cockpit éteint :
#      /api/cockpit/... 503 module_disabled, /api/admin et /api/me 200 ;
#      rallumé, le cockpit répond de nouveau ;
#      sources : déclaration d'une source perso 201, lancement OAuth 404
#      feature_disabled flag désactivé, puis 302 vers Google (calendar.readonly
#      seul, PKCE S256, client des sources) flag activé ; retour sans
#      transaction 400 source_oauth_state_invalid ;
#      un second migrate ne fait rien (code 0)
#      base plus récente (rollback) : migrate avertit, code 0
#   5. /version expose le tree hash
#   6. Postgres arrêté : /readyz 503 mais /healthz toujours 200 ; /api/me,
#      /api/cockpit/preview, /auth/login et /auth/callback 503 ; migrate code 1
#   7. docker stop : arrêt propre (code 0)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ID="zoltar-smoke-$$"
IMAGE="zoltar-api:smoke"
POSTGRES_IMAGE=postgres:18@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328   # même image que ci.sh db-tests
CURL_IMAGE=curlimages/curl:8.23.0@sha256:3fb7e13e5d179a845c97d78204f3f1064d1907037f26a3ebf91710571151fd93
TREE="$(git -C "$ROOT" rev-parse -q --verify 'HEAD^{tree}' || echo dev)"

cleanup() {
  docker rm -f "$ID-api" "$ID-db" >/dev/null 2>&1 || true
  docker network rm "$ID" >/dev/null 2>&1 || true
}
trap cleanup EXIT
fail() { printf 'ÉCHEC : %s\n' "$*" >&2; docker logs "$ID-api" 2>&1 | tail -20 >&2 || true; exit 1; }

# Appel HTTP depuis un conteneur du même réseau (aucun port publié, même en local).
# Méthode facultative en second argument (GET par défaut).
http() { docker run --rm --network "$ID" "$CURL_IMAGE" -s -o /dev/null -w '%{http_code}' -X "${2:-GET}" "http://$ID-api:8080$1"; }
body() { docker run --rm --network "$ID" "$CURL_IMAGE" -s -X "${2:-GET}" "http://$ID-api:8080$1"; }
headers() { docker run --rm --network "$ID" "$CURL_IMAGE" -s -o /dev/null -D - "http://$ID-api:8080$1"; }

# Variables de serve. Les valeurs de connexion sont factices : aucun appel à
# Google n'a lieu dans le smoke test. Toute nouvelle variable requise s'ajoute
# aussi à « ci.sh compat ».
SMOKE_CLIENT_SECRET="smoke-client-secret"
SMOKE_SOURCE_SECRET="smoke-source-secret"
SMOKE_TOKEN_KEY="5a6f6c746172536d6f6b65546f6b656e4b6579466163746963653030303030ff"   # factice, 32 octets
# ZOLTAR_ALLOWED_EMAIL est ajoutée au démarrage, pour vérifier d'abord son absence.
API_ENV=(-e ZOLTAR_ENV=local -e ZOLTAR_API_PORT=8080
  -e PGHOST="$ID-db" -e PGPORT=5432 -e PGDATABASE=zoltar -e PGUSER=zoltar -e PGPASSWORD=smoke
  -e ZOLTAR_PUBLIC_URL=https://zoltar.smoke.example
  -e ZOLTAR_LOGIN_OAUTH_CLIENT_ID=smoke-client-id
  -e ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET="$SMOKE_CLIENT_SECRET"
  -e ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID=smoke-source-client-id
  -e ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET="$SMOKE_SOURCE_SECRET")
# ZOLTAR_TOKEN_KEY s'ajoute à part, pour vérifier son absence.
KEY_ENV=(-e ZOLTAR_TOKEN_KEY="$SMOKE_TOKEN_KEY")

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

# migrate ne lit que PG* : toutes les manquantes sont citées, aucune connexion tentée.
code=0
out="$(docker run --rm "$IMAGE" migrate 2>&1)" || code=$?
[[ "$code" == 1 ]] || fail "migrate sans PG* : code $code, 1 attendu"
for v in PGHOST PGPORT PGDATABASE PGUSER PGPASSWORD; do
  grep -q "$v requis" <<<"$out" || fail "migrate sans PG* : $v non cité"
done
grep -q '"env"' <<<"$out" && fail "migrate : le journal ne doit pas porter env"
echo "ok  migrate sans PG* : code 1, variables citées"

echo "== démarrage"
docker network create "$ID" >/dev/null
docker run -d --name "$ID-db" --network "$ID" \
  -e POSTGRES_USER=zoltar -e POSTGRES_PASSWORD=smoke -e POSTGRES_DB=zoltar \
  --health-cmd 'pg_isready -h 127.0.0.1 -U zoltar -d zoltar' --health-interval 1s \
  "$POSTGRES_IMAGE" >/dev/null
wait_health "$ID-db"
# serve exige les variables de connexion : toutes les manquantes citées, aucun secret.
code=0
out="$(docker run --rm --network "$ID" --no-healthcheck "${API_ENV[@]}" "$IMAGE" serve 2>&1)" || code=$?
[[ "$code" == 1 ]] || fail "serve sans ZOLTAR_ALLOWED_EMAIL : code $code, 1 attendu"
grep -q 'ZOLTAR_ALLOWED_EMAIL requis' <<<"$out" || fail "serve sans ZOLTAR_ALLOWED_EMAIL : variable non citée : $out"
grep -q "$SMOKE_CLIENT_SECRET" <<<"$out" && fail "serve : le secret du client figure dans le journal"
echo "ok  serve sans ZOLTAR_ALLOWED_EMAIL : code 1, variable citée"

code=0
out="$(docker run --rm --network "$ID" --no-healthcheck "${API_ENV[@]}" -e ZOLTAR_ALLOWED_EMAIL=moi@smoke.example \
  "$IMAGE" serve 2>&1)" || code=$?
[[ "$code" == 1 ]] || fail "serve sans ZOLTAR_TOKEN_KEY : code $code, 1 attendu"
grep -q 'ZOLTAR_TOKEN_KEY requis' <<<"$out" || fail "serve sans ZOLTAR_TOKEN_KEY : variable non citée : $out"
grep -q "$SMOKE_SOURCE_SECRET" <<<"$out" && fail "serve : le secret du client des sources figure dans le journal"
code=0
out="$(docker run --rm --network "$ID" --no-healthcheck "${API_ENV[@]}" -e ZOLTAR_ALLOWED_EMAIL=moi@smoke.example \
  -e ZOLTAR_TOKEN_KEY="${SMOKE_TOKEN_KEY:0:32}" "$IMAGE" serve 2>&1)" || code=$?
[[ "$code" == 1 ]] || fail "serve avec une clé de 16 octets : code $code, 1 attendu"
grep -q 'ZOLTAR_TOKEN_KEY invalide' <<<"$out" || fail "serve avec une clé de 16 octets : variable non citée : $out"
grep -q "${SMOKE_TOKEN_KEY:0:32}" <<<"$out" && fail "serve : la clé des jetons figure dans le journal"
echo "ok  serve sans ZOLTAR_TOKEN_KEY ou avec une clé courte : code 1, variable citée, valeur jamais"

docker run -d --name "$ID-api" --network "$ID" --memory 256m \
  "${API_ENV[@]}" "${KEY_ENV[@]}" -e ZOLTAR_ALLOWED_EMAIL=moi@smoke.example \
  "$IMAGE" >/dev/null
wait_health "$ID-api"
echo "ok  conteneur healthy sur base vide"

[[ "$(http /healthz)" == 200 ]] || fail "/healthz"
[[ "$(http /readyz)" == 503 ]] || fail "/readyz devrait renvoyer 503 sur base vide"
grep -q '"code":"schema_incompatible"' <<<"$(body /readyz)" || fail "/readyz sans schema_incompatible"
[[ "$(http /auth/login)" == 503 ]] || fail "/auth/login devrait renvoyer 503 sur base vide"
[[ "$(http /api/x)" == 503 ]] || fail "/api devrait renvoyer 503 sur base vide"
grep -q '"code":"schema_incompatible"' <<<"$(body /api/x)" || fail "/api sans schema_incompatible"
echo "ok  base vide : healthz 200, readyz et api 503 schema_incompatible"

# Comme le déploiement : conteneur éphémère, PG* seules, sans HEALTHCHECK.
migrate() {
  docker run --rm --network "$ID" --no-healthcheck \
    -e PGHOST="$ID-db" -e PGPORT=5432 -e PGDATABASE=zoltar -e PGUSER=zoltar -e PGPASSWORD=smoke \
    "$IMAGE" migrate 2>&1
}
out="$(migrate)" || fail "migrate : $out"
grep -q 'migrations appliquées' <<<"$out" || fail "migrate : rien d'appliqué sur base vide : $out"
[[ "$(http /readyz)" == 200 ]] || fail "/readyz après migrate, sans redémarrage"
echo "ok  migrate : readyz 200 sans redémarrer l'api"

# API fermée par défaut : sans session, tout est refusé.
for method in GET POST; do
  [[ "$(http /api/x "$method")" == 401 ]] || fail "$method /api/x après migrate : 401 attendu"
  grep -q '"code":"unauthenticated"' <<<"$(body /api/x "$method")" || fail "$method /api/x sans unauthenticated"
done
for method in GET POST; do
  [[ "$(http /webhooks "$method")" == 404 ]] || fail "$method /webhooks : 404 attendu"
  grep -q '"code":"not_found"' <<<"$(body /webhooks/x "$method")" || fail "$method /webhooks/x sans not_found"
done
[[ "$(http /api/me)" == 401 ]] || fail "/api/me sans session : 401 attendu"
grep -q '"code":"unauthenticated"' <<<"$(body /api/me)" || fail "/api/me sans unauthenticated"
echo "ok  api fermée : GET et POST /api/x et /api/me 401 unauthenticated, /webhooks 404"

# Lancement de la connexion : redirection PKCE vers Google, cookie de transaction.
hdrs="$(headers /auth/login | tr -d '\r')"
grep -q '^HTTP/[0-9.]* 302' <<<"$hdrs" || fail "/auth/login : 302 attendu : $hdrs"
location="$(grep -i '^location: ' <<<"$hdrs" | cut -d' ' -f2-)"
[[ "$location" == https://accounts.google.com/* ]] || fail "/auth/login : redirection vers $location"
for param in code_challenge_method=S256 code_challenge= state= nonce= client_id=smoke-client-id \
  redirect_uri=https%3A%2F%2Fzoltar.smoke.example%2Fauth%2Fcallback; do
  grep -q "$param" <<<"$location" || fail "/auth/login : $param absent de $location"
done
cookie="$(grep -i '^set-cookie: __Host-zoltar_login=' <<<"$hdrs")" || fail "/auth/login : cookie de transaction absent"
for attr in HttpOnly Secure SameSite=Lax 'Path=/' Max-Age=600; do
  grep -q "$attr" <<<"$cookie" || fail "/auth/login : cookie sans $attr : $cookie"
done
grep -qi 'domain=' <<<"$cookie" && fail "/auth/login : le cookie ne doit pas porter de Domain"
echo "ok  /auth/login : 302 vers Google (PKCE S256), cookie HttpOnly; Secure; SameSite=Lax"

[[ "$(http '/auth/callback?state=x&code=y')" == 400 ]] || fail "/auth/callback sans cookie : 400 attendu"
grep -q '"code":"login_state_invalid"' <<<"$(body '/auth/callback?state=x&code=y')" ||
  fail "/auth/callback sans cookie : login_state_invalid attendu"
echo "ok  /auth/callback sans cookie : 400 login_state_invalid"

# Clients (story 1.5). La session est posée directement en base, comme le
# ferait /auth/callback : la base ne garde que le SHA-256 de la valeur du cookie.
SESSION="$(head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n')"
docker exec "$ID-db" psql -q -U zoltar -d zoltar -c \
  "INSERT INTO noyau.sessions (id_hash, email, created_at, last_seen_at)
   VALUES (sha256(convert_to('$SESSION', 'UTF8')), 'moi@smoke.example', now(), now())" >/dev/null
# Appel avec la session et l'en-tête anti-CSRF ; corps puis statut en dernière ligne.
api() {
  local data=()
  [[ -n "${3:-}" ]] && data=(--data "$3")
  docker run --rm --network "$ID" "$CURL_IMAGE" -s -w '\n%{http_code}' -X "$1" \
    -H "Cookie: __Host-zoltar_session=$SESSION" -H 'X-Zoltar-Request: 1' \
    -H 'Content-Type: application/json' "${data[@]}" "http://$ID-api:8080$2"
}
PERSO=00000000-0000-7000-8000-000000000001
[[ "$(http /api/admin/clients)" == 401 ]] || fail "GET /api/admin/clients sans session : 401 attendu"
out="$(api GET /api/admin/clients)"
[[ "$(tail -n1 <<<"$out")" == 200 ]] || fail "GET /api/admin/clients avec session : 200 attendu : $out"
grep -q "\"id\":\"$PERSO\",\"kind\":\"personal\",\"name\":\"Perso\"" <<<"$out" ||
  fail "GET /api/admin/clients : contexte perso absent : $out"
out="$(api POST /api/admin/clients '{"name":"  Client Smoke "}')"
[[ "$(tail -n1 <<<"$out")" == 201 ]] || fail "déclaration d'un client fictif : 201 attendu : $out"
grep -q '"name":"Client Smoke"' <<<"$out" || fail "déclaration : nom normalisé absent : $out"
out="$(api POST "/api/admin/clients/$PERSO/retire")"
[[ "$(tail -n1 <<<"$out")" == 409 ]] || fail "retrait du perso : 409 attendu : $out"
grep -q '"code":"personal_context_immutable"' <<<"$out" || fail "retrait du perso : personal_context_immutable attendu : $out"
echo "ok  clients : 401 sans session, perso listé, client fictif déclaré (201), perso immuable (409)"

# Sources (story 2.1) : une source perso, dont le lancement OAuth est la
# route gardée par source_google_calendar.
out="$(api POST /api/admin/sources '{"client_id":"'"$PERSO"'","kind":"google_calendar","label":" Agenda smoke "}')"
[[ "$(tail -n1 <<<"$out")" == 201 ]] || fail "déclaration d'une source : 201 attendu : $out"
grep -q '"label":"Agenda smoke","enabled":true,"connected":false,"connected_at":null' <<<"$out" ||
  fail "déclaration d'une source : source active non connectée attendue : $out"
SOURCE="$(grep -o '"id":"[0-9a-f-]*"' <<<"$out" | head -n1 | cut -d'"' -f4)"
[[ -n "$SOURCE" ]] || fail "déclaration d'une source : id absent : $out"
echo "ok  sources : source perso déclarée (201), active et non connectée"

# Interrupteurs et flags (story 1.6). Chaque flag déclaré, avec la route
# qu'il garde : un flag ajouté au code sans être ajouté ici fait échouer la
# comparaison avec /api/flags.
declare -A FLAG_ROUTES=([cockpit_preview]=/api/cockpit/preview
  [source_google_calendar]="/api/admin/sources/$SOURCE/oauth/start")
status() { tail -n1 <<<"$1"; }
# expect OUT STATUT MOTIF QUOI : statut (dernière ligne de api) et extrait du corps.
expect() {
  [[ "$(status "$1")" == "$2" ]] || fail "$4 : $2 attendu : $1"
  grep -q -- "$3" <<<"$1" || fail "$4 : $3 absent : $1"
}
[[ "$(http /api/flags)" == 401 ]] || fail "GET /api/flags sans session : 401 attendu"
out="$(api GET /api/flags)"
[[ "$(status "$out")" == 200 ]] || fail "GET /api/flags : 200 attendu : $out"
got="$(grep -o '"[a-z0-9_]*":\(true\|false\)' <<<"$out" | sort)"
want="$(for f in "${!FLAG_ROUTES[@]}"; do printf '"%s":false\n' "$f"; done | sort)"
[[ "$got" == "$want" ]] || fail "GET /api/flags : $got ; attendu, tous désactivés : $want"
for f in "${!FLAG_ROUTES[@]}"; do
  out="$(api GET "${FLAG_ROUTES[$f]}")"
  expect "$out" 404 '"code":"feature_disabled"' "flag $f désactivé : ${FLAG_ROUTES[$f]}"
done
echo "ok  flags : chaque flag déclaré désactivé sur base neuve, sa route 404 feature_disabled"

out="$(api POST /api/admin/flags/inconnu/enable)"
expect "$out" 404 '"code":"flag_not_found"' "flag inconnu"
out="$(api POST /api/admin/flags/cockpit_preview/enable)"
expect "$out" 200 '"enabled":true' "activer cockpit_preview"
out="$(api GET /api/cockpit/preview)"
expect "$out" 200 '"preview":true' "cockpit_preview activé"
out="$(api POST /api/admin/flags/cockpit_preview/disable)"
expect "$out" 200 '"enabled":false' "désactiver cockpit_preview"
[[ "$(status "$(api GET /api/cockpit/preview)")" == 404 ]] || fail "cockpit_preview désactivé : 404 attendu"
echo "ok  flags : inconnu 404 flag_not_found, activé 200, désactivé 404"

out="$(api POST /api/admin/flags/source_google_calendar/enable)"
expect "$out" 200 '"enabled":true' "activer source_google_calendar"
hdrs="$(docker run --rm --network "$ID" "$CURL_IMAGE" -s -o /dev/null -D - \
  -H "Cookie: __Host-zoltar_session=$SESSION" "http://$ID-api:8080/api/admin/sources/$SOURCE/oauth/start" | tr -d '\r')"
grep -q '^HTTP/[0-9.]* 302' <<<"$hdrs" || fail "lancement OAuth flag activé : 302 attendu : $hdrs"
location="$(grep -i '^location: ' <<<"$hdrs" | cut -d' ' -f2-)"
[[ "$location" == https://accounts.google.com/* ]] || fail "lancement OAuth : redirection vers $location"
# Le seul droit demandé : calendar.readonly, rien d'autre dans scope.
grep -qE '[?&]scope=https%3A%2F%2Fwww\.googleapis\.com%2Fauth%2Fcalendar\.readonly(&|$)' <<<"$location" ||
  fail "lancement OAuth : scope autre que calendar.readonly seul : $location"
for param in code_challenge_method=S256 code_challenge= state= access_type=offline prompt=consent \
  client_id=smoke-source-client-id \
  redirect_uri=https%3A%2F%2Fzoltar.smoke.example%2Fapi%2Fadmin%2Fsources%2Foauth%2Fcallback; do
  grep -q "$param" <<<"$location" || fail "lancement OAuth : $param absent de $location"
done
out="$(api GET '/api/admin/sources/oauth/callback?state=x&code=y')"
expect "$out" 400 '"code":"source_oauth_state_invalid"' "retour OAuth sans transaction"
out="$(api POST /api/admin/flags/source_google_calendar/disable)"
expect "$out" 200 '"enabled":false' "désactiver source_google_calendar"
echo "ok  sources : flag activé, 302 vers Google (calendar.readonly seul, PKCE S256) ; retour sans transaction 400"

# Sans l'en-tête anti-CSRF, l'interrupteur ne bascule pas.
code="$(docker run --rm --network "$ID" "$CURL_IMAGE" -s -o /dev/null -w '%{http_code}' -X POST \
  -H "Cookie: __Host-zoltar_session=$SESSION" "http://$ID-api:8080/api/admin/modules/cockpit/disable")"
[[ "$code" == 403 ]] || fail "éteindre sans en-tête : 403 attendu, $code"
out="$(api POST /api/admin/modules/finance/disable)"
expect "$out" 404 '"code":"module_not_found"' "brique inconnue"
out="$(api POST /api/admin/modules/cockpit/disable)"
expect "$out" 200 '"name":"cockpit","enabled":false' "éteindre le cockpit"
out="$(api GET /api/cockpit/preview)"
expect "$out" 503 '"code":"module_disabled"' "cockpit éteint"
for path in /api/admin/modules /api/me /api/flags; do
  out="$(api GET "$path")"
  [[ "$(status "$out")" == 200 ]] || fail "cockpit éteint : GET $path devrait rester à 200 : $out"
done
grep -q '"modules":\[{"name":"cockpit","enabled":false' <<<"$(api GET /api/admin/modules)" ||
  fail "GET /api/admin/modules : cockpit éteint attendu"
out="$(api POST /api/admin/modules/cockpit/enable)"
expect "$out" 200 '"enabled":true' "rallumer le cockpit"
out="$(api GET /api/cockpit/preview)"
expect "$out" 404 '"code":"feature_disabled"' "cockpit rallumé : la brique devrait répondre de nouveau"
echo "ok  interrupteur : sans en-tête 403, inconnu 404, éteint 503 module_disabled (admin et me 200), rallumé"

out="$(migrate)" || fail "second migrate : $out"
grep -q 'déjà à jour' <<<"$out" || fail "second migrate : « déjà à jour » attendu : $out"
echo "ok  second migrate : déjà à jour, code 0"

# Rollback d'image simulé : la base porte une version que le binaire ne connaît pas.
docker exec "$ID-db" psql -q -U zoltar -d zoltar \
  -c "INSERT INTO public.schema_migrations (version, name) VALUES (9999, 'future')" >/dev/null
out="$(migrate)" || fail "migrate sur base plus récente : code non nul : $out"
grep -q 'base plus récente que le binaire' <<<"$out" || fail "migrate sur base plus récente : avertissement absent : $out"
[[ "$(http /readyz)" == 200 ]] || fail "/readyz sur base plus récente"
echo "ok  base plus récente : migrate avertit, code 0 ; readyz 200"

grep -q "\"tree\":\"$TREE\"" <<<"$(body /version)" || fail "/version sans le tree hash"
echo "ok  /version"

docker stop "$ID-db" >/dev/null
[[ "$(http /readyz)" == 503 ]] || fail "/readyz devrait renvoyer 503 base arrêtée"
[[ "$(http /healthz)" == 200 ]] || fail "/healthz ne doit pas dépendre de la base"
# Base arrêtée, /api et la connexion répondent 503 typé, jamais une ouverture
# ni une 500 (rétrospective de l'epic 1, F6).
for route in /api/me /api/cockpit/preview; do
  out="$(api GET "$route")"
  [[ "$(tail -n1 <<<"$out")" == 503 ]] || fail "$route base arrêtée : 503 attendu : $out"
  grep -q '"database_unavailable"' <<<"$out" || fail "$route base arrêtée : database_unavailable attendu : $out"
done
[[ "$(http /auth/callback)" == 503 ]] || fail "/auth/callback base arrêtée : 503 attendu"
out="$(body /auth/login)"
grep -q '"database_unavailable"' <<<"$out" || fail "/auth/login base arrêtée : database_unavailable attendu : $out"
[[ "$(http /auth/login)" == 503 ]] || fail "/auth/login base arrêtée : 503 attendu"
echo "ok  base arrêtée : readyz 503, healthz 200 ; /api/me, /api/cockpit/preview, /auth/login et /auth/callback 503"

# Le déploiement s'arrête sur un migrate en échec : il doit sortir en erreur.
code=0
out="$(migrate)" || code=$?
[[ "$code" == 1 ]] || fail "migrate base arrêtée : code $code, 1 attendu : $out"
grep -q 'migration en échec' <<<"$out" || fail "migrate base arrêtée : « migration en échec » absent : $out"
echo "ok  migrate base arrêtée : code 1"

docker stop "$ID-api" >/dev/null
[[ "$(docker inspect -f '{{.State.ExitCode}}' "$ID-api")" == 0 ]] || fail "arrêt non propre"
echo "ok  arrêt propre sur SIGTERM"

printf '\nSmoke test réussi.\n'
