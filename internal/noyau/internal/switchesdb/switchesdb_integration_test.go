//go:build integration

// Tests d'intégration de l'adaptateur des interrupteurs et des flags
// (story 1.6) : vraie base migrée (pgtest).
package switchesdb_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/noyau/internal/switches"
	"github.com/Lordkode/zoltar/internal/noyau/internal/switchesdb"
	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

var t0 = time.Date(2026, 12, 5, 10, 0, 0, 123456000, time.UTC)

func setup(t *testing.T) (*pgxpool.Pool, *switchesdb.Store) {
	t.Helper()
	pool := pgtest.New(t)
	return pool, switchesdb.New(pool)
}

// La migration crée la brique cockpit allumée, et les flags cockpit_preview
// et source_google_calendar (0005) désactivés, seuls de leur table.
func TestMigratedRows(t *testing.T) {
	_, store := setup(t)
	mods, err := store.Read(t.Context(), switches.KindModule)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || !mods["cockpit"].Enabled || mods["cockpit"].UpdatedAt.IsZero() ||
		mods["cockpit"].UpdatedAt.Location() != time.UTC {
		t.Fatalf("briques sur base neuve = %+v", mods)
	}
	flags, err := store.Read(t.Context(), switches.KindFlag)
	if err != nil {
		t.Fatal(err)
	}
	if len(flags) != 2 {
		t.Fatalf("flags sur base neuve = %+v", flags)
	}
	for _, name := range []string{"cockpit_preview", "source_google_calendar"} {
		if r, ok := flags[name]; !ok || r.Enabled {
			t.Fatalf("flag %s sur base neuve = %+v", name, flags)
		}
	}
}

// Basculer : la ligne change, updated_at vient de at ; rebasculer dans le
// même sens n'écrit rien (updated_at inchangé).
func TestSetIdempotent(t *testing.T) {
	_, store := setup(t)
	ctx := t.Context()
	for _, kind := range []switches.Kind{switches.KindModule, switches.KindFlag} {
		name := map[switches.Kind]string{switches.KindModule: "cockpit", switches.KindFlag: "cockpit_preview"}[kind]
		before, _ := store.Read(ctx, kind)
		want := !before[name].Enabled
		row, err := store.Set(ctx, kind, name, want, t0)
		if err != nil || row.Enabled != want || !row.UpdatedAt.Equal(t0) || row.UpdatedAt.Location() != time.UTC {
			t.Fatalf("Set(%s) = %+v %v, %v à %v attendu", name, row, err, want, t0)
		}
		row, err = store.Set(ctx, kind, name, want, t0.Add(time.Hour))
		if err != nil || row.Enabled != want || !row.UpdatedAt.Equal(t0) {
			t.Fatalf("second Set(%s) = %+v %v, inchangé attendu", name, row, err)
		}
		after, err := store.Read(ctx, kind)
		if err != nil || after[name] != row {
			t.Fatalf("relu %+v %v, %+v attendu", after[name], err, row)
		}
	}
}

// Un nom absent de la base : la ligne est créée.
func TestSetCreatesRow(t *testing.T) {
	pool, store := setup(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `DELETE FROM noyau.flags`); err != nil {
		t.Fatal(err)
	}
	row, err := store.Set(ctx, switches.KindFlag, "source_fictive", false, t0)
	if err != nil || row.Enabled || !row.UpdatedAt.Equal(t0) {
		t.Fatalf("Set = %+v %v", row, err)
	}
	flags, err := store.Read(ctx, switches.KindFlag)
	if err != nil || len(flags) != 1 || flags["source_fictive"] != row {
		t.Fatalf("flags = %+v %v", flags, err)
	}
}

// Un nom hors de la forme attendue est refusé par la base (CHECK).
func TestInvalidNameRejected(t *testing.T) {
	_, store := setup(t)
	if _, err := store.Set(t.Context(), switches.KindModule, "Cockpit", true, t0); err == nil {
		t.Fatal("nom invalide accepté")
	}
}

// Une panne (contexte annulé) remonte en erreur.
func TestReadError(t *testing.T) {
	_, store := setup(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := store.Read(ctx, switches.KindFlag); err == nil {
		t.Fatal("lecture sur contexte annulé sans erreur")
	}
}
