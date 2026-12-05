// Package config lit la configuration depuis l'environnement, en fail-fast :
// une variable requise absente ou invalide empêche le démarrage, sans valeur
// de repli silencieuse (même règle que zoltar-infra).
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

// Envs connus. "local" sert au développement sur le poste.
var knownEnvs = map[string]bool{"local": true, "staging": true, "prod": true}

// Config regroupe ce dont l'api a besoin pour démarrer.
type Config struct {
	Env  string // ZOLTAR_ENV
	Port int    // ZOLTAR_API_PORT
}

// requiredDBVars sont lues directement par pgx (variables libpq standard) ;
// on vérifie seulement leur présence pour échouer tôt et clairement.
var requiredDBVars = []string{"PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD"}

// Load lit et valide la configuration. Toutes les erreurs sont renvoyées
// d'un coup pour corriger en une fois.
func Load(getenv func(string) string) (Config, error) {
	var cfg Config
	var errs []error

	cfg.Env = getenv("ZOLTAR_ENV")
	if !knownEnvs[cfg.Env] {
		errs = append(errs, fmt.Errorf("ZOLTAR_ENV=%q invalide (local, staging ou prod)", cfg.Env))
	}

	port, err := PortFrom(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	cfg.Port = port

	if err := DBFrom(getenv); err != nil {
		errs = append(errs, err)
	}

	return cfg, errors.Join(errs...)
}

// DBFrom vérifie la présence des variables PG* ; c'est toute la configuration
// de la sous-commande migrate (ADR-0006). pgx les lit lui-même : on échoue
// seulement tôt et clairement, en citant toutes les variables manquantes.
func DBFrom(getenv func(string) string) error {
	var errs []error
	for _, name := range requiredDBVars {
		if getenv(name) == "" {
			errs = append(errs, fmt.Errorf("%s requis", name))
		}
	}
	return errors.Join(errs...)
}

// PortFrom lit ZOLTAR_API_PORT ; utilisé aussi par la sous-commande healthcheck,
// qui n'a pas besoin du reste de la configuration.
func PortFrom(getenv func(string) string) (int, error) {
	raw := getenv("ZOLTAR_API_PORT")
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("ZOLTAR_API_PORT=%q invalide (1-65535)", raw)
	}
	return port, nil
}

// FromOS est un raccourci pour Load(os.Getenv).
func FromOS() (Config, error) { return Load(os.Getenv) }
