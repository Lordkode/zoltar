package access

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// transaction est une ligne de noyau.oauth_transactions.
type transaction struct {
	state, nonce, verifier string
	createdAt              time.Time
}

// purge supprime les transactions et les sessions expirées. Lancée à chaque
// lancement de connexion : les tables restent petites sans tâche planifiée.
func (s *Service) purge(ctx context.Context, now time.Time) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM noyau.oauth_transactions WHERE created_at <= $1`,
		now.Add(-TransactionTTL)); err != nil {
		return fmt.Errorf("purge des transactions : %w", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM noyau.sessions WHERE last_seen_at <= $1 OR created_at <= $2`,
		now.Add(-SessionIdle), now.Add(-SessionMaxAge)); err != nil {
		return fmt.Errorf("purge des sessions : %w", err)
	}
	return nil
}

func (s *Service) insertTransaction(ctx context.Context, idHash []byte, t transaction) error {
	if _, err := s.db.Exec(ctx,
		`INSERT INTO noyau.oauth_transactions (id_hash, state, nonce, code_verifier, created_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		idHash, t.state, t.nonce, t.verifier, t.createdAt); err != nil {
		return fmt.Errorf("création de la transaction : %w", err)
	}
	return nil
}

// consumeTransaction supprime la transaction et la renvoie : usage unique,
// atomique, que la suite réussisse ou non. found est faux si elle n'existe
// pas (inconnue ou déjà utilisée).
func (s *Service) consumeTransaction(ctx context.Context, idHash []byte) (t transaction, found bool, err error) {
	err = s.db.QueryRow(ctx,
		`DELETE FROM noyau.oauth_transactions WHERE id_hash = $1
		 RETURNING state, nonce, code_verifier, created_at`, idHash).
		Scan(&t.state, &t.nonce, &t.verifier, &t.createdAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return transaction{}, false, nil
	case err != nil:
		return transaction{}, false, fmt.Errorf("lecture de la transaction : %w", err)
	}
	return t, true, nil
}

func (s *Service) insertSession(ctx context.Context, idHash []byte, email string, now time.Time) error {
	if _, err := s.db.Exec(ctx,
		`INSERT INTO noyau.sessions (id_hash, email, created_at, last_seen_at) VALUES ($1, $2, $3, $3)`,
		idHash, email, now); err != nil {
		return fmt.Errorf("création de la session : %w", err)
	}
	return nil
}

// touchSession prolonge la session si elle est encore valide, en une seule
// requête, et renvoie son adresse. found est faux si elle n'existe pas, est
// inactive depuis 12 h ou a dépassé 7 jours.
func (s *Service) touchSession(ctx context.Context, idHash []byte, now time.Time) (email string, found bool, err error) {
	err = s.db.QueryRow(ctx,
		`UPDATE noyau.sessions SET last_seen_at = $2
		 WHERE id_hash = $1 AND last_seen_at > $3 AND created_at > $4
		 RETURNING email`,
		idHash, now, now.Add(-SessionIdle), now.Add(-SessionMaxAge)).Scan(&email)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("lecture de la session : %w", err)
	}
	return email, true, nil
}

func (s *Service) deleteSession(ctx context.Context, idHash []byte) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM noyau.sessions WHERE id_hash = $1`, idHash); err != nil {
		return fmt.Errorf("suppression de la session : %w", err)
	}
	return nil
}
