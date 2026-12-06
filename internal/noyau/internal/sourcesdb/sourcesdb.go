// Package sourcesdb est l'adaptateur Postgres du domaine sources : il
// implémente sources.Store sur noyau.sources, et lit l'instant de connexion
// dans noyau.source_tokens (jamais le jeton).
package sourcesdb

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lordkode/zoltar/internal/noyau/internal/sources"
)

// DB est l'accès à la base : *pgxpool.Pool convient.
type DB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// columns sont lues sur s (noyau.sources) et t (noyau.source_tokens, jointure
// externe) : le texte chiffré n'est jamais lu ici.
const columns = `s.id, s.client_id, s.kind, s.label, s.enabled, s.created_at, t.connected_at`

const fromJoined = ` FROM noyau.sources s LEFT JOIN noyau.source_tokens t ON t.source_id = s.id`

// Store implémente sources.Store.
type Store struct{ db DB }

var _ sources.Store = (*Store)(nil)

// New construit le stockage.
func New(db DB) *Store { return &Store{db: db} }

// List renvoie toutes les sources par date de création (l'identifiant
// départage, pour un ordre stable).
func (s *Store) List(ctx context.Context) ([]sources.Source, error) {
	rows, err := s.db.Query(ctx, `SELECT `+columns+fromJoined+` ORDER BY s.created_at, s.id`)
	if err != nil {
		return nil, fmt.Errorf("lecture des sources : %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sources.Source, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("lecture des sources : %w", err)
	}
	return list, nil
}

// Get renvoie la source id ; sources.ErrNotFound si elle n'existe pas.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (sources.Source, error) {
	src, err := scan(s.db.QueryRow(ctx, `SELECT `+columns+fromJoined+` WHERE s.id = $1`, pgUUID(id)))
	if errors.Is(err, pgx.ErrNoRows) {
		return sources.Source{}, sources.ErrNotFound
	}
	if err != nil {
		return sources.Source{}, fmt.Errorf("lecture de la source : %w", err)
	}
	return src, nil
}

// Insert vérifie le client et insère la source dans une même transaction. Le
// client est verrouillé en partage (FOR SHARE) : un retrait simultané attend
// la fin de la déclaration, et une source ne naît jamais sous un client
// retiré.
func (s *Store) Insert(ctx context.Context, src sources.Source) (err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("transaction : %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	var retired *time.Time
	err = tx.QueryRow(ctx, `SELECT retired_at FROM noyau.clients WHERE id = $1 FOR SHARE`, pgUUID(src.ClientID)).
		Scan(&retired)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return sources.ErrClientNotFound
	case err != nil:
		return fmt.Errorf("lecture du client : %w", err)
	case retired != nil:
		return sources.ErrClientRetired
	}
	if _, err = tx.Exec(ctx,
		`INSERT INTO noyau.sources (id, client_id, kind, label, enabled, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		pgUUID(src.ID), pgUUID(src.ClientID), string(src.Kind), src.Label, src.Enabled, src.CreatedAt); err != nil {
		return fmt.Errorf("création de la source : %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("validation : %w", err)
	}
	return nil
}

// SetEnabled pose enabled et renvoie la source ; son jeton n'est pas touché.
func (s *Store) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) (sources.Source, error) {
	src, err := scan(s.db.QueryRow(ctx,
		`WITH s AS (UPDATE noyau.sources SET enabled = $2 WHERE id = $1 RETURNING *)
		 SELECT `+columns+` FROM s LEFT JOIN noyau.source_tokens t ON t.source_id = s.id`,
		pgUUID(id), enabled))
	if errors.Is(err, pgx.ErrNoRows) {
		return sources.Source{}, sources.ErrNotFound
	}
	if err != nil {
		return sources.Source{}, fmt.Errorf("mise à jour de la source : %w", err)
	}
	return src, nil
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// scan lit une ligne de columns. Les dates sont rendues en UTC.
func scan(row pgx.Row) (sources.Source, error) {
	var (
		id, clientID pgtype.UUID
		kind         string
		src          sources.Source
		connected    *time.Time
	)
	if err := row.Scan(&id, &clientID, &kind, &src.Label, &src.Enabled, &src.CreatedAt, &connected); err != nil {
		return sources.Source{}, err
	}
	src.ID = id.Bytes
	src.ClientID = clientID.Bytes
	src.Kind = sources.Kind(kind)
	src.CreatedAt = src.CreatedAt.UTC()
	if connected != nil {
		c := connected.UTC()
		src.ConnectedAt = &c
	}
	return src, nil
}
