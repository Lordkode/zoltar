package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func do(t *testing.T, h http.Handler, method, path string) (int, map[string]string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	var body map[string]string
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s %s : corps non JSON : %q", method, path, rec.Body.String())
		}
	}
	return rec.Code, body
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestHealthzIgnoresDatabase(t *testing.T) {
	h := NewHandler("staging", fakeDB{err: errors.New("down")}, quiet)
	if code, _ := do(t, h, "GET", "/healthz"); code != http.StatusOK {
		t.Fatalf("/healthz = %d, attendu 200 même base coupée", code)
	}
}

func TestReadyz(t *testing.T) {
	if code, _ := do(t, NewHandler("staging", fakeDB{}, quiet), "GET", "/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz base OK = %d, attendu 200", code)
	}
	code, body := do(t, NewHandler("staging", fakeDB{err: errors.New("down")}, quiet), "GET", "/readyz")
	if code != http.StatusServiceUnavailable || body["database"] != "down" {
		t.Fatalf("/readyz base coupée = %d %v, attendu 503 database=down", code, body)
	}
}

func TestVersion(t *testing.T) {
	code, body := do(t, NewHandler("prod", fakeDB{}, quiet), "GET", "/version")
	if code != http.StatusOK || body["env"] != "prod" || body["tree"] == "" {
		t.Fatalf("/version = %d %v", code, body)
	}
}

func TestMethodAndPath(t *testing.T) {
	h := NewHandler("staging", fakeDB{}, quiet)
	// Réponses d'erreur du routeur standard : texte brut, pas JSON.
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"POST", "/healthz", http.StatusMethodNotAllowed},
		{"GET", "/inconnu", http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s = %d, attendu %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}
