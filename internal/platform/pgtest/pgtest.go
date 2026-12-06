// Package pgtest fournit aux tests d'intégration (//go:build integration) une
// base Postgres temporaire, migrée par migrations.Apply et supprimée à la fin
// du test. Réservé aux tests : aucun paquet de production ne l'importe.
//
// La connexion vient des variables PG* (scripts/ci.sh db-tests). Une variable
// absente fait échouer le test : jamais de t.Skip silencieux.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/config"
	"github.com/Lordkode/zoltar/migrations"
)

// New crée une base vide, y applique toutes les migrations embarquées et
// renvoie un pool sur elle. Le pool est fermé et la base supprimée à la fin
// du test.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	if err := config.DBFrom(os.Getenv); err != nil {
		t.Fatalf("tests d'intégration : %v", err)
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, "")
	if err != nil {
		t.Fatalf("connexion à Postgres : %v", err)
	}
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	name := "zoltar_test_" + hex.EncodeToString(suffix)
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("création de %s : %v", name, err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+ident+" WITH (FORCE)"); err != nil {
			t.Errorf("suppression de %s : %v", name, err)
		}
		_ = admin.Close(ctx)
	})

	connCfg, err := pgx.ParseConfig("")
	if err != nil {
		t.Fatalf("configuration pgx : %v", err)
	}
	connCfg.Database = name
	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		t.Fatalf("connexion à %s : %v", name, err)
	}
	if _, _, err := migrations.Apply(ctx, conn); err != nil {
		_ = conn.Close(ctx)
		t.Fatalf("migrations de %s : %v", name, err)
	}
	_ = conn.Close(ctx)

	poolCfg, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatalf("configuration du pool : %v", err)
	}
	poolCfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatalf("pool sur %s : %v", name, err)
	}
	t.Cleanup(pool.Close) // enregistré après DROP : exécuté avant lui
	return pool
}
