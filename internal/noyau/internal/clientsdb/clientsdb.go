// Package clientsdb est l'adaptateur Postgres du domaine clients : il
// implémente clients.Store sur la table noyau.clients.
//
// L'unicité des noms est tenue par l'index unique clients_name_key, pas par
// une lecture préalable : deux déclarations simultanées du même nom donnent
// une violation 23505, traduite en clients.ErrNameTaken.
package clientsdb

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Lordkode/zoltar/internal/noyau/internal/clients"
)

// DB est l'accès à la base : *pgxpool.Pool convient.
type DB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// nameIndex est l'index unique sur lower(name) (migration 0003).
const nameIndex = "clients_name_key"

const columns = `id, kind, name, created_at, retired_at`

// Store implémente clients.Store.
type Store struct{ db DB }

var _ clients.Store = (*Store)(nil)

// New construit le stockage.
func New(db DB) *Store { return &Store{db: db} }

// List renvoie tous les clients, retirés compris : le contexte perso
// d'abord, puis par nom sans tenir compte de la casse (l'identifiant
// départage, pour un ordre stable).
func (s *Store) List(ctx context.Context) ([]clients.Client, error) {
	rows, err := s.db.Query(ctx, `SELECT `+columns+` FROM noyau.clients
		ORDER BY kind = 'personal' DESC, lower(name), id`)
	if err != nil {
		return nil, fmt.Errorf("lecture des clients : %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (clients.Client, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("lecture des clients : %w", err)
	}
	return list, nil
}

// Insert enregistre un nouveau client ; clients.ErrNameTaken si le nom est
// déjà pris, à la casse près, même par un client retiré.
func (s *Store) Insert(ctx context.Context, c clients.Client) error {
	_, err := s.db.Exec(ctx,
		`INSERT INTO noyau.clients (id, kind, name, created_at, retired_at) VALUES ($1, $2, $3, $4, $5)`,
		pgUUID(c.ID), string(c.Kind), c.Name, c.CreatedAt, c.RetiredAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == nameIndex {
		return clients.ErrNameTaken
	}
	if err != nil {
		return fmt.Errorf("création du client : %w", err)
	}
	return nil
}

// Update verrouille la ligne (SELECT … FOR UPDATE), applique change, puis
// écrit le résultat par un UPDATE … RETURNING, dans une même transaction.
// Si change ne modifie rien, rien n'est écrit.
func (s *Store) Update(ctx context.Context, id uuid.UUID,
	change func(clients.Client) (clients.Client, error)) (c clients.Client, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return clients.Client{}, fmt.Errorf("transaction : %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	cur, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM noyau.clients WHERE id = $1 FOR UPDATE`, pgUUID(id)))
	if errors.Is(err, pgx.ErrNoRows) {
		return clients.Client{}, clients.ErrNotFound
	}
	if err != nil {
		return clients.Client{}, fmt.Errorf("lecture du client : %w", err)
	}
	next, err := change(cur)
	if err != nil {
		return clients.Client{}, err
	}
	if !sameRetiredAt(cur.RetiredAt, next.RetiredAt) {
		next, err = scan(tx.QueryRow(ctx,
			`UPDATE noyau.clients SET retired_at = $2 WHERE id = $1 RETURNING `+columns,
			pgUUID(id), next.RetiredAt))
		if err != nil {
			return clients.Client{}, fmt.Errorf("mise à jour du client : %w", err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return clients.Client{}, fmt.Errorf("validation : %w", err)
	}
	return next, nil
}

// sameRetiredAt dit si deux retired_at sont égaux (nil compris).
func sameRetiredAt(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// scan lit une ligne de columns. Les dates sont rendues en UTC.
func scan(row pgx.Row) (clients.Client, error) {
	var (
		id      pgtype.UUID
		kind    string
		c       clients.Client
		retired *time.Time
	)
	if err := row.Scan(&id, &kind, &c.Name, &c.CreatedAt, &retired); err != nil {
		return clients.Client{}, err
	}
	c.ID = id.Bytes
	c.Kind = clients.Kind(kind)
	c.CreatedAt = c.CreatedAt.UTC()
	if retired != nil {
		r := retired.UTC()
		c.RetiredAt = &r
	}
	return c, nil
}
