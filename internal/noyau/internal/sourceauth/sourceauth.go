// Package sourceauth connecte une source à son fournisseur par OAuth (story
// 2.1, AD-18, AD-22), sur le modèle de la connexion (access) :
//
//   - Lancement : une transaction (state et vérificateur PKCE) est enregistrée
//     dans noyau.source_oauth_transactions, repérée par le SHA-256 du state et
//     liée par le SHA-256 du cookie de session à la session qui l'a lancée ;
//     le navigateur part chez Google avec le seul droit calendar.readonly,
//     access_type=offline et prompt=consent (un jeton de rafraîchissement à
//     chaque connexion).
//   - Retour : la transaction est consommée (usage unique, 10 min), la session
//     doit être la même, le code est échangé avec le vérificateur PKCE ; le
//     jeton doit porter calendar.readonly et un jeton de rafraîchissement.
//     L'oauth2.Token est alors sérialisé en JSON, chiffré avec l'id de la
//     source en données associées, et remplace l'éventuel jeton précédent.
//
// Ni cookie de transaction ni nonce : le state (256 bits) repère la
// transaction et la session la lie à l'utilisateur. Pas d'OIDC, aucun ID
// token. Aucun jeton, code, state ni vérificateur n'est journalisé ni
// renvoyé. Le rafraîchissement du jeton est l'affaire de la story 2.2.
// L'horloge est injectée : aucune date ne vient de time.Now ni de now() SQL.
package sourceauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"

	"github.com/Lordkode/zoltar/internal/noyau/internal/access"
	"github.com/Lordkode/zoltar/internal/noyau/internal/sources"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// TransactionTTL est la durée de vie d'une transaction de connexion.
const TransactionTTL = 10 * time.Minute

// CallbackPath est le chemin de retour, fixe : Google n'accepte que des URI
// déclarées à l'avance, une par source est impossible. L'id de la source
// vient de la transaction.
const CallbackPath = "/api/admin/sources/oauth/callback"

// CallbackBudget borne tout le retour après la chaîne /api : transaction,
// échange du code, chiffrement et écriture du jeton, relecture de la source.
const CallbackBudget = 5 * time.Second

// Scope est le seul droit demandé : lecture seule de l'agenda.
const Scope = "https://www.googleapis.com/auth/calendar.readonly"

// dbTimeout borne chaque requête en base.
const dbTimeout = httpx.DBTimeout

// stateBytes est la taille du state : 256 bits.
const stateBytes = 32

// Erreurs de la connexion d'une source (matrice de la story 2.1).
var (
	errStateInvalid = httpx.BadRequest("source_oauth_state_invalid",
		"connexion de la source invalide ou déjà utilisée : la relancer")
	errExpired = httpx.BadRequest("source_oauth_expired",
		"connexion de la source expirée (plus de 10 minutes) : la relancer")
	errDenied = httpx.BadRequest("source_oauth_denied",
		"accès refusé chez le fournisseur : rien n'est enregistré")
	errScopeMissing = httpx.BadRequest("source_oauth_scope_missing",
		"droit de lecture de l'agenda non accordé, ou accès hors ligne absent : relancer et cocher le droit demandé")
	errProviderUnavailable = httpx.BadGateway("source_oauth_provider_unavailable",
		"fournisseur injoignable ou réponse refusée : relancer la connexion plus tard")
)

// DB est l'accès à la base : *pgxpool.Pool convient.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Cipher chiffre le jeton : *crypto.TokenCipher convient.
type Cipher interface {
	Seal(plain, aad []byte) []byte
}

// Config est la configuration du client OAuth des sources.
type Config struct {
	PublicURL    string // sans « / » final
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	// HTTPClient joint le fournisseur ; nil : un client avec un délai de
	// CallbackBudget.
	HTTPClient *http.Client
}

// Service porte le lancement et le retour.
type Service struct {
	db     DB
	cipher Cipher
	now    func() time.Time
	log    *slog.Logger
	oauth  *oauth2.Config
	client *http.Client
}

// New construit le service. Aucun appel réseau.
func New(cfg Config, db DB, cipher Cipher, now func() time.Time, log *slog.Logger) *Service {
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: CallbackBudget}
	}
	return &Service{
		db:     db,
		cipher: cipher,
		now:    now,
		log:    log,
		client: client,
		oauth: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Endpoint: oauth2.Endpoint{
				AuthURL:   cfg.AuthURL,
				TokenURL:  cfg.TokenURL,
				AuthStyle: oauth2.AuthStyleInParams,
			},
			RedirectURL: cfg.PublicURL + CallbackPath,
			Scopes:      []string{Scope},
		},
	}
}

// Start enregistre une transaction pour la source id et renvoie l'URL du
// fournisseur vers laquelle rediriger. sources.ErrNotFound si la source
// n'existe pas ; toute autre erreur non typée est une panne de base.
func (s *Service) Start(r *http.Request, id uuid.UUID) (string, error) {
	session, ok := sessionHash(r)
	if !ok {
		return "", httpx.ErrUnauthenticated // la chaîne /api l'a déjà exigée
	}
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	now := s.now().UTC()
	if _, err := s.db.Exec(ctx, `DELETE FROM noyau.source_oauth_transactions WHERE created_at <= $1`,
		now.Add(-TransactionTTL)); err != nil {
		return "", fmt.Errorf("purge des transactions de source : %w", err)
	}
	state := newState()
	verifier := oauth2.GenerateVerifier()
	tag, err := s.db.Exec(ctx,
		`INSERT INTO noyau.source_oauth_transactions (state_hash, source_id, session_hash, code_verifier, created_at)
		 SELECT $1, id, $3, $4, $5 FROM noyau.sources WHERE id = $2`,
		hash(state), pgUUID(id), session, verifier, now)
	if err != nil {
		return "", fmt.Errorf("création de la transaction de source : %w", err)
	}
	if tag.RowsAffected() == 0 {
		return "", sources.ErrNotFound
	}
	s.log.Info("connexion de source lancée", "source_id", id.String())
	return s.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("prompt", "consent")), nil
}

// Callback traite le retour du fournisseur et renvoie l'id de la source
// connectée. La transaction est consommée dès l'entrée, réussite ou non ;
// rien n'est stocké sur une erreur. Les erreurs typées sont à répondre telles
// quelles ; les autres sont des pannes de base.
func (s *Service) Callback(r *http.Request) (uuid.UUID, error) {
	q := r.URL.Query()
	var (
		t     transaction
		found bool
	)
	if state := q.Get("state"); state != "" {
		ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
		var err error
		t, found, err = s.consume(ctx, hash(state))
		cancel()
		if err != nil {
			return uuid.UUID{}, err
		}
	}
	// La transaction et la session passent avant le paramètre error : une
	// navigation tierce vers le retour n'obtient que source_oauth_state_invalid.
	session, ok := sessionHash(r)
	if !found || !ok || subtle.ConstantTimeCompare(session, t.sessionHash) != 1 {
		s.log.Warn("connexion de source refusée : transaction absente, inconnue ou d'une autre session")
		return uuid.UUID{}, errStateInvalid
	}
	log := s.log.With("source_id", t.sourceID.String())
	if e := q.Get("error"); e != "" {
		// Le paramètre error est une valeur courte de la RFC 6749 (access_denied…).
		log.Warn("connexion de source refusée chez le fournisseur", "provider_error", truncate(e, 64))
		return uuid.UUID{}, errDenied
	}
	now := s.now().UTC()
	if !now.Before(t.createdAt.Add(TransactionTTL)) {
		log.Warn("connexion de source refusée : transaction expirée")
		return uuid.UUID{}, errExpired
	}
	code := q.Get("code")
	if code == "" {
		log.Warn("connexion de source refusée : code absent")
		return uuid.UUID{}, errStateInvalid
	}

	// L'échange laisse dbTimeout avant l'échéance de la requête : le jeton
	// émis par le fournisseur (la transaction est déjà consommée) doit
	// pouvoir être écrit, et la source relue. Un échange coupé reste 502.
	ctx := r.Context()
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-dbTimeout))
		defer cancel()
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, s.client)
	tok, err := s.oauth.Exchange(ctx, code, oauth2.VerifierOption(t.verifier))
	if err != nil {
		log.Warn("échange du code de source en échec", "err", exchangeError(err))
		return uuid.UUID{}, errProviderUnavailable
	}
	if !GrantsScope(tok) || tok.RefreshToken == "" {
		log.Warn("connexion de source refusée : droit ou jeton de rafraîchissement absent",
			"scope_granted", GrantsScope(tok), "refresh_token", tok.RefreshToken != "")
		return uuid.UUID{}, errScopeMissing
	}
	// Échéance recalculée sur l'horloge injectée (oauth2 la tire de time.Now).
	if tok.ExpiresIn > 0 {
		tok.Expiry = now.Add(time.Duration(tok.ExpiresIn) * time.Second)
	}
	plain, err := json.Marshal(tok) //nolint:gosec // G117 : sérialisé pour être chiffré aussitôt, jamais écrit en clair
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("sérialisation du jeton : %w", err)
	}
	sealed := s.cipher.Seal(plain, t.sourceID[:])
	clear(plain)

	dbCtx, dbCancel := context.WithTimeout(r.Context(), dbTimeout)
	defer dbCancel()
	if _, err := s.db.Exec(dbCtx,
		`INSERT INTO noyau.source_tokens (source_id, ciphertext, connected_at) VALUES ($1, $2, $3)
		 ON CONFLICT (source_id) DO UPDATE SET ciphertext = EXCLUDED.ciphertext, connected_at = EXCLUDED.connected_at`,
		pgUUID(t.sourceID), sealed, now); err != nil {
		return uuid.UUID{}, fmt.Errorf("écriture du jeton de source : %w", err)
	}
	log.Info("source connectée")
	return t.sourceID, nil
}

// GrantsScope dit si la réponse de jeton accorde Scope. Google renvoie
// toujours le champ scope ; absent, le droit est tenu pour non accordé.
func GrantsScope(tok *oauth2.Token) bool {
	granted, _ := tok.Extra("scope").(string)
	return slices.Contains(strings.Fields(granted), Scope)
}

// transaction est une ligne de noyau.source_oauth_transactions.
type transaction struct {
	sourceID    uuid.UUID
	sessionHash []byte
	verifier    string
	createdAt   time.Time
}

// consume supprime la transaction et la renvoie : usage unique, atomique.
// found est faux si elle n'existe pas (inconnue ou déjà utilisée).
func (s *Service) consume(ctx context.Context, stateHash []byte) (t transaction, found bool, err error) {
	var id pgtype.UUID
	err = s.db.QueryRow(ctx,
		`DELETE FROM noyau.source_oauth_transactions WHERE state_hash = $1
		 RETURNING source_id, session_hash, code_verifier, created_at`, stateHash).
		Scan(&id, &t.sessionHash, &t.verifier, &t.createdAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return transaction{}, false, nil
	case err != nil:
		return transaction{}, false, fmt.Errorf("lecture de la transaction de source : %w", err)
	}
	t.sourceID = id.Bytes
	return t, true, nil
}

// sessionHash renvoie le SHA-256 de la valeur du cookie de session, la forme
// sous laquelle la base le connaît.
func sessionHash(r *http.Request) ([]byte, bool) {
	c, err := r.Cookie(access.SessionCookie)
	if err != nil || c.Value == "" {
		return nil, false
	}
	return hash(c.Value), true
}

func hash(v string) []byte {
	sum := sha256.Sum256([]byte(v))
	return sum[:]
}

// newState tire un state aléatoire de 256 bits, encodé pour une URL.
// crypto/rand.Read ne renvoie jamais d'erreur (Go ≥ 1.24).
func newState() string {
	b := make([]byte, stateBytes)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// exchangeError résume une erreur d'échange sans rien qui vienne de la
// requête (le code n'y figure jamais) : pour une réponse d'erreur du
// fournisseur, seuls le statut HTTP et le code d'erreur OAuth sont gardés.
func exchangeError(err error) string {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		status := 0
		if re.Response != nil {
			status = re.Response.StatusCode
		}
		return fmt.Sprintf("réponse HTTP %d du fournisseur, erreur %q", status, truncate(re.ErrorCode, 64))
	}
	return err.Error()
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
