package archtest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const fixtureModule = "github.com/Lordkode/zoltar"

// Le vrai dépôt respecte AD-1. Sur un échec, chaque violation nomme le
// fichier et l'import fautifs.
func TestRepository(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	module, err := ModulePath(root)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Check(root, module)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range rep.Violations {
		t.Error(v)
	}
	// Garde contre une analyse à vide : mauvaise racine, mauvais chemin de
	// module (aucun import ne correspondrait), filtre trop large.
	if rep.Imports == 0 {
		t.Fatalf("aucun import interne au module %q examiné sous %s", module, root)
	}
	for _, want := range []string{"internal/noyau/noyau.go", "internal/cockpit/cockpit.go", "internal/platform/httpx/httpx.go", "cmd/zoltar-api/main.go"} {
		if !slices.Contains(rep.Files, want) {
			t.Errorf("%s non analysé", want)
		}
	}
	for _, f := range rep.Files {
		if strings.Contains(f, "testdata/") {
			t.Errorf("fixture analysée comme du vrai code : %s", f)
		}
	}
}

// Chaque règle est prouvée sur une fixture qui la viole une seule fois : le
// test échoue en nommant le fichier et l'import.
func TestFixtures(t *testing.T) {
	tests := []struct {
		dir, file, imp, rule string
	}{
		{"noyau-importe-brique", "internal/noyau/noyau.go",
			fixtureModule + "/internal/cockpit", "noyau n'importe aucune brique"},
		{"noyau-internal-importe-brique", "internal/noyau/internal/sessions/sessions.go",
			fixtureModule + "/internal/cockpit", "noyau n'importe aucune brique"},
		{"brique-importe-brique", "internal/cockpit/cockpit.go",
			fixtureModule + "/internal/finance", "une brique n'importe aucune autre brique"},
		{"platform-importe-module", "internal/platform/httpx/httpx.go",
			fixtureModule + "/internal/noyau", "platform n'importe aucun module"},
		{"internal-d-un-autre-module", "internal/cockpit/cockpit.go",
			fixtureModule + "/internal/noyau/internal/sessions", "internal/ du module noyau"},
		{"httpapi-hors-cmd", "internal/noyau/noyau.go",
			fixtureModule + "/internal/httpapi", "seul cmd importe httpapi"},
		{"config-importe-interne", "internal/config/config.go",
			fixtureModule + "/internal/platform/httpx", "config et buildinfo n'importent aucun paquet"},
		{"fichier-de-test", "internal/platform/httpx/httpx_test.go",
			fixtureModule + "/internal/noyau", "platform n'importe aucun module"},
	}
	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			rep, err := Check(filepath.Join("testdata", tt.dir), fixtureModule)
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Violations) != 1 {
				t.Fatalf("%d violations, 1 attendue : %v", len(rep.Violations), rep.Violations)
			}
			v := rep.Violations[0]
			msg := v.String()
			if v.File != tt.file || v.Import != tt.imp || !strings.Contains(msg, tt.file) ||
				!strings.Contains(msg, tt.imp) || !strings.Contains(msg, tt.rule) {
				t.Fatalf("violation %q, attendu %s / %s / %q", msg, tt.file, tt.imp, tt.rule)
			}
		})
	}
}

// Les sens autorisés (brique → noyau, module → son internal/, tout → platform,
// httpapi → noyau, cmd → httpapi et modules) ne déclenchent rien.
func TestConformingFixture(t *testing.T) {
	rep, err := Check(filepath.Join("testdata", "conforme"), fixtureModule)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Imports == 0 || len(rep.Violations) != 0 {
		t.Fatalf("%d imports examinés, violations %v ; des imports et aucune violation attendus", rep.Imports, rep.Violations)
	}
}

// Le parcours ignore testdata : les fixtures fautives ne comptent pas.
func TestCheckSkipsTestdata(t *testing.T) {
	rep, err := Check(".", fixtureModule)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Files) == 0 || len(rep.Violations) != 0 {
		t.Fatalf("fichiers %v, violations %v", rep.Files, rep.Violations)
	}
	for _, f := range rep.Files {
		if strings.HasPrefix(f, "testdata/") {
			t.Errorf("fichier de testdata analysé : %s", f)
		}
	}
}

// Un commentaire sur la ligne module ne doit pas fausser le préfixe.
func TestModulePathStripsComment(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("// en-tête\nmodule example.com/m // commentaire\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if m, err := ModulePath(dir); err != nil || m != "example.com/m" {
		t.Fatalf("ModulePath = %q %v, example.com/m attendu", m, err)
	}
}
