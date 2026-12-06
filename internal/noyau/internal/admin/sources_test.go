package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Lordkode/zoltar/internal/noyau/internal/sources"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// srcStore est un stockage des sources en mémoire : les clients connus sont
// le perso, un actif et un retiré (fixture des clients).
type srcStore struct {
	list []sources.Source
	err  error // panne simulée
}

func (m *srcStore) List(context.Context) ([]sources.Source, error) { return m.list, m.err }

func (m *srcStore) Get(_ context.Context, id uuid.UUID) (sources.Source, error) {
	if m.err != nil {
		return sources.Source{}, m.err
	}
	for _, s := range m.list {
		if s.ID == id {
			return s, nil
		}
	}
	return sources.Source{}, sources.ErrNotFound
}

func (m *srcStore) Insert(_ context.Context, s sources.Source) error {
	switch {
	case m.err != nil:
		return m.err
	case s.ClientID == retiredID:
		return sources.ErrClientRetired
	case s.ClientID != personalID && s.ClientID != activeID:
		return sources.ErrClientNotFound
	}
	m.list = append(m.list, s)
	return nil
}

func (m *srcStore) SetEnabled(_ context.Context, id uuid.UUID, enabled bool) (sources.Source, error) {
	if m.err != nil {
		return sources.Source{}, m.err
	}
	for i := range m.list {
		if m.list[i].ID == id {
			m.list[i].Enabled = enabled
			return m.list[i], nil
		}
	}
	return sources.Source{}, sources.ErrNotFound
}

// fakeAuth est une fausse connexion OAuth : elle renvoie l'erreur posée, ou
// une URL et l'id reçu.
type fakeAuth struct {
	err      error
	callback uuid.UUID
}

func (f *fakeAuth) Start(_ *http.Request, id uuid.UUID) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return "https://fournisseur.example/auth?source=" + id.String(), nil
}

func (f *fakeAuth) Callback(*http.Request) (uuid.UUID, error) { return f.callback, f.err }

func sourcesMux(store *srcStore, auth *fakeAuth) http.Handler {
	svc := sources.New(store, func() time.Time { return now }, func() uuid.UUID { return newID })
	h := NewSources(svc, auth, time.Second, slog.New(slog.DiscardHandler))
	m := http.NewServeMux()
	m.HandleFunc("GET /api/admin/sources", h.List)
	m.HandleFunc("POST /api/admin/sources", h.Declare)
	m.HandleFunc("POST /api/admin/sources/{id}/enable", h.Enable)
	m.HandleFunc("POST /api/admin/sources/{id}/disable", h.Disable)
	m.HandleFunc("GET /api/admin/sources/{id}/oauth/start", h.StartOAuth)
	m.HandleFunc("GET /api/admin/sources/oauth/callback", h.OAuthCallback)
	return m
}

type srcResponse struct {
	code   int
	raw    string
	source SourceJSON
	list   []SourceJSON
	err    string
}

func callSources(t *testing.T, h http.Handler, method, path, body string) srcResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body)))
	res := srcResponse{code: rec.Code, raw: rec.Body.String()}
	var b struct {
		SourceJSON
		Sources []SourceJSON                   `json:"sources"`
		Error   struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("%s %s : corps non JSON %q", method, path, res.raw)
	}
	if b.Error.Code != "" && b.Error.Message == "" {
		t.Fatalf("%s %s : erreur sans message %q", method, path, res.raw)
	}
	res.source, res.list, res.err = b.SourceJSON, b.Sources, b.Error.Code
	return res
}

// Déclarer : 201, UUIDv7 injecté, active, non connectée, libellé normalisé.
func TestDeclareSource(t *testing.T) {
	store := &srcStore{}
	h := sourcesMux(store, &fakeAuth{})
	res := callSources(t, h, "POST", "/api/admin/sources",
		`{"client_id":"`+personalID.String()+`","kind":"google_calendar","label":"  Agenda perso "}`)
	s := res.source
	if res.code != http.StatusCreated || s.ID != newID || s.ClientID != personalID || s.Kind != "google_calendar" ||
		s.Label != "Agenda perso" || !s.Enabled || s.Connected || s.ConnectedAt != nil || !s.CreatedAt.Equal(now) {
		t.Fatalf("= %d %s", res.code, res.raw)
	}
	for _, field := range []string{`"connected_at":null`, `"connected":false`, `"enabled":true`} {
		if !strings.Contains(res.raw, field) {
			t.Errorf("%s absent de %s", field, res.raw)
		}
	}
	list := callSources(t, h, "GET", "/api/admin/sources", "")
	if list.code != http.StatusOK || len(list.list) != 1 || list.list[0] != s {
		t.Fatalf("liste = %d %s", list.code, list.raw)
	}
}

// Les erreurs de la déclaration (matrice) : rien n'est stocké.
func TestDeclareSourceErrors(t *testing.T) {
	body := func(client, kind, label string) string {
		return `{"client_id":"` + client + `","kind":"` + kind + `","label":"` + label + `"}`
	}
	for _, tc := range []struct {
		name, body string
		code       int
		err        string
	}{
		{"kind inconnu", body(personalID.String(), "outlook", "Agenda"), 400, "source_invalid"},
		{"label vide", body(personalID.String(), "google_calendar", "  "), 400, "source_invalid"},
		{"label de 101 caractères", body(personalID.String(), "google_calendar", strings.Repeat("a", 101)), 400, "source_invalid"},
		{"client inconnu", body(uuid.NewV7().String(), "google_calendar", "Agenda"), 404, "client_not_found"},
		{"client retiré", body(retiredID.String(), "google_calendar", "Agenda"), 409, "client_retired"},
		{"JSON invalide", `{"client_id":`, 400, "invalid_body"},
		{"champ inconnu", `{"client_id":"` + personalID.String() + `","kind":"google_calendar","label":"A","x":1}`, 400, "invalid_body"},
		{"client_id illisible", body("pas-un-uuid", "google_calendar", "Agenda"), 400, "invalid_body"},
		{"corps trop long", body(personalID.String(), "google_calendar", strings.Repeat("a", MaxBody)), 400, "invalid_body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &srcStore{}
			res := callSources(t, sourcesMux(store, &fakeAuth{}), "POST", "/api/admin/sources", tc.body)
			if res.code != tc.code || res.err != tc.err || len(store.list) != 0 {
				t.Fatalf("= %d %s, %d %s attendu ; stockage %+v", res.code, res.raw, tc.code, tc.err, store.list)
			}
		})
	}
}

// Désactiver puis réactiver : 200 et la source ; inconnue ou id illisible :
// 404 source_not_found.
func TestEnableDisableSource(t *testing.T) {
	connected := t0
	store := &srcStore{list: []sources.Source{{ID: newID, ClientID: personalID, Kind: sources.KindGoogleCalendar,
		Label: "Agenda", Enabled: true, CreatedAt: t0, ConnectedAt: &connected}}}
	h := sourcesMux(store, &fakeAuth{})
	off := callSources(t, h, "POST", "/api/admin/sources/"+newID.String()+"/disable", "")
	if off.code != 200 || off.source.Enabled || !off.source.Connected || off.source.ConnectedAt == nil {
		t.Fatalf("désactiver = %d %s", off.code, off.raw)
	}
	on := callSources(t, h, "POST", "/api/admin/sources/"+newID.String()+"/enable", "")
	if on.code != 200 || !on.source.Enabled || !on.source.Connected {
		t.Fatalf("réactiver = %d %s", on.code, on.raw)
	}
	for _, path := range []string{"/api/admin/sources/" + activeID.String() + "/enable", "/api/admin/sources/abc/disable"} {
		if res := callSources(t, h, "POST", path, ""); res.code != 404 || res.err != "source_not_found" {
			t.Errorf("%s = %d %s", path, res.code, res.raw)
		}
	}
}

// Lancement : 302 non mis en cache vers l'URL de la connexion ; source
// inconnue ou id illisible : 404 source_not_found.
func TestStartSourceOAuth(t *testing.T) {
	h := sourcesMux(&srcStore{}, &fakeAuth{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/admin/sources/"+newID.String()+"/oauth/start", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://fournisseur.example/auth?source="+newID.String() ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("= %d %v", rec.Code, rec.Header())
	}
	res := callSources(t, sourcesMux(&srcStore{}, &fakeAuth{err: sources.ErrNotFound}), "GET",
		"/api/admin/sources/"+newID.String()+"/oauth/start", "")
	if res.code != 404 || res.err != "source_not_found" {
		t.Errorf("source inconnue = %d %s", res.code, res.raw)
	}
	if res := callSources(t, h, "GET", "/api/admin/sources/abc/oauth/start", ""); res.code != 404 || res.err != "source_not_found" {
		t.Errorf("id illisible = %d %s", res.code, res.raw)
	}
}

// Retour : 200 et la source relue ; une erreur typée de la connexion est
// répondue telle quelle ; une panne donne 503 sans détail.
func TestSourceOAuthCallback(t *testing.T) {
	connected := now
	store := &srcStore{list: []sources.Source{{ID: newID, ClientID: personalID, Kind: sources.KindGoogleCalendar,
		Label: "Agenda", Enabled: true, CreatedAt: t0, ConnectedAt: &connected}}}
	res := callSources(t, sourcesMux(store, &fakeAuth{callback: newID}), "GET", "/api/admin/sources/oauth/callback?state=x&code=y", "")
	if res.code != 200 || res.source.ID != newID || !res.source.Connected || !res.source.ConnectedAt.Equal(now) {
		t.Fatalf("= %d %s", res.code, res.raw)
	}
	typed := httpx.BadRequest("source_oauth_expired", "expirée")
	res = callSources(t, sourcesMux(store, &fakeAuth{err: errors.Join(typed, errors.New("détail"))}), "GET",
		"/api/admin/sources/oauth/callback", "")
	if res.code != 400 || res.err != "source_oauth_expired" {
		t.Errorf("erreur typée = %d %s", res.code, res.raw)
	}
	res = callSources(t, sourcesMux(store, &fakeAuth{err: errors.New("pg : connexion refusée")}), "GET",
		"/api/admin/sources/oauth/callback", "")
	if res.code != 503 || res.err != "database_unavailable" || strings.Contains(res.raw, "pg") {
		t.Errorf("panne = %d %s", res.code, res.raw)
	}
}

// Une panne du stockage donne 503 database_unavailable sur chaque route.
func TestSourcesDatabaseDown(t *testing.T) {
	h := sourcesMux(&srcStore{err: errors.New("pg : connexion refusée")}, &fakeAuth{})
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/api/admin/sources", ""},
		{"POST", "/api/admin/sources", `{"client_id":"` + personalID.String() + `","kind":"google_calendar","label":"A"}`},
		{"POST", "/api/admin/sources/" + newID.String() + "/disable", ""},
	} {
		if res := callSources(t, h, tc.method, tc.path, tc.body); res.code != 503 || res.err != "database_unavailable" {
			t.Errorf("%s %s = %d %s", tc.method, tc.path, res.code, res.raw)
		}
	}
}
