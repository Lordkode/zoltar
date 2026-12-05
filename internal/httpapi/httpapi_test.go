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

// fakeSchema renvoie une version (ou une erreur) et compte les lectures.
type fakeSchema struct {
	version int
	err     error
	reads   int
}

func (f *fakeSchema) SchemaVersion(context.Context) (int, error) {
	f.reads++
	return f.version, f.err
}

const minSchema = 3

func current() *fakeSchema { return &fakeSchema{version: minSchema} }

func do(t *testing.T, h http.Handler, method, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	var body map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s %s : corps non JSON : %q", method, path, rec.Body.String())
		}
	}
	return rec.Code, body
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestHealthzIgnoresDatabase(t *testing.T) {
	h := NewHandler("staging", fakeDB{err: errors.New("down")}, current(), minSchema, quiet)
	if code, _ := do(t, h, "GET", "/healthz"); code != http.StatusOK {
		t.Fatalf("/healthz = %d, attendu 200 même base coupée", code)
	}
}

func TestReadyz(t *testing.T) {
	if code, _ := do(t, NewHandler("staging", fakeDB{}, current(), minSchema, quiet), "GET", "/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz base OK = %d, attendu 200", code)
	}
	code, body := do(t, NewHandler("staging", fakeDB{err: errors.New("down")}, current(), minSchema, quiet), "GET", "/readyz")
	if code != http.StatusServiceUnavailable || body["database"] != "down" {
		t.Fatalf("/readyz base coupée = %d %v, attendu 503 database=down", code, body)
	}
}

func TestVersion(t *testing.T) {
	code, body := do(t, NewHandler("prod", fakeDB{}, current(), minSchema, quiet), "GET", "/version")
	if code != http.StatusOK || body["env"] != "prod" || body["tree"] == "" {
		t.Fatalf("/version = %d %v", code, body)
	}
}

func TestMethodAndPath(t *testing.T) {
	h := NewHandler("staging", fakeDB{}, current(), minSchema, quiet)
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

// errorCode extrait error.code d'un corps {"error":{"code","message"}}.
func errorCode(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

// Matrice de la story 1.2 : base trop ancienne, compatible, plus récente.
func TestSchemaGate(t *testing.T) {
	tests := []struct {
		name      string
		version   int
		wantReady int
		wantAPI   int
		wantCode  string // error.code attendu sur /readyz et /api ; vide si compatible
	}{
		{"base vide", 0, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "schema_incompatible"},
		{"base trop ancienne", minSchema - 1, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "schema_incompatible"},
		{"base compatible", minSchema, http.StatusOK, http.StatusNotFound, ""},
		{"base plus récente", minSchema + 5, http.StatusOK, http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler("staging", fakeDB{}, &fakeSchema{version: tt.version}, minSchema, quiet)
			if code, _ := do(t, h, "GET", "/healthz"); code != http.StatusOK {
				t.Errorf("/healthz = %d, 200 attendu quel que soit le schéma", code)
			}
			code, body := do(t, h, "GET", "/readyz")
			if code != tt.wantReady || errorCode(body) != tt.wantCode {
				t.Errorf("/readyz = %d %v, %d %q attendu", code, body, tt.wantReady, tt.wantCode)
			}
			for _, path := range []string{"/api", "/api/", "/api/admin/clients"} {
				for _, method := range []string{"GET", "POST"} {
					rec := httptest.NewRecorder()
					h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
					if rec.Code != tt.wantAPI {
						t.Errorf("%s %s = %d, %d attendu", method, path, rec.Code, tt.wantAPI)
					}
					if tt.wantCode != "" {
						var b map[string]any
						if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || errorCode(b) != tt.wantCode {
							t.Errorf("%s %s : corps %q, error.code %q attendu", method, path, rec.Body.String(), tt.wantCode)
						}
					}
				}
			}
		})
	}
}

// Le message de schema_incompatible est présent (format d'erreur unique).
func TestSchemaIncompatibleMessage(t *testing.T) {
	h := NewHandler("staging", fakeDB{}, &fakeSchema{version: 0}, minSchema, quiet)
	_, body := do(t, h, "GET", "/readyz")
	e, _ := body["error"].(map[string]any)
	if msg, _ := e["message"].(string); msg == "" {
		t.Fatalf("message absent : %v", body)
	}
}

// La base injoignable garde sa réponse : le contrôle de schéma ne la masque pas.
func TestReadyzDatabaseDownBeforeSchema(t *testing.T) {
	schema := &fakeSchema{version: 0}
	h := NewHandler("staging", fakeDB{err: errors.New("down")}, schema, minSchema, quiet)
	code, body := do(t, h, "GET", "/readyz")
	if code != http.StatusServiceUnavailable || body["database"] != "down" {
		t.Fatalf("/readyz = %d %v, 503 database=down attendu", code, body)
	}
	if schema.reads != 0 {
		t.Fatalf("version lue %d fois alors que la base est injoignable", schema.reads)
	}
}

// Version illisible : 503, jamais d'ouverture par défaut.
func TestSchemaReadError(t *testing.T) {
	h := NewHandler("staging", fakeDB{}, &fakeSchema{err: errors.New("boom")}, minSchema, quiet)
	if code, _ := do(t, h, "GET", "/readyz"); code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz = %d, 503 attendu", code)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/x", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/api/x = %d, 503 attendu", rec.Code)
	}
}

// La version est relue à chaque contrôle : l'api devient prête dès que
// migrate passe, et se referme si la base redescend (restauration).
func TestSchemaGateRereadsEveryCheck(t *testing.T) {
	schema := &fakeSchema{version: minSchema - 1}
	h := NewHandler("staging", fakeDB{}, schema, minSchema, quiet)
	if code, _ := do(t, h, "GET", "/readyz"); code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz avant migrate = %d, 503 attendu", code)
	}
	schema.version = minSchema // migrate est passé
	if code, _ := do(t, h, "GET", "/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz après migrate = %d, 200 attendu", code)
	}
	schema.version = minSchema - 1 // sauvegarde plus ancienne restaurée
	code, body := do(t, h, "GET", "/readyz")
	if code != http.StatusServiceUnavailable || errorCode(body) != "schema_incompatible" {
		t.Fatalf("/readyz après restauration = %d %v, 503 schema_incompatible attendu", code, body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/x", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/api/x après restauration = %d, 503 attendu", rec.Code)
	}
}
