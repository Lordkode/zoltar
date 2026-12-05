package cockpit

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Lordkode/zoltar/internal/noyau"
)

// fakeFlags active les flags de on, et note ceux qui sont lus.
type fakeFlags struct {
	on   map[noyau.Flag]bool
	read []noyau.Flag
}

func (f *fakeFlags) Enabled(_ context.Context, fl noyau.Flag) (bool, error) {
	f.read = append(f.read, fl)
	return f.on[fl], nil
}

func serve(t *testing.T, flags noyau.Flags, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	Routes(flags, slog.New(slog.DiscardHandler)).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, nil))
	return rec
}

// Chaque flag déclaré a un nom de la forme <brique>_… : le propriétaire se
// lit dans le nom.
func TestFlagsDeclared(t *testing.T) {
	flags := Flags()
	if len(flags) == 0 || flags[0] != Preview {
		t.Fatalf("Flags() = %v, Preview attendu", flags)
	}
	for _, f := range flags {
		if !strings.HasPrefix(string(f), Name+"_") {
			t.Errorf("flag %q sans le préfixe %s_", f, Name)
		}
	}
}

func TestPreview(t *testing.T) {
	off := &fakeFlags{}
	rec := serve(t, off, "GET", "/api/cockpit/preview")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"feature_disabled"`) {
		t.Fatalf("flag désactivé = %d %s, 404 feature_disabled attendu", rec.Code, rec.Body.String())
	}
	if len(off.read) != 1 || off.read[0] != Preview {
		t.Fatalf("flags lus %v, Preview attendu", off.read)
	}
	on := &fakeFlags{on: map[noyau.Flag]bool{Preview: true}}
	rec = serve(t, on, "GET", "/api/cockpit/preview")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"preview":true}` {
		t.Fatalf("flag activé = %d %s, 200 {\"preview\":true} attendu", rec.Code, rec.Body.String())
	}
}

// Les autres chemins de la brique : 404 not_found au format d'erreur, sans
// lire de flag.
func TestUnknownRoutes(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/cockpit/"},
		{"GET", "/api/cockpit/inconnu"},
		{"POST", "/api/cockpit/preview"},
	} {
		flags := &fakeFlags{on: map[noyau.Flag]bool{Preview: true}}
		rec := serve(t, flags, tc.method, tc.path)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
			t.Errorf("%s %s = %d %s, 404 not_found attendu", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		if len(flags.read) != 0 {
			t.Errorf("%s %s : flags lus %v", tc.method, tc.path, flags.read)
		}
	}
}
