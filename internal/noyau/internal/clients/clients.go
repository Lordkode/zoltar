// Package clients est le domaine des clients du noyau (story 1.5, FR-1,
// AD-26) : on déclare un client par son nom, on le retire et on le réactive,
// sans toucher au code. Le contexte perso est un client de kind « personal »,
// créé par migration, ni retirable ni réactivable.
//
// Go pur (AD-3) : ni net/http, ni pgx, ni platform. L'horloge et le
// générateur d'identifiants sont injectés ; time.Now et uuid.NewV7 n'y sont
// jamais appelés. Le stockage est un port (Store), implémenté par clientsdb.
package clients

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"
)

// Kind est la nature d'un client.
type Kind string

// Natures reconnues (contrainte CHECK de noyau.clients).
const (
	KindPersonal Kind = "personal"
	KindClient   Kind = "client"
)

// MaxNameLen est la longueur maximale d'un nom, en caractères.
const MaxNameLen = 100

// Client est un client, ou le contexte perso.
type Client struct {
	ID        uuid.UUID
	Kind      Kind
	Name      string
	CreatedAt time.Time
	RetiredAt *time.Time // nil : actif
}

// Erreurs du domaine, traduites en codes HTTP par l'adaptateur admin.
var (
	ErrNameInvalid       = errors.New("nom de client invalide")
	ErrNameTaken         = errors.New("nom de client déjà pris")
	ErrPersonalImmutable = errors.New("le contexte perso ne se retire ni ne se réactive")
	ErrNotFound          = errors.New("client introuvable")
)

// NormalizeName retire les espaces de début et de fin, puis vérifie le nom :
// de 1 à MaxNameLen caractères, en UTF-8 valide, sans caractère de contrôle
// (Cc), de format (Cf : espace sans chasse, BOM, inversion bidirectionnelle…)
// ni séparateur de ligne ou de paragraphe (Zl, Zp). Ces caractères invisibles
// permettraient de contourner l'unicité des noms.
func NormalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxNameLen {
		return "", ErrNameInvalid
	}
	for _, r := range name {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return "", ErrNameInvalid
		}
	}
	return name, nil
}

// Retire renvoie le client retiré à l'instant at. Déjà retiré : inchangé,
// retired_at garde sa première valeur. Le contexte perso est refusé.
func (c Client) Retire(at time.Time) (Client, error) {
	if c.Kind != KindClient {
		return c, ErrPersonalImmutable
	}
	if c.RetiredAt == nil {
		c.RetiredAt = &at
	}
	return c, nil
}

// Reactivate renvoie le client actif. Déjà actif : inchangé. Le contexte
// perso est refusé.
func (c Client) Reactivate() (Client, error) {
	if c.Kind != KindClient {
		return c, ErrPersonalImmutable
	}
	c.RetiredAt = nil
	return c, nil
}

// Store est le port de stockage des clients.
type Store interface {
	// List renvoie tous les clients, retirés compris : le contexte perso
	// d'abord, puis par nom sans tenir compte de la casse.
	List(ctx context.Context) ([]Client, error)
	// Insert enregistre un nouveau client ; ErrNameTaken si le nom est pris.
	Insert(ctx context.Context, c Client) error
	// Update lit le client id, lui applique change et enregistre le
	// résultat, de façon atomique ; ErrNotFound s'il n'existe pas. Une erreur
	// de change est renvoyée telle quelle, sans rien enregistrer.
	Update(ctx context.Context, id uuid.UUID, change func(Client) (Client, error)) (Client, error)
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

// instant renvoie l'heure de l'horloge, en UTC et à la microseconde : la
// précision de timestamptz, pour que la valeur renvoyée soit celle stockée.
func (s *Service) instant() time.Time { return s.now().UTC().Truncate(time.Microsecond) }

// List renvoie tous les clients, retirés compris.
func (s *Service) List(ctx context.Context) ([]Client, error) { return s.store.List(ctx) }

// Declare crée un client actif à partir de son nom.
func (s *Service) Declare(ctx context.Context, rawName string) (Client, error) {
	name, err := NormalizeName(rawName)
	if err != nil {
		return Client{}, err
	}
	c := Client{ID: s.newID(), Kind: KindClient, Name: name, CreatedAt: s.instant()}
	if err := s.store.Insert(ctx, c); err != nil {
		return Client{}, err
	}
	return c, nil
}

// Retire retire le client id (idempotent).
func (s *Service) Retire(ctx context.Context, id uuid.UUID) (Client, error) {
	at := s.instant()
	return s.store.Update(ctx, id, func(c Client) (Client, error) { return c.Retire(at) })
}

// Reactivate réactive le client id (idempotent).
func (s *Service) Reactivate(ctx context.Context, id uuid.UUID) (Client, error) {
	return s.store.Update(ctx, id, Client.Reactivate)
}
