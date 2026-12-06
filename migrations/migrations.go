// Package migrations embarque le schéma Postgres de zoltar et l'applique
// (AD-14, ADR-0006). Seule la sous-commande migrate appelle Apply ; serve se
// contente de lire Version pour refuser un schéma trop ancien.
//
// Les fichiers NNNN_nom.sql forment une séquence unique pour tous les modules,
// numérotée à partir de 1, sans trou ni doublon. Chacun s'applique dans sa
// propre transaction, avec sa ligne dans public.schema_migrations : une
// migration qui échoue est annulée en entier, et les précédentes restent.
// Un fichier ne contient ni BEGIN ni COMMIT.
//
// Chaque transaction pose lock_timeout à 10 s : un ALTER TABLE en attente
// derrière le serve N-1 en marche bloquerait tout son trafic. Passé ce délai,
// la migration échoue (rien n'est appliqué pour elle) et migrate est à relancer.
//
// Les migrations suivent le schéma expand/contract : une image précédente doit
// rester utilisable sur le schéma migré (rollback vers N-1).
package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// MinSchemaVersion est la plus petite version de schéma que ce binaire accepte.
// Tenue à la main : la dernière migration, puisqu'un expand sert dès la release
// qui l'apporte. Le test exige MinSchemaVersion == Latest() ; une valeur plus
// basse voulue (migration dont le binaire n'a pas besoin) doit modifier ce test.
const MinSchemaVersion = 5

// lockKey identifie le verrou consultatif qui sérialise les migrate
// concurrents. Valeur arbitraire, fixe : la changer laisserait deux binaires
// de versions différentes migrer en même temps.
const lockKey int64 = 0x7a6f6c746172 // « zoltar » en ASCII

//go:embed *.sql
var files embed.FS

var fileName = regexp.MustCompile(`^(\d{4})_([a-z0-9_]+)\.sql$`)

// migration est un fichier SQL embarqué.
type migration struct {
	version int
	name    string
	sql     string
}

// Querier est ce dont Version a besoin : *pgx.Conn et *pgxpool.Pool conviennent.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// load lit et valide les migrations embarquées, triées par version.
func load(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var migs []migration
	for _, e := range entries {
		m := fileName.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migration %q : nom attendu NNNN_nom.sql", e.Name())
		}
		version, _ := strconv.Atoi(m[1]) // quatre chiffres garantis par l'expression
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		migs = append(migs, migration{version: version, name: m[2], sql: string(body)})
	}
	slices.SortFunc(migs, func(a, b migration) int { return a.version - b.version })
	for i, m := range migs {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration %04d_%s : version %d attendue (séquence sans trou ni doublon à partir de 1)",
				m.version, m.name, i+1)
		}
	}
	if len(migs) == 0 {
		return nil, errors.New("aucune migration embarquée")
	}
	return migs, nil
}

// embedded renvoie les migrations du binaire. Les fichiers sont figés à la
// compilation : une erreur ici est un défaut de build, couvert par les tests.
func embedded() ([]migration, error) { return load(files) }

// Latest renvoie la version atteinte par la dernière migration embarquée.
func Latest() int {
	migs, err := embedded()
	if err != nil {
		return 0
	}
	return migs[len(migs)-1].version
}

// Version lit la version du schéma : 0 si la table de version n'existe pas
// encore (base vide). Lecture seule.
func Version(ctx context.Context, q Querier) (int, error) {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT to_regclass('public.schema_migrations') IS NOT NULL`).Scan(&exists); err != nil {
		return 0, fmt.Errorf("lecture de la version du schéma : %w", err)
	}
	if !exists {
		return 0, nil
	}
	var v int
	if err := q.QueryRow(ctx, `SELECT coalesce(max(version), 0) FROM public.schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("lecture de la version du schéma : %w", err)
	}
	return v, nil
}

// Apply applique les migrations embarquées postérieures à la version de la
// base, et renvoie la version avant (from) et après (to). Base à jour ou plus
// récente que le binaire : rien n'est appliqué, from == to ; à l'appelant de
// comparer avec Latest(). Un verrou consultatif de session empêche deux Apply
// simultanés sur la même base : le second attend, puis ne trouve plus rien à
// faire.
func Apply(ctx context.Context, conn *pgx.Conn) (from, to int, err error) {
	migs, err := embedded()
	if err != nil {
		return 0, 0, err
	}
	return apply(ctx, conn, migs)
}

func apply(ctx context.Context, conn *pgx.Conn, migs []migration) (from, to int, err error) {
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		return 0, 0, fmt.Errorf("verrou de migration : %w", err)
	}
	defer func() {
		// Contexte détaché : on libère le verrou même après une annulation
		// (SIGTERM). Si la connexion est rompue, sa fermeture le libère.
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, uerr := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, lockKey); uerr != nil && err == nil {
			err = fmt.Errorf("libération du verrou de migration : %w", uerr)
		}
	}()

	from, err = Version(ctx, conn)
	if err != nil {
		return 0, 0, err
	}
	to = from
	for _, m := range migs {
		if m.version <= from {
			continue
		}
		if err := applyOne(ctx, conn, m); err != nil {
			return from, to, err
		}
		to = m.version
	}
	return from, to, nil
}

// applyOne exécute une migration et enregistre sa version dans la même
// transaction : tout ou rien.
func applyOne(ctx context.Context, conn *pgx.Conn, m migration) (err error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migration %04d_%s : %w", m.version, m.name, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if _, err = tx.Exec(ctx, `SET LOCAL lock_timeout = '10s'`); err != nil {
		return fmt.Errorf("migration %04d_%s : lock_timeout : %w", m.version, m.name, err)
	}
	// Sans argument, pgx passe par le protocole simple : plusieurs
	// instructions par fichier sont admises.
	if _, err = tx.Exec(ctx, m.sql); err != nil {
		return fmt.Errorf("migration %04d_%s : %w", m.version, m.name, err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO public.schema_migrations (version, name) VALUES ($1, $2)`,
		m.version, m.name); err != nil {
		return fmt.Errorf("migration %04d_%s : enregistrement de la version : %w", m.version, m.name, err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("migration %04d_%s : validation : %w", m.version, m.name, err)
	}
	return nil
}
