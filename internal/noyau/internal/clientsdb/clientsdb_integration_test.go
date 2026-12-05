//go:build integration

// Tests d'intégration de l'adaptateur des clients (story 1.5) : vraie base
// migrée (pgtest), noms fictifs uniquement.
package clientsdb_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/noyau/internal/clients"
	"github.com/Lordkode/zoltar/internal/noyau/internal/clientsdb"
	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

var personalID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

var t0 = time.Date(2026, 12, 5, 10, 0, 0, 123456000, time.UTC)

func setup(t *testing.T) (*pgxpool.Pool, *clientsdb.Store) {
	t.Helper()
	pool := pgtest.New(t)
	return pool, clientsdb.New(pool)
}

func newClient(name string) clients.Client {
	return clients.Client{ID: uuid.NewV7(), Kind: clients.KindClient, Name: name, CreatedAt: t0}
}

func names(list []clients.Client) []string {
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.Name
	}
	return out
}

// La migration crée le contexte perso, seul de son kind, avec l'identifiant fixe.
func TestPersonalContextMigrated(t *testing.T) {
	_, store := setup(t)
	list, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("%d clients sur base neuve, 1 attendu : %+v", len(list), list)
	}
	p := list[0]
	if p.ID != personalID || p.Kind != clients.KindPersonal || p.Name != "Perso" || p.RetiredAt != nil || p.CreatedAt.IsZero() {
		t.Fatalf("contexte perso = %+v", p)
	}
}

// Création, puis liste : perso d'abord, puis par nom sans casse, retirés mêlés.
func TestInsertAndListOrder(t *testing.T) {
	_, store := setup(t)
	ctx := t.Context()
	b := newClient("beta")
	for _, c := range []clients.Client{newClient("Gamma"), b, newClient("Alpha"), newClient("ACME fictif")} {
		if err := store.Insert(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Update(ctx, b.ID, func(c clients.Client) (clients.Client, error) { return c.Retire(t0) }); err != nil {
		t.Fatal(err)
	}
	list, err := store.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Perso", "ACME fictif", "Alpha", "beta", "Gamma"}
	if got := names(list); !slices.Equal(got, want) {
		t.Fatalf("ordre %v, %v attendu", got, want)
	}
	got := list[3]
	if got.ID != b.ID || got.Kind != clients.KindClient || !got.CreatedAt.Equal(t0) ||
		got.RetiredAt == nil || !got.RetiredAt.Equal(t0) || got.CreatedAt.Location() != time.UTC {
		t.Fatalf("client relu = %+v", got)
	}
}

// Unicité sans casse, retirés et perso compris.
func TestNameTaken(t *testing.T) {
	_, store := setup(t)
	ctx := t.Context()
	a := newClient("Client A")
	if err := store.Insert(ctx, a); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(ctx, a.ID, func(c clients.Client) (clients.Client, error) { return c.Retire(t0) }); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Client A", "client a", "CLIENT A", "perso", "Perso"} {
		if err := store.Insert(ctx, newClient(name)); !errors.Is(err, clients.ErrNameTaken) {
			t.Errorf("Insert(%q) = %v, ErrNameTaken attendu", name, err)
		}
	}
	list, _ := store.List(ctx)
	if len(list) != 2 {
		t.Fatalf("%d clients, 2 attendus : %v", len(list), names(list))
	}
}

// Deux déclarations simultanées du même nom : une seule passe.
func TestNameTakenConcurrent(t *testing.T) {
	_, store := setup(t)
	const n = 8
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		ok   int
		errs []error
	)
	for range n {
		wg.Go(func() {
			err := store.Insert(context.Background(), newClient("Client concurrent"))
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok++
			} else if !errors.Is(err, clients.ErrNameTaken) {
				errs = append(errs, err)
			}
		})
	}
	wg.Wait()
	if ok != 1 || len(errs) != 0 {
		t.Fatalf("%d créations, erreurs inattendues %v ; 1 création attendue", ok, errs)
	}
}

// Retrait et réactivation : idempotents, retired_at garde sa première valeur.
func TestRetireReactivate(t *testing.T) {
	_, store := setup(t)
	ctx := t.Context()
	a := newClient("Client A")
	if err := store.Insert(ctx, a); err != nil {
		t.Fatal(err)
	}
	retire := func(at time.Time) func(clients.Client) (clients.Client, error) {
		return func(c clients.Client) (clients.Client, error) { return c.Retire(at) }
	}
	c, err := store.Update(ctx, a.ID, retire(t0))
	if err != nil || c.RetiredAt == nil || !c.RetiredAt.Equal(t0) {
		t.Fatalf("retrait = %+v, %v", c, err)
	}
	c, err = store.Update(ctx, a.ID, retire(t0.Add(time.Hour)))
	if err != nil || !c.RetiredAt.Equal(t0) {
		t.Fatalf("second retrait = %+v, %v ; retired_at %v attendu", c, err, t0)
	}
	c, err = store.Update(ctx, a.ID, clients.Client.Reactivate)
	if err != nil || c.RetiredAt != nil {
		t.Fatalf("réactivation = %+v, %v", c, err)
	}
	if c, err = store.Update(ctx, a.ID, clients.Client.Reactivate); err != nil || c.RetiredAt != nil {
		t.Fatalf("seconde réactivation = %+v, %v", c, err)
	}
}

// Perso immuable : la règle du domaine refuse, rien n'est écrit. Inconnu : ErrNotFound.
func TestUpdateErrors(t *testing.T) {
	_, store := setup(t)
	ctx := t.Context()
	if _, err := store.Update(ctx, personalID, func(c clients.Client) (clients.Client, error) { return c.Retire(t0) }); !errors.Is(err, clients.ErrPersonalImmutable) {
		t.Fatalf("retrait du perso = %v", err)
	}
	if _, err := store.Update(ctx, uuid.NewV7(), clients.Client.Reactivate); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("inconnu = %v", err)
	}
	list, _ := store.List(ctx)
	if list[0].RetiredAt != nil {
		t.Fatal("le perso a été retiré")
	}
}

// Les contraintes de la table tiennent même hors du domaine : un second perso,
// un perso retiré et un kind inconnu sont refusés par la base.
func TestSchemaConstraints(t *testing.T) {
	pool, _ := setup(t)
	ctx := t.Context()
	for _, tc := range []struct{ name, sql, constraint string }{
		{"second perso", `INSERT INTO noyau.clients (id, kind, name, created_at)
			VALUES ('` + uuid.NewV7().String() + `', 'personal', 'Second perso', now())`, "clients_single_personal"},
		{"perso retiré", `UPDATE noyau.clients SET retired_at = now() WHERE kind = 'personal'`, "clients_personal_never_retired"},
		{"kind inconnu", `INSERT INTO noyau.clients (id, kind, name, created_at)
			VALUES ('` + uuid.NewV7().String() + `', 'autre', 'Client B', now())`, "clients_kind_check"},
	} {
		_, err := pool.Exec(ctx, tc.sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != tc.constraint {
			t.Errorf("%s : %v, violation de %s attendue", tc.name, err, tc.constraint)
		}
	}
}
