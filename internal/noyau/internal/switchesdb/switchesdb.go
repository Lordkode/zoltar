// Package switchesdb est l'adaptateur Postgres du domaine switches : il
// implémente switches.Store sur les tables noyau.modules et noyau.flags
// (migration 0004).
package switchesdb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Lordkode/zoltar/internal/noyau/internal/switches"
)

// DB est l'accès à la base : *pgxpool.Pool convient.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store implémente switches.Store.
type Store struct{ db DB }

var _ switches.Store = (*Store)(nil)

// New construit le stockage.
func New(db DB) *Store { return &Store{db: db} }

// queries sont les requêtes d'une table. Le nom de la table est fixé ici,
// jamais tiré de la requête HTTP.
type queries struct {
	table, read, upsert, get string
}

func queriesFor(table string) queries {
	return queries{
		table: table,
		read:  `SELECT name, enabled, updated_at FROM ` + table,
		// La clause WHERE de la mise à jour n'écrit rien si l'état ne
		// change pas : updated_at garde alors sa valeur.
		upsert: `INSERT INTO ` + table + ` AS cur (name, enabled, updated_at) VALUES ($1, $2, $3)
			ON CONFLICT (name) DO UPDATE SET enabled = excluded.enabled, updated_at = excluded.updated_at
			WHERE cur.enabled <> excluded.enabled
			RETURNING enabled, updated_at`,
		get: `SELECT enabled, updated_at FROM ` + table + ` WHERE name = $1`,
	}
}

var (
	modules = queriesFor("noyau.modules")
	flags   = queriesFor("noyau.flags")
)

func queriesOf(kind switches.Kind) (queries, error) {
	switch kind {
	case switches.KindModule:
		return modules, nil
	case switches.KindFlag:
		return flags, nil
	}
	return queries{}, fmt.Errorf("table inconnue pour le genre %d", kind)
}

// Read renvoie toutes les lignes de la table de kind, par nom. Les dates
// sont rendues en UTC.
func (s *Store) Read(ctx context.Context, kind switches.Kind) (map[string]switches.Row, error) {
	q, err := queriesOf(kind)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, q.read)
	if err != nil {
		return nil, fmt.Errorf("lecture de %s : %w", q.table, err)
	}
	out := map[string]switches.Row{}
	var (
		name string
		row  switches.Row
	)
	_, err = pgx.ForEachRow(rows, []any{&name, &row.Enabled, &row.UpdatedAt}, func() error {
		row.UpdatedAt = row.UpdatedAt.UTC()
		out[name] = row
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("lecture de %s : %w", q.table, err)
	}
	return out, nil
}

// Set pose enabled sur la ligne name, et la crée si elle est absente, par un
// INSERT … ON CONFLICT (name) DO UPDATE. Si l'état ne change pas, rien n'est
// écrit et la ligne est relue.
func (s *Store) Set(ctx context.Context, kind switches.Kind, name string, enabled bool, at time.Time) (switches.Row, error) {
	q, err := queriesOf(kind)
	if err != nil {
		return switches.Row{}, err
	}
	var row switches.Row
	err = s.db.QueryRow(ctx, q.upsert, name, enabled, at).Scan(&row.Enabled, &row.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// Conflit sans mise à jour : l'état était déjà le bon.
		err = s.db.QueryRow(ctx, q.get, name).Scan(&row.Enabled, &row.UpdatedAt)
	}
	if err != nil {
		return switches.Row{}, fmt.Errorf("basculement de %s.%s : %w", q.table, name, err)
	}
	row.UpdatedAt = row.UpdatedAt.UTC()
	return row, nil
}
