package clients

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"
)

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name, raw, want string
		err             error
	}{
		{"espaces retirés", "  Client A ", "Client A", nil},
		{"tabulation et retour en bordure", "\tClient A\n", "Client A", nil},
		{"un caractère", "A", "A", nil},
		{"100 caractères", strings.Repeat("é", 100), strings.Repeat("é", 100), nil},
		{"vide", "", "", ErrNameInvalid},
		{"espaces seuls", "   ", "", ErrNameInvalid},
		{"101 caractères", strings.Repeat("a", 101), "", ErrNameInvalid},
		{"retour à la ligne", "Client\nA", "", ErrNameInvalid},
		{"tabulation", "Client\tA", "", ErrNameInvalid},
		{"contrôle C1", "Client\u0085A", "", ErrNameInvalid},
		{"nul", "Client\x00A", "", ErrNameInvalid},
		{"espace sans chasse", "Client A\u200b", "", ErrNameInvalid},
		{"BOM", "\ufeffClient A", "", ErrNameInvalid},
		{"inversion bidirectionnelle", "Client \u202eA", "", ErrNameInvalid},
		{"séparateur de ligne", "Client\u2028A", "", ErrNameInvalid},
		{"séparateur de paragraphe", "Client\u2029A", "", ErrNameInvalid},
		{"UTF-8 invalide", "Client \xff", "", ErrNameInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeName(tt.raw)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("NormalizeName(%q) = %q, %v ; %q, %v attendu", tt.raw, got, err, tt.want, tt.err)
			}
		})
	}
}

var (
	t0 = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	t1 = t0.Add(time.Hour)
)

func TestRetireAndReactivate(t *testing.T) {
	active := Client{Kind: KindClient, Name: "Client A"}
	retired, err := active.Retire(t0)
	if err != nil || retired.RetiredAt == nil || !retired.RetiredAt.Equal(t0) {
		t.Fatalf("Retire = %+v, %v", retired, err)
	}
	if active.RetiredAt != nil {
		t.Fatal("Retire a modifié le client d'origine")
	}
	// Idempotent : retired_at garde sa première valeur.
	again, err := retired.Retire(t1)
	if err != nil || !again.RetiredAt.Equal(t0) {
		t.Fatalf("second Retire = %+v, %v ; retired_at %v attendu", again, err, t0)
	}
	back, err := retired.Reactivate()
	if err != nil || back.RetiredAt != nil {
		t.Fatalf("Reactivate = %+v, %v", back, err)
	}
	if back, err = back.Reactivate(); err != nil || back.RetiredAt != nil {
		t.Fatalf("Reactivate d'un actif = %+v, %v", back, err)
	}
}

func TestPersonalImmutable(t *testing.T) {
	perso := Client{Kind: KindPersonal, Name: "Perso"}
	if got, err := perso.Retire(t0); !errors.Is(err, ErrPersonalImmutable) || got.RetiredAt != nil {
		t.Fatalf("Retire du perso = %+v, %v", got, err)
	}
	if _, err := perso.Reactivate(); !errors.Is(err, ErrPersonalImmutable) {
		t.Fatalf("Reactivate du perso = %v", err)
	}
	// Une nature inconnue n'est pas un client ordinaire : refusée aussi.
	if _, err := (Client{Kind: "autre"}).Retire(t0); !errors.Is(err, ErrPersonalImmutable) {
		t.Fatalf("Retire d'une nature inconnue = %v", err)
	}
}

// memStore est un stockage en mémoire, pour tester le service sans base.
type memStore struct {
	clients []Client
}

func (m *memStore) List(context.Context) ([]Client, error) { return slices.Clone(m.clients), nil }

func (m *memStore) Insert(_ context.Context, c Client) error {
	for _, o := range m.clients {
		if strings.EqualFold(o.Name, c.Name) {
			return ErrNameTaken
		}
	}
	m.clients = append(m.clients, c)
	return nil
}

func (m *memStore) Update(_ context.Context, id uuid.UUID, change func(Client) (Client, error)) (Client, error) {
	for i, c := range m.clients {
		if c.ID != id {
			continue
		}
		next, err := change(c)
		if err != nil {
			return Client{}, err
		}
		m.clients[i] = next
		return next, nil
	}
	return Client{}, ErrNotFound
}

// fixedIDs renvoie des identifiants successifs.
func fixedIDs(ids ...uuid.UUID) func() uuid.UUID {
	return func() uuid.UUID {
		id := ids[0]
		ids = ids[1:]
		return id
	}
}

func TestServiceDeclare(t *testing.T) {
	id := uuid.MustParse("01938a2b-0000-7000-8000-000000000042")
	store := &memStore{}
	now := time.Date(2026, 12, 5, 10, 0, 0, 123456789, time.FixedZone("CET", 3600))
	s := New(store, func() time.Time { return now }, fixedIDs(id))
	c, err := s.Declare(t.Context(), "  Client A ")
	if err != nil {
		t.Fatal(err)
	}
	want := now.UTC().Truncate(time.Microsecond)
	if c.ID != id || c.Kind != KindClient || c.Name != "Client A" || c.RetiredAt != nil ||
		!c.CreatedAt.Equal(want) || c.CreatedAt.Location() != time.UTC || c.CreatedAt.Nanosecond() != 123456000 {
		t.Fatalf("Declare = %+v", c)
	}
	if _, err := s.Declare(t.Context(), "   "); !errors.Is(err, ErrNameInvalid) {
		t.Fatalf("nom vide : %v", err)
	}
	if len(store.clients) != 1 {
		t.Fatalf("%d clients stockés, 1 attendu", len(store.clients))
	}
}

func TestServiceRetireReactivate(t *testing.T) {
	id := uuid.MustParse("01938a2b-0000-7000-8000-000000000042")
	persoID := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	store := &memStore{clients: []Client{{ID: persoID, Kind: KindPersonal, Name: "Perso", CreatedAt: t0}}}
	now := t0
	s := New(store, func() time.Time { return now }, fixedIDs(id))
	if _, err := s.Declare(t.Context(), "Client A"); err != nil {
		t.Fatal(err)
	}
	c, err := s.Retire(t.Context(), id)
	if err != nil || c.RetiredAt == nil || !c.RetiredAt.Equal(t0) {
		t.Fatalf("Retire = %+v, %v", c, err)
	}
	now = t1
	if c, err = s.Retire(t.Context(), id); err != nil || !c.RetiredAt.Equal(t0) {
		t.Fatalf("second Retire = %+v, %v ; retired_at %v attendu", c, err, t0)
	}
	if c, err = s.Reactivate(t.Context(), id); err != nil || c.RetiredAt != nil {
		t.Fatalf("Reactivate = %+v, %v", c, err)
	}
	for _, op := range []func(context.Context, uuid.UUID) (Client, error){s.Retire, s.Reactivate} {
		if _, err := op(t.Context(), persoID); !errors.Is(err, ErrPersonalImmutable) {
			t.Fatalf("perso : %v", err)
		}
		if _, err := op(t.Context(), uuid.MustParse("01938a2b-0000-7000-8000-0000000000ff")); !errors.Is(err, ErrNotFound) {
			t.Fatalf("inconnu : %v", err)
		}
	}
	if store.clients[0].RetiredAt != nil {
		t.Fatal("le perso a été retiré")
	}
}
