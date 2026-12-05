//go:build integration

// Tests d'intégration du paquet public des clients (story 1.5) : vraie base
// migrée (pgtest), horloge et identifiants injectés, noms fictifs.
package noyau_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

// Le contexte perso de la migration porte l'identifiant de la constante Go.
func TestPersonalClientID(t *testing.T) {
	c := noyau.NewClients(pgtest.New(t), time.Now, uuid.NewV7, slog.New(slog.DiscardHandler))
	list, err := c.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != noyau.PersonalClientID() || list[0].Kind != noyau.ClientKindPersonal ||
		list[0].Name != "Perso" || list[0].Retired() {
		t.Fatalf("clients sur base neuve = %+v", list)
	}
}

// Un client déclaré puis retiré par les handlers reste exposé par le paquet
// public, avec son retired_at.
func TestRetiredClientListed(t *testing.T) {
	clk := &clock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	c := noyau.NewClients(pgtest.New(t), clk.Now, uuid.NewV7, slog.New(slog.DiscardHandler))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/admin/clients", c.DeclareClient)
	mux.HandleFunc("GET /api/admin/clients", c.ListClients)
	mux.HandleFunc("POST /api/admin/clients/{id}/retire", c.RetireClient)
	mux.HandleFunc("POST /api/admin/clients/{id}/reactivate", c.ReactivateClient)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "POST", "/api/admin/clients",
		strings.NewReader(`{"name":"Client Fictif"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("déclaration = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if v := created.ID[6] >> 4; v != 7 {
		t.Fatalf("identifiant %v en version %d, UUIDv7 attendu", created.ID, v)
	}

	clk.advance(time.Hour)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "POST",
		"/api/admin/clients/"+created.ID.String()+"/retire", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("retrait = %d %s", rec.Code, rec.Body.String())
	}

	list, err := c.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != noyau.PersonalClientID() {
		t.Fatalf("liste = %+v", list)
	}
	got := list[1]
	want := time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC)
	if got.ID != created.ID || got.Name != "Client Fictif" || got.Kind != noyau.ClientKindClient ||
		!got.Retired() || !got.RetiredAt.Equal(want) {
		t.Fatalf("client retiré = %+v, retired_at %v attendu", got, want)
	}

	// La liste HTTP expose aussi le client retiré.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/admin/clients", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"retired_at":"2026-12-05T11:00:00Z"`) {
		t.Fatalf("liste HTTP = %d %s", rec.Code, rec.Body.String())
	}

	// Réactivation : 200, retired_at à null, et le paquet public le voit actif.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "POST",
		"/api/admin/clients/"+created.ID.String()+"/reactivate", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"retired_at":null`) {
		t.Fatalf("réactivation = %d %s", rec.Code, rec.Body.String())
	}
	if list, err = c.List(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[1].ID != created.ID || list[1].Retired() {
		t.Fatalf("après réactivation = %+v, client actif attendu", list)
	}
}
