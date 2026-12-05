package noyau

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSessionContext(t *testing.T) {
	if _, ok := SessionFrom(t.Context()); ok {
		t.Fatal("session trouvée dans un contexte vide")
	}
	ctx := WithSession(t.Context(), Session{Email: "moi@example.com"})
	if s, ok := SessionFrom(ctx); !ok || s.Email != "moi@example.com" {
		t.Fatalf("SessionFrom = %+v %v", s, ok)
	}
}

// Me sans session dans le contexte (montage oublié derrière la chaîne) : 401.
func TestMeWithoutSession(t *testing.T) {
	a := NewAccess(AccessConfig{}, nil, nil, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	a.Me(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/me", nil))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"unauthenticated"`) {
		t.Fatalf("= %d %q, 401 unauthenticated attendu", rec.Code, rec.Body.String())
	}
}

func TestMeWithSession(t *testing.T) {
	a := NewAccess(AccessConfig{}, nil, nil, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(WithSession(t.Context(), Session{Email: "moi@example.com"}), "GET", "/api/me", nil)
	a.Me(rec, r)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"email":"moi@example.com"}` {
		t.Fatalf("= %d %q", rec.Code, rec.Body.String())
	}
}
