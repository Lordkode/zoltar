//go:build integration

// Tests d'intégration des interrupteurs et des flags (story 1.6) : vraie base
// migrée (pgtest), horloge factice. Le noyau ne connaît aucune brique : la
// brique « cockpit » et son flag sont nommés ici comme cmd les déclare.
package noyau_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

const previewFlag noyau.Flag = "cockpit_preview"

var bricks = []noyau.Brick{{Name: "cockpit", Flags: []noyau.Flag{previewFlag}}}

// Deux services sur la même base jouent deux processus (serve et sync) : un
// basculement fait par l'un est vu par l'autre dès que 5 s se sont écoulées,
// et tout de suite par celui qui l'a fait.
func TestToggleSeenByOtherProcessWithin5s(t *testing.T) {
	pool := pgtest.New(t)
	clk := &clock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	log := slog.New(slog.DiscardHandler)
	a, err := noyau.NewSwitches(pool, bricks, nil, clk.Now, log)
	if err != nil {
		t.Fatal(err)
	}
	b, err := noyau.NewSwitches(pool, bricks, nil, clk.Now, log)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	// Base neuve : brique allumée, flag désactivé ; b remplit son cache.
	if on, err := b.Modules().Enabled(ctx, "cockpit"); err != nil || !on {
		t.Fatalf("brique sur base neuve = %v %v, allumée attendue", on, err)
	}
	if on, err := b.Flags().Enabled(ctx, previewFlag); err != nil || on {
		t.Fatalf("flag sur base neuve = %v %v, désactivé attendu", on, err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/admin/modules/{module}/disable", a.DisableModule)
	mux.HandleFunc("POST /api/admin/flags/{name}/enable", a.EnableFlag)
	for _, path := range []string{"/api/admin/modules/cockpit/disable", "/api/admin/flags/cockpit_preview/enable"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "POST", path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"updated_at":"2026-12-05T10:00:00Z"`) {
			t.Fatalf("POST %s = %d %s", path, rec.Code, rec.Body.String())
		}
	}

	// Le processus qui bascule le voit tout de suite.
	if on, _ := a.Modules().Enabled(ctx, "cockpit"); on {
		t.Fatal("a : brique encore allumée après l'avoir éteinte")
	}
	if on, _ := a.Flags().Enabled(ctx, previewFlag); !on {
		t.Fatal("a : flag encore désactivé après l'avoir activé")
	}
	// L'autre garde son cache moins de 5 s…
	clk.advance(5*time.Second - time.Millisecond)
	if on, _ := b.Modules().Enabled(ctx, "cockpit"); !on {
		t.Fatal("b : cache ignoré avant 5 s")
	}
	// … et voit le basculement à 5 s.
	clk.advance(time.Millisecond)
	if on, err := b.Modules().Enabled(ctx, "cockpit"); err != nil || on {
		t.Fatalf("b après 5 s : brique = %v %v, éteinte attendue", on, err)
	}
	if on, err := b.Flags().Enabled(ctx, previewFlag); err != nil || !on {
		t.Fatalf("b après 5 s : flag = %v %v, activé attendu", on, err)
	}
}

// La liste d'administration et GET /api/flags exposent les flags déclarés,
// avec leur propriétaire ; un flag déclaré sans ligne est désactivé.
func TestFlagsListed(t *testing.T) {
	s, err := noyau.NewSwitches(pgtest.New(t), bricks, []noyau.Flag{"source_fictive"}, time.Now, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/api/admin/flags": `{"flags":[{"name":"source_fictive","owner":"noyau","enabled":false,"updated_at":null},` +
			`{"name":"cockpit_preview","owner":"cockpit","enabled":false,"updated_at":"`,
		"/api/flags":         `{"flags":{"cockpit_preview":false,"source_fictive":false}}`,
		"/api/admin/modules": `{"modules":[{"name":"cockpit","enabled":true,"updated_at":"`,
	} {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /api/admin/flags", s.ListFlags)
		mux.HandleFunc("GET /api/flags", s.FrontFlags)
		mux.HandleFunc("GET /api/admin/modules", s.ListModules)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", path, nil))
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), want) {
			t.Errorf("GET %s = %d %s ; %s… attendu", path, rec.Code, rec.Body.String(), want)
		}
	}
}
