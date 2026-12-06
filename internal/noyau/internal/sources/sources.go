// Package sources est le domaine des sources du noyau (story 2.1, FR-2) : une
// source est rattachée à un client (le contexte perso en est un), d'une sorte
// donnée (google_calendar) ; plusieurs sources d'une même sorte sont
// possibles. Elle se désactive et se réactive sans perdre son jeton, et n'est
// jamais effacée ici. La connexion OAuth et le jeton chiffré vivent dans
// sourceauth : ce domaine ne voit que l'instant de connexion.
//
// Go pur (AD-3) : ni net/http, ni pgx, ni platform. L'horloge et le
// générateur d'identifiants sont injectés ; time.Now et uuid.NewV7 n'y sont
// jamais appelés. Le stockage est un port (Store), implémenté par sourcesdb.
package sources

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"
)

// Kind est la sorte d'une source.
type Kind string

// Sortes reconnues (contrainte CHECK de noyau.sources).
const (
	KindGoogleCalendar Kind = "google_calendar"
)

// Valid dit si la sorte est reconnue.
func (k Kind) Valid() bool { return k == KindGoogleCalendar }

// MaxLabelLen est la longueur maximale d'un libellé, en caractères.
const MaxLabelLen = 100

// Source est une source déclarée.
type Source struct {
	ID          uuid.UUID
	ClientID    uuid.UUID
	Kind        Kind
	Label       string
	Enabled     bool
	CreatedAt   time.Time
	ConnectedAt *time.Time // nil : jamais connectée
}

// Connected dit si la source a un jeton.
func (s Source) Connected() bool { return s.ConnectedAt != nil }

// Erreurs du domaine, traduites en codes HTTP par l'adaptateur admin.
var (
	ErrInvalid        = errors.New("source invalide")
	ErrNotFound       = errors.New("source introuvable")
	ErrClientNotFound = errors.New("client introuvable")
	ErrClientRetired  = errors.New("client retiré")
)

// NormalizeLabel retire les espaces de début et de fin, puis vérifie le
// libellé comme clients.NormalizeName vérifie un nom : de 1 à MaxLabelLen
// caractères, en UTF-8 valide, sans caractère de contrôle (Cc), de format
// (Cf) ni séparateur de ligne ou de paragraphe (Zl, Zp).
func NormalizeLabel(raw string) (string, error) {
	label := strings.TrimSpace(raw)
	if label == "" || !utf8.ValidString(label) || utf8.RuneCountInString(label) > MaxLabelLen {
		return "", ErrInvalid
	}
	for _, r := range label {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return "", ErrInvalid
		}
	}
	return label, nil
}

// Store est le port de stockage des sources.
type Store interface {
	// List renvoie toutes les sources, par date de création.
	List(ctx context.Context) ([]Source, error)
	// Get renvoie la source id ; ErrNotFound si elle n'existe pas.
	Get(ctx context.Context, id uuid.UUID) (Source, error)
	// Insert enregistre une nouvelle source, après avoir vérifié son client
	// dans la même transaction : ErrClientNotFound s'il n'existe pas,
	// ErrClientRetired s'il est retiré.
	Insert(ctx context.Context, s Source) error
	// SetEnabled active ou désactive la source id, sans toucher à son jeton ;
	// ErrNotFound si elle n'existe pas.
	SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) (Source, error)
}

// Service applique les règles du domaine sur le stockage.
type Service struct {
	store Store
	now   func() time.Time
	newID func() uuid.UUID
}

// New construit le service. now est l'horloge, newID le générateur
// d'UUIDv7 : tous deux injectés.
func New(store Store, now func() time.Time, newID func() uuid.UUID) *Service {
	return &Service{store: store, now: now, newID: newID}
}

// List renvoie toutes les sources.
func (s *Service) List(ctx context.Context) ([]Source, error) { return s.store.List(ctx) }

// Get renvoie la source id.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Source, error) { return s.store.Get(ctx, id) }

// Declare crée une source active, jamais connectée, rattachée au client
// clientID. Sorte inconnue ou libellé invalide : ErrInvalid.
func (s *Service) Declare(ctx context.Context, clientID uuid.UUID, kind Kind, rawLabel string) (Source, error) {
	if !kind.Valid() {
		return Source{}, ErrInvalid
	}
	label, err := NormalizeLabel(rawLabel)
	if err != nil {
		return Source{}, err
	}
	src := Source{
		ID: s.newID(), ClientID: clientID, Kind: kind, Label: label, Enabled: true,
		// UTC et à la microseconde : la précision de timestamptz, pour que la
		// valeur renvoyée soit celle stockée.
		CreatedAt: s.now().UTC().Truncate(time.Microsecond),
	}
	if err := s.store.Insert(ctx, src); err != nil {
		return Source{}, err
	}
	return src, nil
}

// SetEnabled active ou désactive la source id (idempotent) ; son jeton est
// gardé.
func (s *Service) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) (Source, error) {
	return s.store.SetEnabled(ctx, id, enabled)
}
