// Package config lit la configuration depuis l'environnement, en fail-fast :
// une variable requise absente ou invalide empêche le démarrage, sans valeur
// de repli silencieuse (même règle que zoltar-infra).
package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Envs connus. "local" sert au développement sur le poste.
var knownEnvs = map[string]bool{"local": true, "staging": true, "prod": true}

// Config regroupe ce dont l'api a besoin pour démarrer.
type Config struct {
	Env  string // ZOLTAR_ENV
	Port int    // ZOLTAR_API_PORT

	// Connexion Google (story 1.4).
	PublicURL         string // ZOLTAR_PUBLIC_URL, sans « / » final
	AllowedEmail      string // ZOLTAR_ALLOWED_EMAIL
	LoginClientID     string // ZOLTAR_LOGIN_OAUTH_CLIENT_ID
	LoginClientSecret string // ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET

	// Sources et chiffrement de leurs jetons (story 2.1).
	TokenKey                 []byte // ZOLTAR_TOKEN_KEY, 32 octets ; ne sert qu'aux jetons
	GoogleSourceClientID     string // ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID
	GoogleSourceClientSecret string // ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET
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

	collect := func(v string, err error) string {
		if err != nil {
			errs = append(errs, err)
		}
		return v
	}
	cfg.PublicURL = collect(PublicURLFrom(getenv))
	cfg.AllowedEmail = collect(AllowedEmailFrom(getenv))
	cfg.LoginClientID = collect(LoginClientIDFrom(getenv))
	cfg.LoginClientSecret = collect(LoginClientSecretFrom(getenv))
	cfg.GoogleSourceClientID = collect(GoogleSourceClientIDFrom(getenv))
	cfg.GoogleSourceClientSecret = collect(GoogleSourceClientSecretFrom(getenv))
	key, err := TokenKeyFrom(getenv)
	if err != nil {
		errs = append(errs, err)
	}
	cfg.TokenKey = key

	return cfg, errors.Join(errs...)
}

// PublicURLFrom lit ZOLTAR_PUBLIC_URL, l'URL par laquelle le navigateur joint
// l'api : base de l'URI de retour OIDC et de la redirection après connexion.
// Elle est absolue, sans chemin, requête ni fragment, en https (http n'est
// admis que sur localhost et 127.0.0.1). Renvoyée sans « / » final.
func PublicURLFrom(getenv func(string) string) (string, error) {
	const name = "ZOLTAR_PUBLIC_URL"
	raw := getenv(name)
	if raw == "" {
		return "", errors.New(name + " requis")
	}
	invalid := func(why string) (string, error) {
		return "", fmt.Errorf("%s=%q invalide : %s", name, raw, why)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return invalid("URL illisible")
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"):
	default:
		return invalid("https attendu (http seulement sur localhost ou 127.0.0.1)")
	}
	if u.Host == "" || u.Hostname() == "" {
		return invalid("hôte absent")
	}
	if u.User != nil || u.Opaque != "" || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.HasSuffix(raw, "#") {
		return invalid("ni identifiants, ni chemin, ni requête, ni fragment")
	}
	return u.Scheme + "://" + u.Host, nil
}

// AllowedEmailFrom lit ZOLTAR_ALLOWED_EMAIL, la seule adresse Google admise à
// se connecter. Sa valeur n'apparaît jamais dans un message d'erreur.
func AllowedEmailFrom(getenv func(string) string) (string, error) {
	const name = "ZOLTAR_ALLOWED_EMAIL"
	v := getenv(name)
	if v == "" {
		return "", errors.New(name + " requis")
	}
	// Adresse nue : ni nom affiché, ni chevrons, ni espaces autour.
	if addr, err := mail.ParseAddress(v); err != nil || addr.Name != "" || addr.Address != v {
		return "", errors.New(name + " invalide : adresse e-mail nue attendue, sans nom ni chevrons")
	}
	return v, nil
}

// LoginClientIDFrom lit ZOLTAR_LOGIN_OAUTH_CLIENT_ID, le client OAuth dédié à
// la connexion.
func LoginClientIDFrom(getenv func(string) string) (string, error) {
	return requiredSecret(getenv, "ZOLTAR_LOGIN_OAUTH_CLIENT_ID")
}

// LoginClientSecretFrom lit ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET.
func LoginClientSecretFrom(getenv func(string) string) (string, error) {
	return requiredSecret(getenv, "ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET")
}

// TokenKeySize est la taille de la clé de chiffrement des jetons : 32 octets
// (AES-256), soit 64 caractères hexadécimaux.
const TokenKeySize = 32

// TokenKeyFrom lit ZOLTAR_TOKEN_KEY, la clé de chiffrement des jetons des
// sources (AD-18) : 64 caractères hexadécimaux, soit exactement 32 octets.
// Sa valeur n'apparaît jamais dans un message d'erreur.
func TokenKeyFrom(getenv func(string) string) ([]byte, error) {
	const name = "ZOLTAR_TOKEN_KEY"
	v := getenv(name)
	if v == "" {
		return nil, errors.New(name + " requis")
	}
	key, err := hex.DecodeString(v)
	if err != nil || len(key) != TokenKeySize {
		return nil, fmt.Errorf("%s invalide : %d caractères hexadécimaux attendus (%d octets)",
			name, 2*TokenKeySize, TokenKeySize)
	}
	return key, nil
}

// GoogleSourceClientIDFrom lit ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID, le client
// OAuth des sources Google, distinct de celui de la connexion.
func GoogleSourceClientIDFrom(getenv func(string) string) (string, error) {
	return requiredSecret(getenv, "ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID")
}

// GoogleSourceClientSecretFrom lit ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET.
func GoogleSourceClientSecretFrom(getenv func(string) string) (string, error) {
	return requiredSecret(getenv, "ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET")
}

// requiredSecret lit une variable requise dont la valeur n'est jamais citée.
func requiredSecret(getenv func(string) string, name string) (string, error) {
	v := getenv(name)
	if v == "" {
		return "", errors.New(name + " requis")
	}
	return v, nil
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
