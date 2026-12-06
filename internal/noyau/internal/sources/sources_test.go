package sources

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"
)

func TestNormalizeLabel(t *testing.T) {
	tests := []struct {
		name, raw, want string
		err             error
	}{
		{"espaces retirés", "  Agenda perso ", "Agenda perso", nil},
		{"un caractère", "A", "A", nil},
		{"100 caractères", strings.Repeat("é", 100), strings.Repeat("é", 100), nil},
		{"vide", "", "", ErrInvalid},
		{"espaces seuls", "   ", "", ErrInvalid},
		{"101 caractères", strings.Repeat("a", 101), "", ErrInvalid},
		{"retour à la ligne", "Agenda\nperso", "", ErrInvalid},
		{"espace sans chasse", "Agenda\u200b", "", ErrInvalid},
		{"inversion bidirectionnelle", "Agenda \u202eA", "", ErrInvalid},
		{"séparateur de ligne", "Agenda\u2028A", "", ErrInvalid},
		{"UTF-8 invalide", "Agenda \xff", "", ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeLabel(tt.raw)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("NormalizeLabel(%q) = %q, %v ; %q, %v attendu", tt.raw, got, err, tt.want, tt.err)
			}
		})
	}
}

// memStore est un stockage en mémoire ; err, si posée, est renvoyée par
// Insert (client introuvable ou retiré).
type memStore struct {
	list []Source
	err  error
}

func (m *memStore) List(context.Context) ([]Source, error) { return m.list, nil }

func (m *memStore) Get(_ context.Context, id uuid.UUID) (Source, error) {
	for _, s := range m.list {
		if s.ID == id {
			return s, nil
		}
	}
	return Source{}, ErrNotFound
}

func (m *memStore) Insert(_ context.Context, s Source) error {
	if m.err != nil {
		return m.err
	}
	m.list = append(m.list, s)
	return nil
}

func (m *memStore) SetEnabled(_ context.Context, id uuid.UUID, enabled bool) (Source, error) {
	for i := range m.list {
		if m.list[i].ID == id {
			m.list[i].Enabled = enabled
			return m.list[i], nil
		}
	}
	return Source{}, ErrNotFound
}

var (
	srcID    = uuid.MustParse("01900000-0000-7000-8000-000000000042")
	clientID = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	instant  = time.Date(2026, 12, 6, 9, 0, 0, 123456789, time.FixedZone("Cotonou", 3600))
)

func newService(store Store) *Service {
	return New(store, func() time.Time { return instant }, func() uuid.UUID { return srcID })
}

// Déclarer : identifiant et horloge injectés, libellé normalisé, active et
// jamais connectée.
func TestDeclare(t *testing.T) {
	store := &memStore{}
	s, err := newService(store).Declare(t.Context(), clientID, KindGoogleCalendar, "  Agenda perso ")
	if err != nil {
		t.Fatal(err)
	}
	want := instant.UTC().Truncate(time.Microsecond)
	if s.ID != srcID || s.ClientID != clientID || s.Kind != KindGoogleCalendar || s.Label != "Agenda perso" ||
		!s.Enabled || s.Connected() || !s.CreatedAt.Equal(want) || s.CreatedAt.Location() != time.UTC {
		t.Fatalf("source déclarée : %+v", s)
	}
	if len(store.list) != 1 || store.list[0] != s {
		t.Fatalf("stockage : %+v", store.list)
	}
}

// Sorte inconnue ou libellé invalide : rien n'est stocké ; les erreurs du
// stockage (client introuvable ou retiré) remontent telles quelles.
func TestDeclareRejects(t *testing.T) {
	for _, tc := range []struct {
		name, kind, label string
		storeErr, want    error
	}{
		{"sorte inconnue", "outlook", "Agenda", nil, ErrInvalid},
		{"sorte vide", "", "Agenda", nil, ErrInvalid},
		{"libellé vide", "google_calendar", " ", nil, ErrInvalid},
		{"libellé trop long", "google_calendar", strings.Repeat("a", 101), nil, ErrInvalid},
		{"client introuvable", "google_calendar", "Agenda", ErrClientNotFound, ErrClientNotFound},
		{"client retiré", "google_calendar", "Agenda", ErrClientRetired, ErrClientRetired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &memStore{err: tc.storeErr}
			_, err := newService(store).Declare(t.Context(), clientID, Kind(tc.kind), tc.label)
			if !errors.Is(err, tc.want) || len(store.list) != 0 {
				t.Fatalf("erreur %v, %v attendue ; stockage %+v", err, tc.want, store.list)
			}
		})
	}
}

func TestSetEnabled(t *testing.T) {
	store := &memStore{list: []Source{{ID: srcID, Enabled: true}}}
	svc := newService(store)
	s, err := svc.SetEnabled(t.Context(), srcID, false)
	if err != nil || s.Enabled {
		t.Fatalf("désactiver : %+v, %v", s, err)
	}
	if s, err = svc.SetEnabled(t.Context(), srcID, true); err != nil || !s.Enabled {
		t.Fatalf("réactiver : %+v, %v", s, err)
	}
	if _, err := svc.SetEnabled(t.Context(), clientID, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("source inconnue : %v", err)
	}
}
