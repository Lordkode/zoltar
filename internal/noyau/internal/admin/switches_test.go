package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Lordkode/zoltar/internal/noyau/internal/switches"
)

// memSwitches est un stockage en mémoire des interrupteurs et des flags.
type memSwitches struct {
	mu   sync.Mutex
	rows map[switches.Kind]map[string]switches.Row
	err  error
}

func (m *memSwitches) Read(_ context.Context, kind switches.Kind) (map[string]switches.Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return nil, m.err
	}
	return maps.Clone(m.rows[kind]), nil
}

func (m *memSwitches) Set(_ context.Context, kind switches.Kind, name string, enabled bool, at time.Time) (switches.Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return switches.Row{}, m.err
	}
	if r, ok := m.rows[kind][name]; ok && r.Enabled == enabled {
		return r, nil
	}
	m.rows[kind][name] = switches.Row{Enabled: enabled, UpdatedAt: at}
	return m.rows[kind][name], nil
}

// switchesFixture : comme la migration 0004, la brique cockpit allumée et le
// flag cockpit_preview désactivé ; le flag source_x est déclaré sans ligne.
func switchesFixture() *memSwitches {
	return &memSwitches{rows: map[switches.Kind]map[string]switches.Row{
		switches.KindModule: {"cockpit": {Enabled: true, UpdatedAt: t0}},
		switches.KindFlag:   {"cockpit_preview": {Enabled: false, UpdatedAt: t0}},
	}}
}

// switchesMux monte les handlers comme httpapi, avec l'horloge arrêtée à now.
func switchesMux(t *testing.T, store *memSwitches, log *slog.Logger) http.Handler {
	t.Helper()
	svc, err := switches.New(store, []string{"cockpit"},
		[]switches.Flag{{Name: "cockpit_preview", Owner: "cockpit"}, {Name: "source_x", Owner: "noyau"}},
		func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	h := NewSwitches(svc, log)
	m := http.NewServeMux()
	m.HandleFunc("GET /api/admin/modules", h.ListModules)
	m.HandleFunc("POST /api/admin/modules/{module}/enable", h.EnableModule)
	m.HandleFunc("POST /api/admin/modules/{module}/disable", h.DisableModule)
	m.HandleFunc("GET /api/admin/flags", h.ListFlags)
	m.HandleFunc("POST /api/admin/flags/{name}/enable", h.EnableFlag)
	m.HandleFunc("POST /api/admin/flags/{name}/disable", h.DisableFlag)
	m.HandleFunc("GET /api/flags", h.FrontFlags)
	return m
}

type switchesResponse struct {
	code int
	raw  string
	err  string
	body map[string]any
}

func callSwitches(t *testing.T, h http.Handler, method, path string) switchesResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("%s %s : Content-Type %q", method, path, ct)
	}
	res := switchesResponse{code: rec.Code, raw: rec.Body.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.body); err != nil {
		t.Fatalf("%s %s : corps non JSON %q", method, path, res.raw)
	}
	if e, ok := res.body["error"].(map[string]any); ok {
		res.err, _ = e["code"].(string)
		if msg, _ := e["message"].(string); msg == "" {
			t.Fatalf("%s %s : erreur sans message %q", method, path, res.raw)
		}
	}
	return res
}

// Matrice de la story 1.6, côté adaptateur : une ligne par cas. 401 et 403
// sont tenus par la chaîne /api, 503 module_disabled et 404 feature_disabled
// par httpapi et noyau.RequireFlag (testés là-bas).
func TestSwitchesMatrix(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
		wantErr            string
		wantBody           string // extrait attendu du corps
	}{
		{"liste des briques", "GET", "/api/admin/modules", http.StatusOK, "",
			`{"modules":[{"name":"cockpit","enabled":true,"updated_at":"2026-12-01T09:00:00Z"}]}`},
		{"éteindre", "POST", "/api/admin/modules/cockpit/disable", http.StatusOK, "",
			`{"name":"cockpit","enabled":false,"updated_at":"2026-12-05T10:30:00Z"}`},
		{"allumer une brique allumée", "POST", "/api/admin/modules/cockpit/enable", http.StatusOK, "",
			`{"name":"cockpit","enabled":true,"updated_at":"2026-12-01T09:00:00Z"}`},
		{"brique inconnue", "POST", "/api/admin/modules/finance/disable", http.StatusNotFound, "module_not_found", ""},
		{"brique inconnue, allumer", "POST", "/api/admin/modules/finance/enable", http.StatusNotFound, "module_not_found", ""},
		{"liste des flags", "GET", "/api/admin/flags", http.StatusOK, "",
			`{"flags":[{"name":"cockpit_preview","owner":"cockpit","enabled":false,"updated_at":"2026-12-01T09:00:00Z"},` +
				`{"name":"source_x","owner":"noyau","enabled":false,"updated_at":null}]}`},
		{"activer un flag", "POST", "/api/admin/flags/cockpit_preview/enable", http.StatusOK, "",
			`{"name":"cockpit_preview","owner":"cockpit","enabled":true,"updated_at":"2026-12-05T10:30:00Z"}`},
		{"désactiver un flag désactivé", "POST", "/api/admin/flags/cockpit_preview/disable", http.StatusOK, "",
			`{"name":"cockpit_preview","owner":"cockpit","enabled":false,"updated_at":"2026-12-01T09:00:00Z"}`},
		{"activer un flag sans ligne", "POST", "/api/admin/flags/source_x/enable", http.StatusOK, "",
			`{"name":"source_x","owner":"noyau","enabled":true,"updated_at":"2026-12-05T10:30:00Z"}`},
		{"flag inconnu", "POST", "/api/admin/flags/inconnu/enable", http.StatusNotFound, "flag_not_found", ""},
		{"flag inconnu, désactiver", "POST", "/api/admin/flags/inconnu/disable", http.StatusNotFound, "flag_not_found", ""},
		{"une brique n'est pas un flag", "POST", "/api/admin/flags/cockpit/enable", http.StatusNotFound, "flag_not_found", ""},
		{"flags pour le front", "GET", "/api/flags", http.StatusOK, "",
			`{"flags":{"cockpit_preview":false,"source_x":false}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := switchesFixture()
			res := callSwitches(t, switchesMux(t, store, slog.New(slog.DiscardHandler)), tt.method, tt.path)
			if res.code != tt.want || res.err != tt.wantErr || !strings.Contains(res.raw, tt.wantBody) {
				t.Fatalf("= %d %s ; %d %q %s attendu", res.code, res.raw, tt.want, tt.wantErr, tt.wantBody)
			}
			if tt.wantErr != "" && (len(store.rows[switches.KindModule]) != 1 || len(store.rows[switches.KindFlag]) != 1) {
				t.Fatalf("base modifiée par un refus : %v", store.rows)
			}
		})
	}
}

// Un basculement est vu tout de suite par le processus qui le fait.
func TestToggleVisibleAtOnce(t *testing.T) {
	h := switchesMux(t, switchesFixture(), slog.New(slog.DiscardHandler))
	if res := callSwitches(t, h, "GET", "/api/flags"); !strings.Contains(res.raw, `"cockpit_preview":false`) {
		t.Fatalf("avant = %s", res.raw)
	}
	callSwitches(t, h, "POST", "/api/admin/flags/cockpit_preview/enable")
	if res := callSwitches(t, h, "GET", "/api/flags"); !strings.Contains(res.raw, `"cockpit_preview":true`) {
		t.Fatalf("après activation = %s", res.raw)
	}
	callSwitches(t, h, "POST", "/api/admin/modules/cockpit/disable")
	if res := callSwitches(t, h, "GET", "/api/admin/modules"); !strings.Contains(res.raw, `"enabled":false`) {
		t.Fatalf("après extinction = %s", res.raw)
	}
}

// Panne de la base : 503 database_unavailable, détail dans le journal seulement.
func TestSwitchesDatabaseError(t *testing.T) {
	var logs strings.Builder
	store := switchesFixture()
	store.err = errors.New("pg : connexion refusée")
	h := switchesMux(t, store, slog.New(slog.NewTextHandler(&logs, nil)))
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/admin/modules"},
		{"POST", "/api/admin/modules/cockpit/disable"},
		{"GET", "/api/admin/flags"},
		{"POST", "/api/admin/flags/cockpit_preview/enable"},
		{"GET", "/api/flags"},
	} {
		res := callSwitches(t, h, c.method, c.path)
		if res.code != http.StatusServiceUnavailable || res.err != "database_unavailable" || strings.Contains(res.raw, "pg :") {
			t.Errorf("%s %s = %d %s", c.method, c.path, res.code, res.raw)
		}
	}
	if !strings.Contains(logs.String(), "pg : connexion refusée") {
		t.Fatalf("détail absent du journal : %q", logs.String())
	}
}
