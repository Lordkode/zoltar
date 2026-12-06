package noyau

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Lordkode/zoltar/internal/noyau/internal/switches"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// fakeFlags renvoie un état ou une erreur fixe, et note l'échéance reçue.
type fakeFlags struct {
	on          bool
	err         error
	hasDeadline bool
}

func (f *fakeFlags) Enabled(ctx context.Context, _ Flag) (bool, error) {
	_, f.hasDeadline = ctx.Deadline()
	return f.on, f.err
}

const testFlag Flag = "cockpit_preview"

func serveFlag(t *testing.T, flags Flags, log *slog.Logger) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	reached := false
	h := RequireFlag(flags, testFlag, log, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		httpx.WriteJSON(w, http.StatusOK, map[string]bool{"preview": true})
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/api/cockpit/preview", nil))
	return rec, reached
}

func TestRequireFlag(t *testing.T) {
	notDeclared := fmt.Errorf("%w : %q", switches.ErrFlagNotFound, "cockpit_preview")
	tests := []struct {
		name     string
		flags    *fakeFlags
		want     int
		wantBody string
		reached  bool
	}{
		{"activé", &fakeFlags{on: true}, http.StatusOK, `{"preview":true}`, true},
		{"désactivé", &fakeFlags{}, http.StatusNotFound, `"code":"feature_disabled"`, false},
		{"panne", &fakeFlags{on: true, err: errors.New("pg : connexion refusée")}, http.StatusServiceUnavailable,
			`"code":"database_unavailable"`, false},
		{"non déclaré", &fakeFlags{on: true, err: notDeclared}, http.StatusInternalServerError, `"code":"internal"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs strings.Builder
			rec, reached := serveFlag(t, tt.flags, slog.New(slog.NewTextHandler(&logs, nil)))
			if rec.Code != tt.want || !strings.Contains(rec.Body.String(), tt.wantBody) || reached != tt.reached {
				t.Fatalf("= %d %s (handler atteint : %v) ; %d %s attendu", rec.Code, rec.Body.String(), reached, tt.want, tt.wantBody)
			}
			if !tt.flags.hasDeadline {
				t.Fatal("flag lu sans échéance")
			}
			if strings.Contains(rec.Body.String(), "pg :") {
				t.Fatalf("détail interne dans la réponse : %s", rec.Body.String())
			}
			if tt.flags.err != nil && !strings.Contains(logs.String(), strings.SplitN(tt.flags.err.Error(), " : ", 2)[0]) {
				t.Fatalf("détail absent du journal : %q", logs.String())
			}
		})
	}
}

// Le registre refuse les doublons, y compris entre briques, et les noms
// invalides ; il n'ouvre aucune connexion.
func TestNewSwitchesRegistry(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	ok := []Brick{{Name: "cockpit", Flags: []Flag{"cockpit_preview"}}}
	if _, err := NewSwitches(nil, ok, []Flag{"source_x"}, time.Now, log); err != nil {
		t.Fatalf("registre valide refusé : %v", err)
	}
	for name, tc := range map[string]struct {
		bricks []Brick
		core   []Flag
	}{
		"brique en double":           {[]Brick{{Name: "cockpit"}, {Name: "cockpit"}}, nil},
		"flag dans deux briques":     {[]Brick{{Name: "a", Flags: []Flag{"x"}}, {Name: "b", Flags: []Flag{"x"}}}, nil},
		"flag du noyau et de brique": {ok, []Flag{"cockpit_preview"}},
		"nom de flag invalide":       {[]Brick{{Name: "cockpit", Flags: []Flag{"Preview"}}}, nil},
		"nom de brique invalide":     {[]Brick{{Name: "cock pit"}}, nil},
		"brique au nom réservé":      {[]Brick{{Name: "admin"}}, nil},
	} {
		if _, err := NewSwitches(nil, tc.bricks, tc.core, time.Now, log); err == nil {
			t.Errorf("%s : registre accepté", name)
		}
	}
}
