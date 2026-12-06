//go:build integration

// Tests d'intégration de l'adaptateur des sources (story 2.1) : vraie base
// migrée (pgtest), clients et libellés fictifs uniquement.
package sourcesdb_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/noyau/internal/sources"
	"github.com/Lordkode/zoltar/internal/noyau/internal/sourcesdb"
	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

var (
	personalID = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	t0         = time.Date(2026, 12, 6, 9, 0, 0, 123456000, time.UTC)
)

func setup(t *testing.T) (*pgxpool.Pool, *sourcesdb.Store) {
	t.Helper()
	pool := pgtest.New(t)
	return pool, sourcesdb.New(pool)
}

func newSource(clientID uuid.UUID, label string) sources.Source {
	return sources.Source{ID: uuid.NewV7(), ClientID: clientID, Kind: sources.KindGoogleCalendar, Label: label,
		Enabled: true, CreatedAt: t0}
}

// insertClient pose un client fictif, retiré si retired.
func insertClient(t *testing.T, pool *pgxpool.Pool, name string, retired bool) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	var at *time.Time
	if retired {
		at = &t0
	}
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO noyau.clients (id, kind, name, created_at, retired_at) VALUES ($1, 'client', $2, $3, $4)`,
		id.String(), name, t0, at); err != nil {
		t.Fatal(err)
	}
	return id
}

// Déclarée puis relue : mêmes champs, jamais connectée ; la liste suit la
// date de création.
func TestInsertGetList(t *testing.T) {
	pool, store := setup(t)
	client := insertClient(t, pool, "Client fictif", false)
	a := newSource(personalID, "Agenda perso")
	b := newSource(client, "Agenda client")
	b.CreatedAt = t0.Add(time.Minute)
	for _, s := range []sources.Source{b, a} {
		if err := store.Insert(t.Context(), s); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.Get(t.Context(), a.ID)
	if err != nil || got != a {
		t.Fatalf("Get = %+v, %v ; %+v attendu", got, err, a)
	}
	list, err := store.List(t.Context())
	if err != nil || len(list) != 2 || list[0] != a || list[1] != b {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if _, err := store.Get(t.Context(), uuid.NewV7()); !errors.Is(err, sources.ErrNotFound) {
		t.Fatalf("source inconnue : %v", err)
	}
}

// Client inconnu ou retiré : rien n'est inséré.
func TestInsertChecksClient(t *testing.T) {
	pool, store := setup(t)
	retired := insertClient(t, pool, "Client retiré", true)
	if err := store.Insert(t.Context(), newSource(uuid.NewV7(), "Agenda")); !errors.Is(err, sources.ErrClientNotFound) {
		t.Errorf("client inconnu : %v", err)
	}
	if err := store.Insert(t.Context(), newSource(retired, "Agenda")); !errors.Is(err, sources.ErrClientRetired) {
		t.Errorf("client retiré : %v", err)
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM noyau.sources`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d sources, aucune attendue (%v)", n, err)
	}
}

// Désactiver puis réactiver ne touche pas au jeton ; connected_at est relu.
func TestSetEnabledKeepsToken(t *testing.T) {
	pool, store := setup(t)
	s := newSource(personalID, "Agenda perso")
	if err := store.Insert(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	connected := t0.Add(time.Hour)
	if _, err := pool.Exec(t.Context(),
		`INSERT INTO noyau.source_tokens (source_id, ciphertext, connected_at) VALUES ($1, '\x0102', $2)`,
		s.ID.String(), connected); err != nil {
		t.Fatal(err)
	}
	off, err := store.SetEnabled(t.Context(), s.ID, false)
	if err != nil || off.Enabled || off.ConnectedAt == nil || !off.ConnectedAt.Equal(connected) {
		t.Fatalf("désactivée : %+v, %v", off, err)
	}
	on, err := store.SetEnabled(t.Context(), s.ID, true)
	if err != nil || !on.Enabled || !on.Connected() {
		t.Fatalf("réactivée : %+v, %v", on, err)
	}
	var ct []byte
	if err := pool.QueryRow(t.Context(), `SELECT ciphertext FROM noyau.source_tokens WHERE source_id = $1`,
		s.ID.String()).Scan(&ct); err != nil || string(ct) != "\x01\x02" {
		t.Fatalf("jeton modifié : %x, %v", ct, err)
	}
	if _, err := store.SetEnabled(t.Context(), uuid.NewV7(), true); !errors.Is(err, sources.ErrNotFound) {
		t.Fatalf("source inconnue : %v", err)
	}
}
