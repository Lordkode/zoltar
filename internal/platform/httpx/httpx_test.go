package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// write passe err à WriteError et renvoie le statut, le corps décodé et le journal.
func write(t *testing.T, err error) (int, map[string]map[string]string, string) {
	t.Helper()
	var logs bytes.Buffer
	rec := httptest.NewRecorder()
	WriteError(rec, slog.New(slog.NewTextHandler(&logs, nil)), err)
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}
	var body map[string]map[string]string
	if e := json.Unmarshal(rec.Body.Bytes(), &body); e != nil {
		t.Fatalf("corps non JSON : %q", rec.Body.String())
	}
	if len(body) != 1 || len(body["error"]) != 2 {
		t.Fatalf("format inattendu : %q", rec.Body.String())
	}
	return rec.Code, body, logs.String()
}

func TestWriteErrorTyped(t *testing.T) {
	for _, tc := range []struct {
		err  *Error
		want int
	}{
		{NotFound("not_found", "introuvable"), http.StatusNotFound},
		{Unauthenticated("unauthenticated", "session requise"), http.StatusUnauthorized},
		{Forbidden("csrf_header_missing", "en-tête requis"), http.StatusForbidden},
		{Conflict("personal_context_immutable", "contexte perso"), http.StatusConflict},
		{Unavailable("schema_incompatible", "schéma trop ancien"), http.StatusServiceUnavailable},
		{BadRequest("login_state_invalid", "state invalide"), http.StatusBadRequest},
		{BadGateway("login_provider_unavailable", "fournisseur injoignable"), http.StatusBadGateway},
	} {
		code, body, logs := write(t, tc.err)
		if code != tc.want || body["error"]["code"] != tc.err.Code || body["error"]["message"] != tc.err.Message {
			t.Errorf("%s : %d %v, %d attendu", tc.err.Code, code, body, tc.want)
		}
		if logs != "" {
			t.Errorf("%s : erreur typée journalisée : %q", tc.err.Code, logs)
		}
	}
}

// Une erreur typée enveloppée par %w garde son statut et son code.
func TestWriteErrorWrapped(t *testing.T) {
	err := fmt.Errorf("couche 2 : %w", fmt.Errorf("couche 1 : %w", Forbidden("csrf_header_missing", "en-tête requis")))
	code, body, _ := write(t, err)
	if code != http.StatusForbidden || body["error"]["code"] != "csrf_header_missing" || body["error"]["message"] != "en-tête requis" {
		t.Fatalf("enveloppée : %d %v", code, body)
	}
}

// Une erreur non typée donne 500 internal ; son détail ne sort que dans le journal.
func TestWriteErrorUntyped(t *testing.T) {
	for _, err := range []error{
		errors.New("mot de passe pg refusé"),
		&Error{Code: "sans_genre", Message: "mot de passe pg refusé"}, // construite sans constructeur
		(*Error)(nil),
	} {
		code, body, logs := write(t, err)
		if code != http.StatusInternalServerError || body["error"]["code"] != "internal" || body["error"]["message"] != "erreur interne" {
			t.Errorf("%v : %d %v, 500 internal attendu", err, code, body)
		}
		if strings.Contains(body["error"]["message"], "pg") {
			t.Errorf("détail interne dans la réponse : %v", body)
		}
		if !strings.Contains(logs, "erreur interne") {
			t.Errorf("%v : rien dans le journal : %q", err, logs)
		}
	}
	if _, _, logs := write(t, errors.New("mot de passe pg refusé")); !strings.Contains(logs, "mot de passe pg refusé") {
		t.Errorf("détail absent du journal : %q", logs)
	}
}

// Toute réponse JSON, erreur ou non, interdit le cache et le reniflage.
func TestWriteJSONHeaders(t *testing.T) {
	for name, write := range map[string]func(http.ResponseWriter){
		"WriteJSON":  func(w http.ResponseWriter) { WriteJSON(w, http.StatusOK, map[string]string{"a": "b"}) },
		"WriteError": func(w http.ResponseWriter) { WriteError(w, slog.New(slog.DiscardHandler), Unauthenticated("u", "m")) },
	} {
		rec := httptest.NewRecorder()
		write(rec)
		for header, want := range map[string]string{
			"Content-Type": "application/json", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff",
		} {
			if got := rec.Header().Get(header); got != want {
				t.Errorf("%s : %s = %q, %q attendu", name, header, got, want)
			}
		}
	}
}
