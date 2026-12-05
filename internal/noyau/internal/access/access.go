// Package access implémente la connexion OIDC Google et la session du module
// noyau (story 1.4, NFR-1, AD-16). Seul le paquet public noyau l'importe.
//
//   - Lancement : une transaction (state, nonce, vérificateur PKCE) est
//     enregistrée dans noyau.oauth_transactions, repérée par un cookie, puis
//     le navigateur part chez le fournisseur.
//   - Retour : la transaction est consommée (usage unique, 10 min), le code
//     est échangé avec le vérificateur PKCE, l'ID token est vérifié
//     (signature JWKS, émetteur, audience, expiration, nonce), puis l'adresse
//     doit être vérifiée et égale à l'adresse autorisée. Une session est alors
//     créée dans noyau.sessions. Seul l'ID token sert ; il est jeté ensuite.
//   - Session : 12 h glissantes, 7 jours au plus ; la base ne garde que le
//     SHA-256 des identifiants.
//
// Aucun code, jeton, state, nonce, vérificateur ni identifiant n'est journalisé.
// L'horloge est injectée : aucune date ne vient de time.Now ni de now() SQL.
package access

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/oauth2"
)

// Durées de vie (AD-16).
const (
	TransactionTTL = 10 * time.Minute
	SessionIdle    = 12 * time.Hour
	SessionMaxAge  = 7 * 24 * time.Hour
)

// CallbackPath est le chemin de retour du fournisseur, sous l'URL publique.
const CallbackPath = "/auth/callback"

// CallbackBudget borne tout le retour de connexion après le contrôle du
// schéma : transaction, échange du code, vérification de l'ID token (JWKS) et
// création de la session, sous un seul délai. Avec le contrôle du schéma, une
// connexion tient sous le budget d'arrêt du serveur et sous son WriteTimeout
// (vérifié par test dans cmd/zoltar-api).
const CallbackBudget = 5 * time.Second

// DB est l'accès à la base : *pgxpool.Pool convient.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Provider décrit les points de terminaison du fournisseur OIDC. Ce sont des
// constantes : aucune découverte réseau au démarrage.
type Provider struct {
	Issuer   string
	AuthURL  string
	TokenURL string
	JWKSURL  string
}

// Config est la configuration de la connexion.
type Config struct {
	PublicURL    string // sans « / » final
	AllowedEmail string
	ClientID     string
	ClientSecret string
	Provider     Provider
	// HTTPClient sert à joindre le fournisseur ; nil : un client avec un
	// délai de 10 s.
	HTTPClient *http.Client
}

// Service porte la connexion et la session.
type Service struct {
	db        DB
	now       func() time.Time
	log       *slog.Logger
	oauth     *oauth2.Config
	verifier  *oidc.IDTokenVerifier
	client    *http.Client
	publicURL string
	allowed   string
}

// New construit le service. Aucun appel réseau : le fournisseur est décrit
// par ses constantes, et ses clés (JWKS) ne sont lues qu'au premier retour.
func New(cfg Config, db DB, now func() time.Time, log *slog.Logger) *Service {
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: CallbackBudget}
	}
	provider := (&oidc.ProviderConfig{
		IssuerURL: cfg.Provider.Issuer,
		AuthURL:   cfg.Provider.AuthURL,
		TokenURL:  cfg.Provider.TokenURL,
		JWKSURL:   cfg.Provider.JWKSURL,
	}).NewProvider(oidc.ClientContext(context.Background(), client))
	return &Service{
		db:  db,
		now: now,
		log: log,
		oauth: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Endpoint: oauth2.Endpoint{
				AuthURL:   cfg.Provider.AuthURL,
				TokenURL:  cfg.Provider.TokenURL,
				AuthStyle: oauth2.AuthStyleInParams,
			},
			RedirectURL: cfg.PublicURL + CallbackPath,
			Scopes:      []string{oidc.ScopeOpenID, "email"},
		},
		verifier: provider.Verifier(&oidc.Config{
			ClientID:             cfg.ClientID,
			SupportedSigningAlgs: []string{oidc.RS256},
			Now:                  now,
		}),
		client:    client,
		publicURL: cfg.PublicURL,
		allowed:   cfg.AllowedEmail,
	}
}
