package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Lordkode/zoltar/internal/noyau/internal/clients"
)

// memStore est un stockage en mémoire (règles d'ordre et d'unicité de la
// base) : les tests passent par le vrai domaine, sans Postgres.
type memStore struct {
	clients []clients.Client
	err     error // panne simulée
}

func (m *memStore) List(context.Context) ([]clients.Client, error) {
	if m.err != nil {
		return nil, m.err
	}
	out := slices.Clone(m.clients)
	slices.SortStableFunc(out, func(a, b clients.Client) int {
		if (a.Kind == clients.KindPersonal) != (b.Kind == clients.KindPersonal) {
			if a.Kind == clients.KindPersonal {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out, nil
}

func (m *memStore) Insert(_ context.Context, c clients.Client) error {
	if m.err != nil {
		return m.err
	}
	for _, o := range m.clients {
		if strings.EqualFold(o.Name, c.Name) {
			return clients.ErrNameTaken
		}
	}
	m.clients = append(m.clients, c)
	return nil
}

func (m *memStore) Update(_ context.Context, id uuid.UUID, change func(clients.Client) (clients.Client, error)) (clients.Client, error) {
	if m.err != nil {
		return clients.Client{}, m.err
	}
	for i, c := range m.clients {
		if c.ID == id {
			next, err := change(c)
			if err != nil {
				return clients.Client{}, err
			}
			m.clients[i] = next
			return next, nil
		}
	}
	return clients.Client{}, clients.ErrNotFound
}

var (
	personalID = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	retiredID  = uuid.MustParse("01938a2b-0000-7000-8000-000000000002")
	activeID   = uuid.MustParse("01938a2b-0000-7000-8000-000000000003")
	newID      = uuid.MustParse("01938a2b-0000-7000-8000-000000000004")
	t0         = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	now        = time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC)
)

// fixture : le perso, un client actif et un client retiré, noms fictifs.
func fixture() *memStore {
	retiredAt := t0
	return &memStore{clients: []clients.Client{
		{ID: personalID, Kind: clients.KindPersonal, Name: "Perso", CreatedAt: t0},
		{ID: activeID, Kind: clients.KindClient, Name: "Client Actif", CreatedAt: t0},
		{ID: retiredID, Kind: clients.KindClient, Name: "Ancien Client", CreatedAt: t0, RetiredAt: &retiredAt},
	}}
}

// mux monte les handlers comme httpapi (mêmes motifs, {id} compris).
func mux(store *memStore) http.Handler { return muxAt(store, now) }

// muxAt est mux avec l'horloge arrêtée à at.
func muxAt(store *memStore, at time.Time) http.Handler {
	h := New(clients.New(store, func() time.Time { return at }, func() uuid.UUID { return newID }),
		slog.New(slog.DiscardHandler))
	m := http.NewServeMux()
	m.HandleFunc("GET /api/admin/clients", h.List)
	m.HandleFunc("POST /api/admin/clients", h.Declare)
	m.HandleFunc("POST /api/admin/clients/{id}/retire", h.Retire)
	m.HandleFunc("POST /api/admin/clients/{id}/reactivate", h.Reactivate)
	return m
}

type response struct {
	code   int
	raw    string
	client ClientJSON
	list   []ClientJSON
	err    string
}

func call(t *testing.T, h http.Handler, method, path, body string) response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body)))
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("%s %s : Content-Type %q", method, path, ct)
	}
	res := response{code: rec.Code, raw: rec.Body.String()}
	var b struct {
		ClientJSON
		Clients []ClientJSON `json:"clients"`
		Error   struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("%s %s : corps non JSON %q", method, path, res.raw)
	}
	if b.Error.Code != "" && b.Error.Message == "" {
		t.Fatalf("%s %s : erreur sans message %q", method, path, res.raw)
	}
	res.client, res.list, res.err = b.ClientJSON, b.Clients, b.Error.Code
	return res
}

func TestList(t *testing.T) {
	res := call(t, mux(fixture()), "GET", "/api/admin/clients", "")
	if res.code != http.StatusOK || len(res.list) != 3 {
		t.Fatalf("= %d %s", res.code, res.raw)
	}
	var personal int
	for _, c := range res.list {
		if c.Kind == "personal" {
			personal++
		}
	}
	if res.list[0].ID != personalID || personal != 1 {
		t.Fatalf("perso absent, pas en tête ou en double : %s", res.raw)
	}
	if res.list[1].Name != "Ancien Client" || res.list[1].RetiredAt == nil || res.list[2].RetiredAt != nil {
		t.Fatalf("ordre ou retired_at inattendus : %s", res.raw)
	}
	// Forme JSON : snake_case, RFC 3339 UTC, retired_at à null pour un actif.
	for _, want := range []string{
		`"id":"00000000-0000-7000-8000-000000000001","kind":"personal","name":"Perso","created_at":"2026-12-01T09:00:00Z","retired_at":null`,
		`"retired_at":"2026-12-01T09:00:00Z"`,
	} {
		if !strings.Contains(res.raw, want) {
			t.Errorf("%q absent de %s", want, res.raw)
		}
	}
}

// Matrice de la story 1.5, côté adaptateur : une ligne par cas. 401 et 403
// sont tenus par la chaîne /api (testés dans httpapi).
func TestCommands(t *testing.T) {
	long := strings.Repeat("a", 101)
	tests := []struct {
		name, method, path, body string
		want                     int
		wantErr                  string
		created                  bool // un client a été ajouté
	}{
		{"déclarer", "POST", "/api/admin/clients", `{"name":"  Client A "}`, http.StatusCreated, "", true},
		{"nom vide", "POST", "/api/admin/clients", `{"name":"   "}`, http.StatusBadRequest, "client_name_invalid", false},
		{"champ absent", "POST", "/api/admin/clients", `{}`, http.StatusBadRequest, "client_name_invalid", false},
		{"nom null", "POST", "/api/admin/clients", `{"name":null}`, http.StatusBadRequest, "client_name_invalid", false},
		{"nom trop long", "POST", "/api/admin/clients", `{"name":"` + long + `"}`, http.StatusBadRequest, "client_name_invalid", false},
		{"nom avec contrôle", "POST", "/api/admin/clients", `{"name":"Client\nA"}`, http.StatusBadRequest, "client_name_invalid", false},
		{"JSON invalide", "POST", "/api/admin/clients", `{"name":`, http.StatusBadRequest, "invalid_body", false},
		{"corps vide", "POST", "/api/admin/clients", ``, http.StatusBadRequest, "invalid_body", false},
		{"champ inconnu", "POST", "/api/admin/clients", `{"name":"Client A","kind":"personal"}`, http.StatusBadRequest, "invalid_body", false},
		{"nom non textuel", "POST", "/api/admin/clients", `{"name":42}`, http.StatusBadRequest, "invalid_body", false},
		{"données en trop", "POST", "/api/admin/clients", `{"name":"Client A"}{}`, http.StatusBadRequest, "invalid_body", false},
		{"plus de 4 Kio", "POST", "/api/admin/clients", `{"name":"Client A","x":"` + strings.Repeat("x", MaxBody) + `"}`, http.StatusBadRequest, "invalid_body", false},
		{"plus de 4 Kio d'espaces", "POST", "/api/admin/clients", `{"name":"Client A"}` + strings.Repeat(" ", MaxBody), http.StatusBadRequest, "invalid_body", false},
		{"nom en double", "POST", "/api/admin/clients", `{"name":"client actif"}`, http.StatusConflict, "client_name_taken", false},
		{"nom d'un retiré", "POST", "/api/admin/clients", `{"name":"ANCIEN CLIENT"}`, http.StatusConflict, "client_name_taken", false},
		{"nom du perso", "POST", "/api/admin/clients", `{"name":"perso"}`, http.StatusConflict, "client_name_taken", false},
		{"retirer le perso", "POST", "/api/admin/clients/" + personalID.String() + "/retire", "", http.StatusConflict, "personal_context_immutable", false},
		{"réactiver le perso", "POST", "/api/admin/clients/" + personalID.String() + "/reactivate", "", http.StatusConflict, "personal_context_immutable", false},
		{"retirer un inconnu", "POST", "/api/admin/clients/" + newID.String() + "/retire", "", http.StatusNotFound, "client_not_found", false},
		{"réactiver un inconnu", "POST", "/api/admin/clients/" + newID.String() + "/reactivate", "", http.StatusNotFound, "client_not_found", false},
		{"identifiant mal formé", "POST", "/api/admin/clients/pas-un-uuid/retire", "", http.StatusNotFound, "client_not_found", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := fixture()
			res := call(t, mux(store), tt.method, tt.path, tt.body)
			if res.code != tt.want || res.err != tt.wantErr {
				t.Fatalf("= %d %s ; %d %q attendu", res.code, res.raw, tt.want, tt.wantErr)
			}
			if got := len(store.clients) == 4; got != tt.created {
				t.Fatalf("client créé : %v, %v attendu", got, tt.created)
			}
			if store.clients[0].RetiredAt != nil {
				t.Fatal("le perso a changé")
			}
		})
	}
}

func TestDeclare(t *testing.T) {
	store := fixture()
	h := mux(store)
	res := call(t, h, "POST", "/api/admin/clients", `{"name":"  Client A "}`)
	c := res.client
	if res.code != http.StatusCreated || c.ID != newID || c.Kind != "client" || c.Name != "Client A" ||
		!c.CreatedAt.Equal(now) || c.RetiredAt != nil || !strings.Contains(res.raw, `"retired_at":null`) {
		t.Fatalf("= %d %s", res.code, res.raw)
	}
	list := call(t, h, "GET", "/api/admin/clients", "").list
	if !slices.ContainsFunc(list, func(c ClientJSON) bool { return c.ID == newID && c.Name == "Client A" }) {
		t.Fatalf("client déclaré absent de la liste : %v", list)
	}
}

func TestRetireReactivate(t *testing.T) {
	store := fixture()
	h := mux(store)
	retire := "/api/admin/clients/" + activeID.String() + "/retire"
	reactivate := "/api/admin/clients/" + activeID.String() + "/reactivate"

	res := call(t, h, "POST", retire, "")
	if res.code != http.StatusOK || res.client.ID != activeID || res.client.RetiredAt == nil || !res.client.RetiredAt.Equal(now) {
		t.Fatalf("retrait = %d %s", res.code, res.raw)
	}
	// Toujours listé, avec son retired_at.
	list := call(t, h, "GET", "/api/admin/clients", "").list
	if !slices.ContainsFunc(list, func(c ClientJSON) bool { return c.ID == activeID && c.RetiredAt != nil }) {
		t.Fatalf("client retiré absent de la liste : %v", list)
	}
	// Idempotent : retired_at garde sa première valeur.
	later := muxAt(store, now.Add(time.Hour)) // même stockage, une heure plus tard
	if res = call(t, later, "POST", retire, ""); res.code != http.StatusOK || !res.client.RetiredAt.Equal(now) {
		t.Fatalf("second retrait = %d %s", res.code, res.raw)
	}
	if res = call(t, h, "POST", reactivate, ""); res.code != http.StatusOK || res.client.RetiredAt != nil {
		t.Fatalf("réactivation = %d %s", res.code, res.raw)
	}
	if res = call(t, h, "POST", reactivate, ""); res.code != http.StatusOK || res.client.RetiredAt != nil {
		t.Fatalf("seconde réactivation = %d %s", res.code, res.raw)
	}
}

// Panne de la base : 503 database_unavailable, détail dans le journal seulement.
func TestDatabaseError(t *testing.T) {
	var logs strings.Builder
	store := &memStore{err: errors.New("pg : connexion refusée")}
	h := New(clients.New(store, func() time.Time { return now }, func() uuid.UUID { return newID }),
		slog.New(slog.NewTextHandler(&logs, nil)))
	m := http.NewServeMux()
	m.HandleFunc("GET /api/admin/clients", h.List)
	m.HandleFunc("POST /api/admin/clients", h.Declare)
	m.HandleFunc("POST /api/admin/clients/{id}/retire", h.Retire)
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/admin/clients", ""},
		{"POST", "/api/admin/clients", `{"name":"Client A"}`},
		{"POST", "/api/admin/clients/" + activeID.String() + "/retire", ""},
	} {
		res := call(t, m, c.method, c.path, c.body)
		if res.code != http.StatusServiceUnavailable || res.err != "database_unavailable" || strings.Contains(res.raw, "pg :") {
			t.Errorf("%s %s = %d %s", c.method, c.path, res.code, res.raw)
		}
	}
	if !strings.Contains(logs.String(), "pg : connexion refusée") {
		t.Fatalf("détail absent du journal : %q", logs.String())
	}
}
