package httpx_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// codeLiteral repère un code d'erreur construit avec un constructeur de httpx
// (le code est toujours le premier argument, en littéral).
var codeLiteral = regexp.MustCompile(
	`\b(?:httpx\.)?(?:NotFound|Unauthenticated|Forbidden|Conflict|Unavailable|BadRequest|BadGateway)\(\s*"([a-z_]+)"`)

// Chaque code d'erreur renvoyé par l'api figure dans le README : le front
// s'appuie sur ces codes (rétrospective de l'epic 1, F11).
func TestCodesDocumentedInREADME(t *testing.T) {
	root := os.DirFS(filepath.Join("..", "..", ".."))
	readme, err := fs.ReadFile(root, "README.md")
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{} // code → premier fichier qui le construit
	for _, dir := range []string{"internal", "cmd"} {
		err := fs.WalkDir(root, dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := fs.ReadFile(root, path)
			if err != nil {
				return err
			}
			for _, m := range codeLiteral.FindAllSubmatch(src, -1) {
				if _, ok := codes[string(m[1])]; !ok {
					codes[string(m[1])] = path
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(codes) < 3 {
		t.Fatalf("%d code(s) trouvé(s) : le parcours ne voit pas le code", len(codes))
	}
	for code, path := range codes {
		if !strings.Contains(string(readme), "`"+code+"`") {
			t.Errorf("code %q (%s) absent du README", code, path)
		}
	}
}

// Le catalogue des erreurs transverses garde son statut, son code et son
// message : le front s'appuie dessus (rétrospective de l'epic 1, F11).
func TestCatalogue(t *testing.T) {
	for _, tc := range []struct {
		err     *httpx.Error
		kind    httpx.Kind
		code    string
		message string
	}{
		{httpx.ErrDatabaseUnavailable, httpx.KindUnavailable, "database_unavailable", "base de données indisponible"},
		{httpx.ErrNotFound, httpx.KindNotFound, "not_found", "ressource introuvable"},
		{httpx.ErrUnauthenticated, httpx.KindUnauthenticated, "unauthenticated", "session requise : se connecter"},
	} {
		if tc.err.Kind != tc.kind || tc.err.Code != tc.code || tc.err.Message != tc.message {
			t.Errorf("%+v, attendu {%d %s %s}", *tc.err, tc.kind, tc.code, tc.message)
		}
	}
}
