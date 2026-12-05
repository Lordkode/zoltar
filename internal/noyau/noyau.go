// Package noyau est le paquet public du module noyau (AD-1) : ce que les
// briques et httpapi ont le droit d'utiliser. Ses détails (connexion OIDC,
// sessions, tables du schéma noyau) vivent sous internal/noyau/internal/,
// invisibles des autres modules.
//
// Sens des dépendances : les briques importent noyau ; noyau n'importe
// aucune brique, seulement platform, config et buildinfo. Le test
// d'architecture (internal/archtest) le vérifie.
package noyau

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Lordkode/zoltar/internal/noyau/internal/access"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// Session est la session authentifiée d'une requête.
type Session struct {
	Email string
}

// Sessions est le port de session : httpapi en dépend pour fermer /api,
// sans connaître l'implémentation.
type Sessions interface {
	// Authenticate renvoie la session de la requête, et la prolonge. ok est
	// faux sans session valide. Une erreur signale une panne (base, etc.),
	// jamais une session absente.
	Authenticate(r *http.Request) (s Session, ok bool, err error)
}

// Access est tout ce que httpapi monte du noyau : le port de session et les
// handlers du parcours de connexion.
type Access interface {
	Sessions
	// Login lance la connexion (route publique, sans session).
	Login(w http.ResponseWriter, r *http.Request)
	// Callback traite le retour du fournisseur (route publique, sans session).
	Callback(w http.ResponseWriter, r *http.Request)
	// Logout supprime la session (derrière la chaîne /api).
	Logout(w http.ResponseWriter, r *http.Request)
	// Me renvoie l'adresse de la session (derrière la chaîne /api).
	Me(w http.ResponseWriter, r *http.Request)
}

type sessionKey struct{}

// WithSession place la session dans le contexte de la requête.
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

// SessionFrom lit la session placée par WithSession.
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(Session)
	return s, ok
}

// DB est l'accès à la base du noyau : *pgxpool.Pool convient.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Provider décrit les points de terminaison du fournisseur OIDC, fixés à la
// construction : aucune découverte réseau au démarrage.
type Provider struct {
	Issuer   string
	AuthURL  string
	TokenURL string
	JWKSURL  string
}

// LoginBudget borne le retour de connexion (GET /auth/callback) après le
// contrôle du schéma : transaction, échange avec le fournisseur, vérification
// et création de la session.
const LoginBudget = access.CallbackBudget

// AccessConfig est la configuration de la connexion.
type AccessConfig struct {
	PublicURL    string // ZOLTAR_PUBLIC_URL, sans « / » final
	AllowedEmail string // ZOLTAR_ALLOWED_EMAIL
	ClientID     string // ZOLTAR_LOGIN_OAUTH_CLIENT_ID
	ClientSecret string // ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET
	Provider     Provider
	// HTTPClient joint le fournisseur ; nil : client avec un délai de 10 s.
	HTTPClient *http.Client
}

// AccessService implémente Access : connexion OIDC et sessions en base.
type AccessService struct {
	svc *access.Service
	log *slog.Logger
}

var _ Access = (*AccessService)(nil)

// NewAccess construit l'accès du noyau. now est l'horloge (injectée : les
// tests d'expiration n'attendent pas). Aucun appel réseau.
func NewAccess(cfg AccessConfig, db DB, now func() time.Time, log *slog.Logger) *AccessService {
	return &AccessService{
		svc: access.New(access.Config{
			PublicURL:    cfg.PublicURL,
			AllowedEmail: cfg.AllowedEmail,
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Provider:     access.Provider(cfg.Provider),
			HTTPClient:   cfg.HTTPClient,
		}, db, now, log),
		log: log,
	}
}

// Authenticate implémente Sessions.
func (a *AccessService) Authenticate(r *http.Request) (Session, bool, error) {
	email, ok, err := a.svc.Authenticate(r)
	if err != nil || !ok {
		return Session{}, false, err
	}
	return Session{Email: email}, true, nil
}

// Login implémente Access.
func (a *AccessService) Login(w http.ResponseWriter, r *http.Request) { a.svc.Login(w, r) }

// Callback implémente Access.
func (a *AccessService) Callback(w http.ResponseWriter, r *http.Request) { a.svc.Callback(w, r) }

// Logout implémente Access.
func (a *AccessService) Logout(w http.ResponseWriter, r *http.Request) { a.svc.Logout(w, r) }

var errUnauthenticated = httpx.Unauthenticated("unauthenticated", "session requise : se connecter")

// Me répond {"email":"…"} pour la session de la requête.
func (a *AccessService) Me(w http.ResponseWriter, r *http.Request) {
	s, ok := SessionFrom(r.Context())
	if !ok {
		httpx.WriteError(w, a.log, errUnauthenticated)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"email": s.Email})
}
