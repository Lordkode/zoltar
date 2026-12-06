package sourceauth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"
)

func token(scope any) *oauth2.Token {
	tok := &oauth2.Token{AccessToken: "a"}
	if scope == nil {
		return tok.WithExtra(map[string]any{})
	}
	return tok.WithExtra(map[string]any{"scope": scope})
}

// Le droit est cherché mot à mot dans le champ scope ; absent ou d'un autre
// type, il est tenu pour non accordé.
func TestGrantsScope(t *testing.T) {
	for _, tc := range []struct {
		scope any
		want  bool
	}{
		{Scope, true},
		{"openid " + Scope + " email", true},
		{"openid email", false},
		{Scope + ".events", false},
		{"https://www.googleapis.com/auth/calendar", false},
		{"", false},
		{nil, false},
		{42, false},
	} {
		if got := GrantsScope(token(tc.scope)); got != tc.want {
			t.Errorf("scope %v : %v, %v attendu", tc.scope, got, tc.want)
		}
	}
}

// Le résumé d'une erreur d'échange ne garde que le statut et le code OAuth :
// ni le corps de la réponse, ni rien de la requête.
func TestExchangeError(t *testing.T) {
	re := &oauth2.RetrieveError{
		Response:  &http.Response{StatusCode: 400},
		Body:      []byte(`{"error":"invalid_grant","error_description":"code-secret"}`),
		ErrorCode: "invalid_grant",
	}
	got := exchangeError(re)
	if !strings.Contains(got, "400") || !strings.Contains(got, "invalid_grant") || strings.Contains(got, "code-secret") {
		t.Errorf("résumé %q", got)
	}
	if got := exchangeError(errors.New("dial tcp : refusé")); got != "dial tcp : refusé" {
		t.Errorf("erreur réseau : %q", got)
	}
}

// Le hash de session est celui de la valeur du cookie __Host-zoltar_session.
func TestSessionHash(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	if _, ok := sessionHash(r); ok {
		t.Fatal("sans cookie : hash attendu absent")
	}
	r.AddCookie(&http.Cookie{Name: "__Host-zoltar_session", Value: "valeur"}) //nolint:gosec // G124 : cookie de requête
	h, ok := sessionHash(r)
	if !ok || string(h) != string(hash("valeur")) || len(h) != 32 {
		t.Fatalf("hash %x, %v", h, ok)
	}
	if a, b := newState(), newState(); len(a) != 43 || a == b {
		t.Errorf("state %q, %q : 256 bits aléatoires attendus", a, b)
	}
}

// txnDB est une fausse base : QueryRow rend une transaction valide (consume),
// Exec compte les écritures.
type txnDB struct {
	mu      sync.Mutex
	session []byte
	created time.Time
	execs   int
}

func (d *txnDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execs++
	return pgconn.CommandTag{}, nil
}

func (d *txnDB) QueryRow(context.Context, string, ...any) pgx.Row { return txnRow{d} }

type txnRow struct{ d *txnDB }

func (r txnRow) Scan(dest ...any) error {
	*dest[0].(*pgtype.UUID) = pgtype.UUID{Bytes: uuid.NewV7(), Valid: true}
	*dest[1].(*[]byte) = r.d.session
	*dest[2].(*string) = oauth2.GenerateVerifier()
	*dest[3].(*time.Time) = r.d.created
	return nil
}

type nopCipher struct{}

func (nopCipher) Seal(plain, _ []byte) []byte { return plain }

// Un fournisseur lent ne mange pas le temps de l'écriture : l'échange est
// coupé dbTimeout avant l'échéance de la requête, répond 502, et rien n'est
// écrit.
func TestExchangeLeavesTimeForWrite(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release) // avant srv.Close, qui attend le handler
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	db := &txnDB{session: hash("session"), created: now}
	svc := New(Config{PublicURL: "https://zoltar.example.com", ClientID: "c", ClientSecret: "s",
		AuthURL: srv.URL + "/auth", TokenURL: srv.URL + "/token", HTTPClient: srv.Client()},
		db, nopCipher{}, func() time.Time { return now }, slog.New(slog.DiscardHandler))

	share := 300 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), dbTimeout+share)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "GET", CallbackPath+"?state=s&code=c", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-zoltar_session", Value: "session"}) //nolint:gosec // G124 : cookie de requête
	start := time.Now()
	_, err := svc.Callback(r)
	elapsed := time.Since(start)
	if !errors.Is(err, errProviderUnavailable) {
		t.Fatalf("erreur %v, 502 source_oauth_provider_unavailable attendue", err)
	}
	if elapsed >= dbTimeout {
		t.Errorf("échange coupé après %v : la part de l'écriture (%v) est entamée", elapsed, dbTimeout)
	}
	if ctx.Err() != nil {
		t.Error("l'échéance de la requête est atteinte : plus de temps pour écrire")
	}
	if db.execs != 0 {
		t.Errorf("%d écriture(s) après un échange coupé", db.execs)
	}
}
