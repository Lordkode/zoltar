package noyau

import (
	"context"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Lordkode/zoltar/internal/noyau/internal/admin"
	"github.com/Lordkode/zoltar/internal/noyau/internal/sourceauth"
	"github.com/Lordkode/zoltar/internal/noyau/internal/sources"
	"github.com/Lordkode/zoltar/internal/noyau/internal/sourcesdb"
)

// SourceGoogleCalendar est le flag du connecteur Google Agenda (story 2.1),
// premier flag du noyau, créé désactivé par la migration 0005. Désactivé, le
// lancement et le retour de la connexion OAuth d'une source répondent 404
// feature_disabled.
const SourceGoogleCalendar Flag = "source_google_calendar"

// SourceCallbackBudget borne le retour de connexion d'une source
// (GET /api/admin/sources/oauth/callback) après la chaîne /api : transaction,
// échange avec le fournisseur, chiffrement et écriture du jeton.
const SourceCallbackBudget = sourceauth.CallbackBudget

// SourcesConfig est la configuration du client OAuth des sources, distinct
// de celui de la connexion.
type SourcesConfig struct {
	PublicURL    string // ZOLTAR_PUBLIC_URL, sans « / » final
	ClientID     string // ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID
	ClientSecret string // ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET
	AuthURL      string
	TokenURL     string
	// HTTPClient joint le fournisseur ; nil : client avec un délai de 5 s.
	HTTPClient *http.Client
}

// SourcesDB est l'accès à la base des sources : *pgxpool.Pool convient.
type SourcesDB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// TokenCipher chiffre les jetons des sources : *crypto.TokenCipher
// (platform/crypto) convient. Le jeton ne sort jamais du noyau.
type TokenCipher interface {
	Seal(plain, aad []byte) []byte
	Open(ct, aad []byte) ([]byte, error)
}

// SourcesService porte les sources du noyau (story 2.1) : leur
// administration et leur connexion OAuth, dont le jeton chiffré ne sort
// jamais du noyau.
type SourcesService struct {
	http     *admin.Sources
	start    http.Handler
	callback http.Handler
}

// NewSources construit les sources du noyau. flags sert au contrôle de
// SourceGoogleCalendar ; cipher chiffre les jetons ; now est l'horloge et
// newID le générateur d'UUIDv7 (uuid.NewV7 en production), tous deux
// injectés. Aucun appel réseau.
func NewSources(db SourcesDB, flags Flags, cipher TokenCipher, cfg SourcesConfig, now func() time.Time,
	newID func() uuid.UUID, log *slog.Logger) *SourcesService {
	auth := sourceauth.New(sourceauth.Config{
		PublicURL:    cfg.PublicURL,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		AuthURL:      cfg.AuthURL,
		TokenURL:     cfg.TokenURL,
		HTTPClient:   cfg.HTTPClient,
	}, db, cipher, now, log)
	h := admin.NewSources(sources.New(sourcesdb.New(db), now, newID), auth, SourceCallbackBudget, log)
	return &SourcesService{
		http:     h,
		start:    RequireFlag(flags, SourceGoogleCalendar, log, http.HandlerFunc(h.StartOAuth)),
		callback: RequireFlag(flags, SourceGoogleCalendar, log, http.HandlerFunc(h.OAuthCallback)),
	}
}

// ListSources : GET /api/admin/sources.
func (s *SourcesService) ListSources(w http.ResponseWriter, r *http.Request) { s.http.List(w, r) }

// DeclareSource : POST /api/admin/sources.
func (s *SourcesService) DeclareSource(w http.ResponseWriter, r *http.Request) { s.http.Declare(w, r) }

// EnableSource : POST /api/admin/sources/{id}/enable.
func (s *SourcesService) EnableSource(w http.ResponseWriter, r *http.Request) { s.http.Enable(w, r) }

// DisableSource : POST /api/admin/sources/{id}/disable.
func (s *SourcesService) DisableSource(w http.ResponseWriter, r *http.Request) { s.http.Disable(w, r) }

// StartSourceOAuth : GET /api/admin/sources/{id}/oauth/start, derrière
// SourceGoogleCalendar (404 feature_disabled).
func (s *SourcesService) StartSourceOAuth(w http.ResponseWriter, r *http.Request) {
	s.start.ServeHTTP(w, r)
}

// SourceOAuthCallback : GET /api/admin/sources/oauth/callback, derrière
// SourceGoogleCalendar aussi : flag désactivé entre lancement et retour, la
// transaction n'est pas consommée (elle expire) et rien n'est stocké.
func (s *SourcesService) SourceOAuthCallback(w http.ResponseWriter, r *http.Request) {
	s.callback.ServeHTTP(w, r)
}
