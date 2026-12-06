package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

// fakeSchema renvoie une version (ou une erreur) et compte les lectures.
type fakeSchema struct {
	version int
	err     error
	reads   int
}

func (f *fakeSchema) SchemaVersion(context.Context) (int, error) {
	f.reads++
	return f.version, f.err
}

// fakeSessions est un faux accès du noyau : il accepte ou refuse toute
// requête, ou tombe en panne, et compte les lectures. Ses handlers répondent
// un JSON qui les identifie ; Me renvoie la session lue dans le contexte.
type fakeSessions struct {
	ok          bool
	err         error
	reads       int
	hasDeadline bool // la requête reçue portait une échéance
	calls       []string
}

const fakeEmail = "moi@example.com"

func (f *fakeSessions) Authenticate(r *http.Request) (noyau.Session, bool, error) {
	f.reads++
	_, f.hasDeadline = r.Context().Deadline()
	if !f.ok || f.err != nil {
		return noyau.Session{}, false, f.err
	}
	return noyau.Session{Email: fakeEmail}, true, nil
}

func (f *fakeSessions) route(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		f.calls = append(f.calls, name)
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"route": name})
	}
}

func (f *fakeSessions) Login(w http.ResponseWriter, r *http.Request)    { f.route("login")(w, r) }
func (f *fakeSessions) Callback(w http.ResponseWriter, r *http.Request) { f.route("callback")(w, r) }
func (f *fakeSessions) Logout(w http.ResponseWriter, r *http.Request)   { f.route("logout")(w, r) }
func (f *fakeSessions) Me(w http.ResponseWriter, r *http.Request) {
	f.calls = append(f.calls, "me")
	s, ok := noyau.SessionFrom(r.Context())
	if !ok {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"route": "me", "email": ""})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"route": "me", "email": s.Email})
}

// fakeAdmin est une fausse administration des clients : chaque handler
// répond un JSON qui l'identifie, avec l'identifiant lu dans le chemin.
type fakeAdmin struct{}

func adminRoute(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"route": name, "id": r.PathValue("id")})
	}
}

func (fakeAdmin) ListClients(w http.ResponseWriter, r *http.Request)   { adminRoute("list")(w, r) }
func (fakeAdmin) DeclareClient(w http.ResponseWriter, r *http.Request) { adminRoute("declare")(w, r) }
func (fakeAdmin) RetireClient(w http.ResponseWriter, r *http.Request)  { adminRoute("retire")(w, r) }
func (fakeAdmin) ReactivateClient(w http.ResponseWriter, r *http.Request) {
	adminRoute("reactivate")(w, r)
}

func (fakeAdmin) ListModules(w http.ResponseWriter, r *http.Request) { adminRoute("modules")(w, r) }
func (fakeAdmin) EnableModule(w http.ResponseWriter, r *http.Request) {
	adminRoute("enable-module:"+r.PathValue("module"))(w, r)
}
func (fakeAdmin) DisableModule(w http.ResponseWriter, r *http.Request) {
	adminRoute("disable-module:"+r.PathValue("module"))(w, r)
}
func (fakeAdmin) ListFlags(w http.ResponseWriter, r *http.Request) { adminRoute("flags")(w, r) }
func (fakeAdmin) EnableFlag(w http.ResponseWriter, r *http.Request) {
	adminRoute("enable-flag:"+r.PathValue("name"))(w, r)
}
func (fakeAdmin) DisableFlag(w http.ResponseWriter, r *http.Request) {
	adminRoute("disable-flag:"+r.PathValue("name"))(w, r)
}
func (fakeAdmin) FrontFlags(w http.ResponseWriter, r *http.Request)  { adminRoute("front-flags")(w, r) }
func (fakeAdmin) ListSources(w http.ResponseWriter, r *http.Request) { adminRoute("sources")(w, r) }
func (fakeAdmin) DeclareSource(w http.ResponseWriter, r *http.Request) {
	adminRoute("declare-source")(w, r)
}
func (fakeAdmin) EnableSource(w http.ResponseWriter, r *http.Request) {
	adminRoute("enable-source")(w, r)
}
func (fakeAdmin) DisableSource(w http.ResponseWriter, r *http.Request) {
	adminRoute("disable-source")(w, r)
}
func (fakeAdmin) StartSourceOAuth(w http.ResponseWriter, r *http.Request) {
	adminRoute("start-source-oauth")(w, r)
}
func (fakeAdmin) SourceOAuthCallback(w http.ResponseWriter, r *http.Request) {
	adminRoute("source-oauth-callback")(w, r)
}

// fakeModules est un faux port des interrupteurs : toutes les briques
// allumées ou éteintes, ou en panne ; il compte les lectures et note
// l'échéance reçue.
type fakeModules struct {
	on          bool
	err         error
	reads       int
	hasDeadline bool
}

func (f *fakeModules) Enabled(ctx context.Context, _ string) (bool, error) {
	f.reads++
	_, f.hasDeadline = ctx.Deadline()
	return f.on, f.err
}

func onModules() *fakeModules { return &fakeModules{on: true} }

// cockpitBrick est une fausse brique cockpit : elle répond 200 avec le
// chemin et l'adresse de la session.
func cockpitBrick() []Brick {
	return []Brick{{Name: "cockpit", Routes: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := noyau.SessionFrom(r.Context())
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"route": "cockpit", "path": r.URL.Path, "email": s.Email})
	})}}
}

const minSchema = 4

// newHandler câble un accès qui refuse toute session.
func newHandler(env string, db Pinger, schema SchemaReader) http.Handler {
	return NewHandler(env, db, schema, minSchema, &fakeSessions{}, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
}

func current() *fakeSchema { return &fakeSchema{version: minSchema} }

func do(t *testing.T, h http.Handler, method, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	var body map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s %s : corps non JSON : %q", method, path, rec.Body.String())
		}
	}
	return rec.Code, body
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestHealthzIgnoresDatabase(t *testing.T) {
	h := newHandler("staging", fakeDB{err: errors.New("down")}, current())
	if code, _ := do(t, h, "GET", "/healthz"); code != http.StatusOK {
		t.Fatalf("/healthz = %d, attendu 200 même base coupée", code)
	}
}

func TestReadyz(t *testing.T) {
	if code, _ := do(t, newHandler("staging", fakeDB{}, current()), "GET", "/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz base OK = %d, attendu 200", code)
	}
	code, body := do(t, newHandler("staging", fakeDB{err: errors.New("down")}, current()), "GET", "/readyz")
	if code != http.StatusServiceUnavailable || body["database"] != "down" {
		t.Fatalf("/readyz base coupée = %d %v, attendu 503 database=down", code, body)
	}
}

func TestVersion(t *testing.T) {
	code, body := do(t, newHandler("prod", fakeDB{}, current()), "GET", "/version")
	if code != http.StatusOK || body["env"] != "prod" || body["tree"] == "" {
		t.Fatalf("/version = %d %v", code, body)
	}
}

func TestMethodAndPath(t *testing.T) {
	h := newHandler("staging", fakeDB{}, current())
	// Réponses d'erreur du routeur standard : texte brut, pas JSON.
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"POST", "/healthz", http.StatusMethodNotAllowed},
		{"GET", "/inconnu", http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s = %d, attendu %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

// errorCode extrait error.code d'un corps {"error":{"code","message"}}.
func errorCode(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

// Matrice de la story 1.2 : base trop ancienne, compatible, plus récente.
// Schéma compatible, /api reste fermée sans session (401, story 1.3).
func TestSchemaGate(t *testing.T) {
	tests := []struct {
		name         string
		version      int
		wantReady    int
		wantReadyErr string // error.code attendu sur /readyz ; vide si prête
		wantAPI      int
		wantAPIErr   string
	}{
		{"base vide", 0, http.StatusServiceUnavailable, "schema_incompatible", http.StatusServiceUnavailable, "schema_incompatible"},
		{"base trop ancienne", minSchema - 1, http.StatusServiceUnavailable, "schema_incompatible", http.StatusServiceUnavailable, "schema_incompatible"},
		{"base compatible", minSchema, http.StatusOK, "", http.StatusUnauthorized, "unauthenticated"},
		{"base plus récente", minSchema + 5, http.StatusOK, "", http.StatusUnauthorized, "unauthenticated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHandler("staging", fakeDB{}, &fakeSchema{version: tt.version})
			if code, _ := do(t, h, "GET", "/healthz"); code != http.StatusOK {
				t.Errorf("/healthz = %d, 200 attendu quel que soit le schéma", code)
			}
			code, body := do(t, h, "GET", "/readyz")
			if code != tt.wantReady || errorCode(body) != tt.wantReadyErr {
				t.Errorf("/readyz = %d %v, %d %q attendu", code, body, tt.wantReady, tt.wantReadyErr)
			}
			for _, path := range []string{"/api", "/api/", "/api/admin/clients"} {
				for _, method := range []string{"GET", "POST"} {
					rec := httptest.NewRecorder()
					h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
					if rec.Code != tt.wantAPI {
						t.Errorf("%s %s = %d, %d attendu", method, path, rec.Code, tt.wantAPI)
					}
					var b map[string]any
					if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || errorCode(b) != tt.wantAPIErr {
						t.Errorf("%s %s : corps %q, error.code %q attendu", method, path, rec.Body.String(), tt.wantAPIErr)
					}
				}
			}
		})
	}
}

// Le message de schema_incompatible est présent (format d'erreur unique).
func TestSchemaIncompatibleMessage(t *testing.T) {
	h := newHandler("staging", fakeDB{}, &fakeSchema{version: 0})
	_, body := do(t, h, "GET", "/readyz")
	e, _ := body["error"].(map[string]any)
	if msg, _ := e["message"].(string); msg == "" {
		t.Fatalf("message absent : %v", body)
	}
}

// La base injoignable garde sa réponse : le contrôle de schéma ne la masque pas.
func TestReadyzDatabaseDownBeforeSchema(t *testing.T) {
	schema := &fakeSchema{version: 0}
	h := newHandler("staging", fakeDB{err: errors.New("down")}, schema)
	code, body := do(t, h, "GET", "/readyz")
	if code != http.StatusServiceUnavailable || body["database"] != "down" {
		t.Fatalf("/readyz = %d %v, 503 database=down attendu", code, body)
	}
	if schema.reads != 0 {
		t.Fatalf("version lue %d fois alors que la base est injoignable", schema.reads)
	}
}

// Version illisible : 503, jamais d'ouverture par défaut.
func TestSchemaReadError(t *testing.T) {
	h := newHandler("staging", fakeDB{}, &fakeSchema{err: errors.New("boom")})
	for _, path := range []string{"/readyz", "/api/x"} {
		code, errCode, msg := request(t, h, "GET", path, "")
		if code != http.StatusServiceUnavailable || errCode != "database_unavailable" || msg == "" {
			t.Errorf("%s = %d %q %q, 503 database_unavailable avec message attendu", path, code, errCode, msg)
		}
	}
}

// La version est relue à chaque contrôle : l'api devient prête dès que
// migrate passe, et se referme si la base redescend (restauration).
func TestSchemaGateRereadsEveryCheck(t *testing.T) {
	schema := &fakeSchema{version: minSchema - 1}
	h := newHandler("staging", fakeDB{}, schema)
	if code, _ := do(t, h, "GET", "/readyz"); code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz avant migrate = %d, 503 attendu", code)
	}
	schema.version = minSchema // migrate est passé
	if code, _ := do(t, h, "GET", "/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz après migrate = %d, 200 attendu", code)
	}
	schema.version = minSchema - 1 // sauvegarde plus ancienne restaurée
	code, body := do(t, h, "GET", "/readyz")
	if code != http.StatusServiceUnavailable || errorCode(body) != "schema_incompatible" {
		t.Fatalf("/readyz après restauration = %d %v, 503 schema_incompatible attendu", code, body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/x", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/api/x après restauration = %d, 503 attendu", rec.Code)
	}
}

// request envoie une requête, avec l'en-tête anti-CSRF si csrf n'est pas vide,
// et renvoie le statut et le corps d'erreur décodé.
func request(t *testing.T, h http.Handler, method, path, csrf string) (int, string, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	if csrf != "" {
		r.Header.Set("X-Zoltar-Request", csrf)
	}
	h.ServeHTTP(rec, r)
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("%s %s : Content-Type %q, application/json attendu", method, path, ct)
	}
	var body struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s %s : corps non JSON : %q", method, path, rec.Body.String())
	}
	return rec.Code, body.Error.Code, body.Error.Message
}

// Matrice de la story 1.3 : une ligne par cas, dans l'ordre
// schéma → session → anti-CSRF → route.
func TestClosedAPI(t *testing.T) {
	const (
		closed = iota // aucune session
		open          // session valide (faux port)
		broken        // port de session en panne
	)
	tests := []struct {
		name         string
		schema       int
		session      int
		method, path string
		csrf         string
		want         int
		wantCode     string
	}{
		{"lecture anonyme", minSchema, closed, "GET", "/api/x", "", http.StatusUnauthorized, "unauthenticated"},
		{"lecture anonyme HEAD", minSchema, closed, "HEAD", "/api/x", "", http.StatusUnauthorized, "unauthenticated"},
		{"écriture anonyme", minSchema, closed, "POST", "/api/x", "", http.StatusUnauthorized, "unauthenticated"},
		{"écriture anonyme avec en-tête", minSchema, closed, "POST", "/api/x", "1", http.StatusUnauthorized, "unauthenticated"},
		{"écriture sans en-tête", minSchema, open, "POST", "/api/x", "", http.StatusForbidden, "csrf_header_missing"},
		{"écriture complète", minSchema, open, "POST", "/api/x", "1", http.StatusNotFound, "not_found"},
		{"lecture avec session", minSchema, open, "GET", "/api/x", "", http.StatusNotFound, "not_found"},
		{"OPTIONS sans en-tête", minSchema, open, "OPTIONS", "/api/x", "", http.StatusNotFound, "not_found"},
		{"en-tête faux", minSchema, open, "POST", "/api/x", "0", http.StatusForbidden, "csrf_header_missing"},
		{"en-tête true", minSchema, open, "POST", "/api/x", "true", http.StatusForbidden, "csrf_header_missing"},
		{"DELETE sans en-tête", minSchema, open, "DELETE", "/api/x", "", http.StatusForbidden, "csrf_header_missing"},
		{"PUT sans en-tête", minSchema, open, "PUT", "/api/x", "", http.StatusForbidden, "csrf_header_missing"},
		{"PATCH sans en-tête", minSchema, open, "PATCH", "/api/x", "", http.StatusForbidden, "csrf_header_missing"},
		{"schéma ancien sans session", minSchema - 1, closed, "GET", "/api/x", "", http.StatusServiceUnavailable, "schema_incompatible"},
		{"schéma ancien avec session", minSchema - 1, open, "POST", "/api/x", "1", http.StatusServiceUnavailable, "schema_incompatible"},
		{"schéma ancien, session en panne", minSchema - 1, broken, "GET", "/api/x", "", http.StatusServiceUnavailable, "schema_incompatible"},
		{"session en panne", minSchema, broken, "GET", "/api/x", "", http.StatusServiceUnavailable, "database_unavailable"},
		{"moi anonyme", minSchema, closed, "GET", "/api/me", "", http.StatusUnauthorized, "unauthenticated"},
		{"moi, session en panne", minSchema, broken, "GET", "/api/me", "", http.StatusServiceUnavailable, "database_unavailable"},
		{"déconnexion anonyme", minSchema, closed, "POST", "/api/logout", "1", http.StatusUnauthorized, "unauthenticated"},
		{"déconnexion sans en-tête", minSchema, open, "POST", "/api/logout", "", http.StatusForbidden, "csrf_header_missing"},
		{"déconnexion en GET", minSchema, open, "GET", "/api/logout", "", http.StatusNotFound, "not_found"},
		{"moi en POST", minSchema, open, "POST", "/api/me", "1", http.StatusNotFound, "not_found"},
		{"moi, schéma ancien", minSchema - 1, open, "GET", "/api/me", "", http.StatusServiceUnavailable, "schema_incompatible"},
		{"racine /api anonyme", minSchema, closed, "GET", "/api", "", http.StatusUnauthorized, "unauthenticated"},
		{"clients anonyme", minSchema, closed, "GET", "/api/admin/clients", "", http.StatusUnauthorized, "unauthenticated"},
		{"déclarer anonyme", minSchema, closed, "POST", "/api/admin/clients", "1", http.StatusUnauthorized, "unauthenticated"},
		{"déclarer sans en-tête", minSchema, open, "POST", "/api/admin/clients", "", http.StatusForbidden, "csrf_header_missing"},
		{"retirer sans en-tête", minSchema, open, "POST", "/api/admin/clients/x/retire", "", http.StatusForbidden, "csrf_header_missing"},
		{"réactiver sans en-tête", minSchema, open, "POST", "/api/admin/clients/x/reactivate", "", http.StatusForbidden, "csrf_header_missing"},
		{"clients, schéma ancien", minSchema - 1, open, "GET", "/api/admin/clients", "", http.StatusServiceUnavailable, "schema_incompatible"},
		{"clients en DELETE", minSchema, open, "DELETE", "/api/admin/clients/x", "1", http.StatusNotFound, "not_found"},
		{"clients en PUT", minSchema, open, "PUT", "/api/admin/clients/x", "1", http.StatusNotFound, "not_found"},
		{"clients en PATCH", minSchema, open, "PATCH", "/api/admin/clients/x", "1", http.StatusNotFound, "not_found"},
		{"retirer en GET", minSchema, open, "GET", "/api/admin/clients/x/retire", "", http.StatusNotFound, "not_found"},
		{"briques anonyme", minSchema, closed, "GET", "/api/admin/modules", "", http.StatusUnauthorized, "unauthenticated"},
		{"éteindre anonyme", minSchema, closed, "POST", "/api/admin/modules/cockpit/disable", "1", http.StatusUnauthorized, "unauthenticated"},
		{"éteindre sans en-tête", minSchema, open, "POST", "/api/admin/modules/cockpit/disable", "", http.StatusForbidden, "csrf_header_missing"},
		{"allumer sans en-tête", minSchema, open, "POST", "/api/admin/modules/cockpit/enable", "", http.StatusForbidden, "csrf_header_missing"},
		{"éteindre en GET", minSchema, open, "GET", "/api/admin/modules/cockpit/disable", "", http.StatusNotFound, "not_found"},
		{"flags admin anonyme", minSchema, closed, "GET", "/api/admin/flags", "", http.StatusUnauthorized, "unauthenticated"},
		{"activer un flag anonyme", minSchema, closed, "POST", "/api/admin/flags/x/enable", "1", http.StatusUnauthorized, "unauthenticated"},
		{"activer un flag sans en-tête", minSchema, open, "POST", "/api/admin/flags/x/enable", "", http.StatusForbidden, "csrf_header_missing"},
		{"désactiver un flag sans en-tête", minSchema, open, "POST", "/api/admin/flags/x/disable", "", http.StatusForbidden, "csrf_header_missing"},
		{"flags du front anonyme", minSchema, closed, "GET", "/api/flags", "", http.StatusUnauthorized, "unauthenticated"},
		{"flags du front en POST", minSchema, open, "POST", "/api/flags", "1", http.StatusNotFound, "not_found"},
		{"flags, schéma ancien", minSchema - 1, open, "GET", "/api/flags", "", http.StatusServiceUnavailable, "schema_incompatible"},
		{"cockpit anonyme", minSchema, closed, "GET", "/api/cockpit/preview", "", http.StatusUnauthorized, "unauthenticated"},
		{"cockpit, schéma ancien", minSchema - 1, open, "GET", "/api/cockpit/preview", "", http.StatusServiceUnavailable, "schema_incompatible"},
		{"cockpit, écriture sans en-tête", minSchema, open, "POST", "/api/cockpit/x", "", http.StatusForbidden, "csrf_header_missing"},
		{"cockpit, session en panne", minSchema, broken, "GET", "/api/cockpit/preview", "", http.StatusServiceUnavailable, "database_unavailable"},
		{"préfixe voisin du cockpit", minSchema, open, "GET", "/api/cockpitx", "", http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions := &fakeSessions{}
			switch tt.session {
			case open:
				sessions = &fakeSessions{ok: true}
			case broken:
				sessions = &fakeSessions{err: errors.New("pg : connexion refusée")}
			}
			h := NewHandler("staging", fakeDB{}, &fakeSchema{version: tt.schema}, minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
			if tt.method == "HEAD" {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil))
				if rec.Code != tt.want {
					t.Fatalf("%s %s = %d, %d attendu", tt.method, tt.path, rec.Code, tt.want)
				}
				return
			}
			code, errCode, msg := request(t, h, tt.method, tt.path, tt.csrf)
			if code != tt.want || errCode != tt.wantCode || msg == "" {
				t.Fatalf("%s %s = %d %q %q, %d %q attendu", tt.method, tt.path, code, errCode, msg, tt.want, tt.wantCode)
			}
		})
	}
}

// La session est lue sous l'échéance de 2 s de la chaîne (elle sera en base).
func TestClosedAPISessionDeadline(t *testing.T) {
	sessions := &fakeSessions{ok: true}
	h := NewHandler("staging", fakeDB{}, current(), minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	request(t, h, "GET", "/api/x", "")
	if sessions.reads != 1 || !sessions.hasDeadline {
		t.Fatalf("session lue %d fois, échéance %v : une lecture avec échéance attendue", sessions.reads, sessions.hasDeadline)
	}
}

// Schéma trop ancien : la session n'est même pas lue (elle sera en base).
func TestClosedAPISchemaBeforeSession(t *testing.T) {
	sessions := &fakeSessions{ok: true}
	h := NewHandler("staging", fakeDB{}, &fakeSchema{version: 0}, minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	request(t, h, "GET", "/api/x", "")
	if sessions.reads != 0 {
		t.Fatalf("session lue %d fois sur un schéma trop ancien", sessions.reads)
	}
}

// Port de session en panne : 503 database_unavailable, message générique,
// détail dans le journal seulement.
func TestClosedAPISessionError(t *testing.T) {
	var logs strings.Builder
	log := slog.New(slog.NewTextHandler(&logs, nil))
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{err: errors.New("pg : connexion refusée")}, fakeAdmin{}, onModules(), cockpitBrick(), log)
	code, errCode, msg := request(t, h, "GET", "/api/x", "")
	if code != http.StatusServiceUnavailable || errCode != "database_unavailable" {
		t.Fatalf("= %d %q, 503 database_unavailable attendu", code, errCode)
	}
	if strings.Contains(msg, "pg") {
		t.Fatalf("détail interne dans la réponse : %q", msg)
	}
	if !strings.Contains(logs.String(), "pg : connexion refusée") {
		t.Fatalf("détail absent du journal : %q", logs.String())
	}
}

// /webhooks n'existe pas : 404 au format d'erreur, quelle que soit la méthode,
// même avec une session et l'en-tête.
func TestWebhooksNotFound(t *testing.T) {
	for _, sessions := range []*fakeSessions{{}, {ok: true}} {
		h := NewHandler("staging", fakeDB{}, current(), minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
		for _, path := range []string{"/webhooks", "/webhooks/", "/webhooks/x", "/webhooks/google/calendar"} {
			for _, method := range []string{"GET", "POST", "DELETE"} {
				for _, csrf := range []string{"", "1"} {
					if code, errCode, _ := request(t, h, method, path, csrf); code != http.StatusNotFound || errCode != "not_found" {
						t.Errorf("%s %s = %d %q, 404 not_found attendu", method, path, code, errCode)
					}
				}
			}
		}
	}
}

// Routes publiques : aucune session demandée, comportement inchangé.
func TestPublicRoutesWithoutSession(t *testing.T) {
	sessions := &fakeSessions{}
	h := NewHandler("staging", fakeDB{}, current(), minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	for _, path := range []string{"/healthz", "/readyz", "/version"} {
		if code, _ := do(t, h, "GET", path); code != http.StatusOK {
			t.Errorf("%s = %d, 200 attendu sans session", path, code)
		}
	}
	if sessions.reads != 0 {
		t.Fatalf("session lue %d fois sur les routes publiques", sessions.reads)
	}
}

// Les routes /api reçoivent la session dans le contexte ; les handlers du
// noyau sont atteints une fois la chaîne passée.
func TestAPIRoutesReceiveSession(t *testing.T) {
	sessions := &fakeSessions{ok: true}
	h := NewHandler("staging", fakeDB{}, current(), minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	code, body := do(t, h, "GET", "/api/me")
	if code != http.StatusOK || body["route"] != "me" || body["email"] != fakeEmail {
		t.Fatalf("GET /api/me = %d %v, 200 avec l'adresse de la session attendu", code, body)
	}
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/logout", nil)
	r.Header.Set("X-Zoltar-Request", "1")
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"logout"`) {
		t.Fatalf("POST /api/logout = %d %q, handler du noyau attendu", rec.Code, rec.Body.String())
	}
}

// Le parcours de connexion est public (aucune session lue) mais derrière le
// contrôle de schéma.
func TestAuthRoutes(t *testing.T) {
	for _, path := range []string{"/auth/login", "/auth/callback"} {
		sessions := &fakeSessions{}
		h := NewHandler("staging", fakeDB{}, current(), minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
		code, body := do(t, h, "GET", path)
		if code != http.StatusOK || body["route"] != strings.TrimPrefix(path, "/auth/") {
			t.Errorf("GET %s = %d %v, handler du noyau attendu", path, code, body)
		}
		if sessions.reads != 0 {
			t.Errorf("GET %s : session lue %d fois", path, sessions.reads)
		}

		sessions = &fakeSessions{}
		h = NewHandler("staging", fakeDB{}, &fakeSchema{version: minSchema - 1}, minSchema, sessions, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
		if code, errCode, _ := request(t, h, "GET", path, ""); code != http.StatusServiceUnavailable || errCode != "schema_incompatible" {
			t.Errorf("GET %s sur schéma ancien = %d %q, 503 schema_incompatible attendu", path, code, errCode)
		}
		if len(sessions.calls) != 0 {
			t.Errorf("GET %s sur schéma ancien : handler appelé %v", path, sessions.calls)
		}

		h = NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{}, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "POST", path, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, 405 attendu", path, rec.Code)
		}
	}
}

// Les routes d'administration des clients sont montées derrière la chaîne et
// reçoivent l'identifiant du chemin.
func TestAdminClientsRoutes(t *testing.T) {
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{ok: true}, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	for _, tc := range []struct{ method, path, route, id string }{
		{"GET", "/api/admin/clients", "list", ""},
		{"POST", "/api/admin/clients", "declare", ""},
		{"POST", "/api/admin/clients/abc/retire", "retire", "abc"},
		{"POST", "/api/admin/clients/abc/reactivate", "reactivate", "abc"},
	} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
		r.Header.Set("X-Zoltar-Request", "1")
		h.ServeHTTP(rec, r)
		var body map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusOK || body["route"] != tc.route || body["id"] != tc.id {
			t.Errorf("%s %s = %d %q, route %q id %q attendus", tc.method, tc.path, rec.Code, rec.Body.String(), tc.route, tc.id)
		}
	}
}

// Les routes des sources sont montées derrière la chaîne et reçoivent
// l'identifiant du chemin ; le retour OAuth, à l'URI fixe, ne se confond pas
// avec une source d'identifiant « oauth ».
func TestAdminSourcesRoutes(t *testing.T) {
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{ok: true}, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	for _, tc := range []struct{ method, path, route, id string }{
		{"GET", "/api/admin/sources", "sources", ""},
		{"POST", "/api/admin/sources", "declare-source", ""},
		{"POST", "/api/admin/sources/abc/enable", "enable-source", "abc"},
		{"POST", "/api/admin/sources/abc/disable", "disable-source", "abc"},
		{"GET", "/api/admin/sources/abc/oauth/start", "start-source-oauth", "abc"},
		{"GET", "/api/admin/sources/oauth/callback", "source-oauth-callback", ""},
	} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
		r.Header.Set("X-Zoltar-Request", "1")
		h.ServeHTTP(rec, r)
		var body map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusOK || body["route"] != tc.route || body["id"] != tc.id {
			t.Errorf("%s %s = %d %q, route %q id %q attendus", tc.method, tc.path, rec.Code, rec.Body.String(), tc.route, tc.id)
		}
	}
	// Le retour OAuth et le lancement sont des GET : sans session, 401.
	h = NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{}, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	for _, path := range []string{"/api/admin/sources/oauth/callback", "/api/admin/sources/abc/oauth/start"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s sans session = %d, 401 attendu", path, rec.Code)
		}
	}
}

// Les routes des briques et des flags sont montées derrière la chaîne et
// reçoivent le nom du chemin.
func TestAdminSwitchesRoutes(t *testing.T) {
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{ok: true}, fakeAdmin{}, onModules(), cockpitBrick(), quiet)
	for _, tc := range []struct{ method, path, route string }{
		{"GET", "/api/admin/modules", "modules"},
		{"POST", "/api/admin/modules/cockpit/enable", "enable-module:cockpit"},
		{"POST", "/api/admin/modules/finance/disable", "disable-module:finance"},
		{"GET", "/api/admin/flags", "flags"},
		{"POST", "/api/admin/flags/cockpit_preview/enable", "enable-flag:cockpit_preview"},
		{"POST", "/api/admin/flags/cockpit_preview/disable", "disable-flag:cockpit_preview"},
		{"GET", "/api/flags", "front-flags"},
	} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
		r.Header.Set("X-Zoltar-Request", "1")
		h.ServeHTTP(rec, r)
		var body map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusOK || body["route"] != tc.route {
			t.Errorf("%s %s = %d %q, route %q attendue", tc.method, tc.path, rec.Code, rec.Body.String(), tc.route)
		}
	}
}

// Brique éteinte : /api/cockpit/... répond 503 module_disabled, sans
// atteindre la brique ; l'administration, la session et /api/flags restent
// servis. Allumée, la brique reçoit la requête avec la session.
func TestModuleGate(t *testing.T) {
	modules := &fakeModules{}
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{ok: true}, fakeAdmin{}, modules, cockpitBrick(), quiet)
	for _, path := range []string{"/api/cockpit/preview", "/api/cockpit/", "/api/cockpit", "/api/cockpit/inconnu"} {
		for _, method := range []string{"GET", "POST"} {
			code, errCode, msg := request(t, h, method, path, "1")
			if code != http.StatusServiceUnavailable || errCode != "module_disabled" || msg == "" {
				t.Errorf("%s %s brique éteinte = %d %q, 503 module_disabled attendu", method, path, code, errCode)
			}
			// Le message nomme la brique à rallumer (rétrospective de l'epic 1, F7).
			if !strings.Contains(msg, "POST /api/admin/modules/cockpit/enable") {
				t.Errorf("%s %s brique éteinte : message %q sans la route de la brique", method, path, msg)
			}
		}
	}
	if !modules.hasDeadline {
		t.Error("interrupteur lu sans échéance")
	}
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/me"},
		{"POST", "/api/logout"},
		{"GET", "/api/flags"},
		{"GET", "/api/admin/modules"},
		{"POST", "/api/admin/modules/cockpit/enable"},
		{"GET", "/api/admin/clients"},
	} {
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
		r.Header.Set("X-Zoltar-Request", "1")
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Errorf("%s %s brique éteinte = %d %s, 200 attendu", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	reads := modules.reads
	modules.on = true
	code, body := do(t, h, "GET", "/api/cockpit/preview")
	if code != http.StatusOK || body["route"] != "cockpit" || body["path"] != "/api/cockpit/preview" || body["email"] != fakeEmail {
		t.Fatalf("brique allumée = %d %v, routes du cockpit avec la session attendues", code, body)
	}
	if modules.reads != reads+1 {
		t.Fatalf("interrupteur lu %d fois pour une requête, 1 attendue", modules.reads-reads)
	}
}

// L'interrupteur n'est lu qu'après la chaîne /api : ni sans session, ni sur
// un schéma trop ancien.
func TestModuleGateAfterChain(t *testing.T) {
	modules := &fakeModules{}
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{}, fakeAdmin{}, modules, cockpitBrick(), quiet)
	if code, errCode, _ := request(t, h, "GET", "/api/cockpit/preview", ""); code != http.StatusUnauthorized || errCode != "unauthenticated" {
		t.Fatalf("anonyme, brique éteinte = %d %q, 401 attendu", code, errCode)
	}
	h = NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{ok: true}, fakeAdmin{}, modules, cockpitBrick(), quiet)
	if code, errCode, _ := request(t, h, "POST", "/api/cockpit/preview", ""); code != http.StatusForbidden || errCode != "csrf_header_missing" {
		t.Fatalf("écriture sans en-tête, brique éteinte = %d %q, 403 attendu", code, errCode)
	}
	if modules.reads != 0 {
		t.Fatalf("interrupteur lu %d fois avant la fin de la chaîne", modules.reads)
	}
}

// Brique montée mais non déclarée au noyau (défaut de câblage) : 500
// internal, détail au journal, jamais une ouverture.
func TestModuleGateUndeclared(t *testing.T) {
	var logs strings.Builder
	log := slog.New(slog.NewTextHandler(&logs, nil))
	modules := &fakeModules{on: true, err: fmt.Errorf("%w : %q", noyau.ErrModuleNotFound, "cockpit")}
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{ok: true}, fakeAdmin{}, modules, cockpitBrick(), log)
	code, errCode, _ := request(t, h, "GET", "/api/cockpit/preview", "")
	if code != http.StatusInternalServerError || errCode != "internal" {
		t.Fatalf("= %d %q, 500 internal attendu", code, errCode)
	}
	if !strings.Contains(logs.String(), "brique inconnue") || strings.Contains(logs.String(), "interrupteur impossible") {
		t.Fatalf("journal inattendu : %q", logs.String())
	}
}

// Interrupteur illisible : 503 database_unavailable, jamais une ouverture ;
// détail dans le journal seulement.
func TestModuleGateError(t *testing.T) {
	var logs strings.Builder
	log := slog.New(slog.NewTextHandler(&logs, nil))
	modules := &fakeModules{on: true, err: errors.New("pg : connexion refusée")}
	h := NewHandler("staging", fakeDB{}, current(), minSchema, &fakeSessions{ok: true}, fakeAdmin{}, modules, cockpitBrick(), log)
	code, errCode, msg := request(t, h, "GET", "/api/cockpit/preview", "")
	if code != http.StatusServiceUnavailable || errCode != "database_unavailable" || strings.Contains(msg, "pg") {
		t.Fatalf("= %d %q %q, 503 database_unavailable attendu", code, errCode, msg)
	}
	if !strings.Contains(logs.String(), "pg : connexion refusée") {
		t.Fatalf("détail absent du journal : %q", logs.String())
	}
}

// Le message de module_disabled nomme la brique de la requête, pas une brique
// fixe (rétrospective de l'epic 1, F7).
func TestModuleDisabledNamesBrick(t *testing.T) {
	for _, name := range []string{"cockpit", "autre"} {
		if msg := moduleDisabled(name).Message; !strings.Contains(msg, "POST /api/admin/modules/"+name+"/enable") {
			t.Errorf("moduleDisabled(%q) = %q", name, msg)
		}
	}
}
