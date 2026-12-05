//go:build integration

// Tests contre un vrai Postgres (scripts/ci.sh db-tests). Chaque test crée sa
// propre base temporaire, supprimée à la fin. Une variable PG* manquante fait
// échouer le test : jamais de t.Skip silencieux.
package migrations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Lordkode/zoltar/internal/config"
)

// tempDB crée une base vide et renvoie sa configuration de connexion.
func tempDB(t *testing.T) *pgx.ConnConfig {
	t.Helper()
	if err := config.DBFrom(os.Getenv); err != nil {
		t.Fatalf("tests d'intégration : %v", err)
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, "")
	if err != nil {
		t.Fatalf("connexion à Postgres : %v", err)
	}
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	name := "zoltar_test_" + hex.EncodeToString(suffix)
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		t.Fatalf("création de %s : %v", name, err)
	}
	t.Cleanup(func() {
		// t.Context() est déjà annulé pendant Cleanup.
		ctx := context.Background()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+ident+" WITH (FORCE)"); err != nil {
			t.Errorf("suppression de %s : %v", name, err)
		}
		_ = admin.Close(ctx)
	})
	cfg, err := pgx.ParseConfig("")
	if err != nil {
		t.Fatalf("configuration pgx : %v", err)
	}
	cfg.Database = name
	return cfg
}

func connect(t *testing.T, cfg *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("connexion à %s : %v", cfg.Database, err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func version(t *testing.T, conn *pgx.Conn) int {
	t.Helper()
	v, err := Version(t.Context(), conn)
	if err != nil {
		t.Fatalf("Version : %v", err)
	}
	return v
}

func tableExists(t *testing.T, conn *pgx.Conn, name string) bool {
	t.Helper()
	var ok bool
	if err := conn.QueryRow(t.Context(), `SELECT to_regclass($1) IS NOT NULL`, name).Scan(&ok); err != nil {
		t.Fatalf("to_regclass(%s) : %v", name, err)
	}
	return ok
}

// Base vide : trop ancienne pour serve, puis migrate applique tout.
func TestApplyEmptyDatabase(t *testing.T) {
	conn := connect(t, tempDB(t))
	if v := version(t, conn); v != 0 {
		t.Fatalf("base vide : version %d, 0 attendu", v)
	}

	from, to, err := Apply(t.Context(), conn)
	if err != nil {
		t.Fatalf("Apply : %v", err)
	}
	if from != 0 || to != Latest() {
		t.Fatalf("Apply = (%d, %d), (0, %d) attendu", from, to, Latest())
	}
	if v := version(t, conn); v != Latest() || v < MinSchemaVersion {
		t.Fatalf("après Apply : version %d, %d attendu (minimum %d)", v, Latest(), MinSchemaVersion)
	}
}

// Base à jour : un second Apply ne fait rien.
func TestApplyUpToDate(t *testing.T) {
	conn := connect(t, tempDB(t))
	if _, _, err := Apply(t.Context(), conn); err != nil {
		t.Fatalf("premier Apply : %v", err)
	}
	from, to, err := Apply(t.Context(), conn)
	if err != nil {
		t.Fatalf("second Apply : %v", err)
	}
	if from != Latest() || to != Latest() {
		t.Fatalf("second Apply = (%d, %d), (%d, %d) attendu", from, to, Latest(), Latest())
	}
	var rows int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM public.schema_migrations`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != Latest() {
		t.Fatalf("%d lignes de version, %d attendues", rows, Latest())
	}
}

// Base trop ancienne : version sous le minimum, que la table de version
// existe ou non.
func TestVersionTooOld(t *testing.T) {
	conn := connect(t, tempDB(t))
	if v := version(t, conn); v >= MinSchemaVersion {
		t.Fatalf("base vide : version %d, sous %d attendu", v, MinSchemaVersion)
	}
	if _, _, err := Apply(t.Context(), conn); err != nil {
		t.Fatalf("Apply : %v", err)
	}
	if _, err := conn.Exec(t.Context(), `DELETE FROM public.schema_migrations WHERE version >= $1`, MinSchemaVersion); err != nil {
		t.Fatal(err)
	}
	if v := version(t, conn); v >= MinSchemaVersion {
		t.Fatalf("table de version sous le minimum : version %d, sous %d attendu", v, MinSchemaVersion)
	}
}

// Base plus récente que le binaire (rollback d'image) : rien n'est appliqué,
// la version reste celle de la base.
func TestApplyNewerDatabase(t *testing.T) {
	conn := connect(t, tempDB(t))
	if _, _, err := Apply(t.Context(), conn); err != nil {
		t.Fatalf("Apply : %v", err)
	}
	newer := Latest() + 1
	if _, err := conn.Exec(t.Context(),
		`INSERT INTO public.schema_migrations (version, name) VALUES ($1, 'future')`, newer); err != nil {
		t.Fatal(err)
	}
	from, to, err := Apply(t.Context(), conn)
	if err != nil {
		t.Fatalf("Apply sur base plus récente : %v", err)
	}
	if from != newer || to != newer {
		t.Fatalf("Apply = (%d, %d), (%d, %d) attendu", from, to, newer, newer)
	}
	if v := version(t, conn); v != newer {
		t.Fatalf("version %d, %d attendu", v, newer)
	}
}

// Une migration en échec est annulée en entier (son DDL et sa ligne de
// version) ; les précédentes restent.
func TestFailedMigrationRollsBack(t *testing.T) {
	conn := connect(t, tempDB(t))
	migs, err := embedded()
	if err != nil {
		t.Fatal(err)
	}
	bad := migration{
		version: Latest() + 1,
		name:    "en_echec",
		sql:     "CREATE TABLE public.ne_doit_pas_exister (id int); SELECT 1/0;",
	}
	from, to, err := apply(t.Context(), conn, append(migs, bad))
	if err == nil || !strings.Contains(err.Error(), "en_echec") {
		t.Fatalf("erreur attendue citant la migration en échec, obtenu : %v", err)
	}
	if from != 0 || to != Latest() {
		t.Fatalf("apply = (%d, %d), (0, %d) attendu", from, to, Latest())
	}
	if v := version(t, conn); v != Latest() {
		t.Fatalf("version %d, %d attendu", v, Latest())
	}
	if tableExists(t, conn, "public.ne_doit_pas_exister") {
		t.Fatal("la table de la migration en échec existe : transaction non annulée")
	}
	// Le verrou est libéré : un nouvel Apply passe.
	if _, _, err := Apply(t.Context(), conn); err != nil {
		t.Fatalf("Apply après échec : %v", err)
	}
}

// Un migrate concurrent attend le verrou consultatif : tant qu'une autre
// session le tient, Apply ne rend pas la main ni n'applique rien.
func TestApplyWaitsForLock(t *testing.T) {
	cfg := tempDB(t)
	holder, conn := connect(t, cfg), connect(t, cfg)
	if _, err := holder.Exec(t.Context(), `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		t.Fatalf("prise du verrou : %v", err)
	}

	type result struct {
		from, to int
		err      error
	}
	done := make(chan result, 1)
	go func() {
		from, to, err := Apply(t.Context(), conn)
		done <- result{from, to, err}
	}()

	select {
	case r := <-done:
		t.Fatalf("Apply a rendu la main (%+v) alors que le verrou est tenu", r)
	case <-time.After(500 * time.Millisecond):
	}
	if v := version(t, holder); v != 0 {
		t.Fatalf("version %d pendant l'attente du verrou, 0 attendu", v)
	}

	if _, err := holder.Exec(t.Context(), `SELECT pg_advisory_unlock($1)`, lockKey); err != nil {
		t.Fatalf("libération du verrou : %v", err)
	}
	select {
	case r := <-done:
		if r.err != nil || r.from != 0 || r.to != Latest() {
			t.Fatalf("Apply après libération = %+v, (0, %d, nil) attendu", r, Latest())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Apply toujours bloqué après libération du verrou")
	}
}

// Une variable PG* manquante fait échouer les tests d'intégration au lieu de
// les sauter : on relance ce binaire de test sans PGHOST.
func TestMissingPGVarFails(t *testing.T) {
	if os.Getenv("PGHOST") == "" {
		t.Fatal("PGHOST requis")
	}
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "PGHOST=") {
			env = append(env, kv)
		}
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestApplyEmptyDatabase$", "-test.count=1", "-test.v") //nolint:gosec // G204 : le binaire de test lui-même
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("sans PGHOST, le test devait échouer ; sortie :\n%s", out)
	}
	if !strings.Contains(string(out), "PGHOST requis") || strings.Contains(string(out), "SKIP") {
		t.Fatalf("échec attendu citant PGHOST, sans SKIP ; sortie :\n%s", out)
	}
}
