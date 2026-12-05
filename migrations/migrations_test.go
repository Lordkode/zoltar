package migrations

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Les migrations embarquées sont valides, et la version minimale est dans
// les bornes : 1 ≤ MinSchemaVersion ≤ dernière version embarquée.
func TestEmbedded(t *testing.T) {
	migs, err := embedded()
	if err != nil {
		t.Fatalf("migrations embarquées invalides : %v", err)
	}
	latest := Latest()
	if latest != migs[len(migs)-1].version {
		t.Fatalf("Latest() = %d, %d attendu", latest, migs[len(migs)-1].version)
	}
	if MinSchemaVersion < 1 || MinSchemaVersion > latest {
		t.Fatalf("MinSchemaVersion = %d hors de [1, %d]", MinSchemaVersion, latest)
	}
	// Un expand sert dès sa release : sans relever MinSchemaVersion, le binaire
	// se dirait prêt sur un schéma sans ses tables. Une valeur plus basse
	// voulue (migration dont le binaire n'a pas besoin) doit modifier ce test.
	if MinSchemaVersion != latest {
		t.Fatalf("MinSchemaVersion = %d, %d attendu (dernière migration embarquée)", MinSchemaVersion, latest)
	}
	for _, m := range migs {
		if strings.TrimSpace(m.sql) == "" {
			t.Errorf("migration %04d_%s vide", m.version, m.name)
		}
	}
}

func TestLoadRejects(t *testing.T) {
	sql := &fstest.MapFile{Data: []byte("SELECT 1;")}
	tests := []struct {
		name    string
		files   []string
		wantErr string
	}{
		{"aucune migration", nil, "aucune migration"},
		{"trou", []string{"0001_a.sql", "0003_c.sql"}, "version 2 attendue"},
		{"doublon", []string{"0001_a.sql", "0001_b.sql"}, "version 2 attendue"},
		{"départ à zéro", []string{"0000_a.sql"}, "version 1 attendue"},
		{"départ à deux", []string{"0002_a.sql"}, "version 1 attendue"},
		{"nom sans numéro", []string{"init.sql"}, "NNNN_nom.sql"},
		{"numéro trop court", []string{"001_a.sql"}, "NNNN_nom.sql"},
		{"majuscules", []string{"0001_Init.sql"}, "NNNN_nom.sql"},
		{"autre extension", []string{"0001_a.txt"}, "NNNN_nom.sql"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for _, f := range tt.files {
				fsys[f] = sql
			}
			_, err := load(fsys)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("erreur attendue contenant %q, obtenu : %v", tt.wantErr, err)
			}
		})
	}
}

func TestLoadSorts(t *testing.T) {
	sql := &fstest.MapFile{Data: []byte("SELECT 1;")}
	migs, err := load(fstest.MapFS{"0002_b.sql": sql, "0001_a.sql": sql, "0003_c.sql": sql})
	if err != nil {
		t.Fatalf("erreur inattendue : %v", err)
	}
	for i, want := range []string{"a", "b", "c"} {
		if migs[i].version != i+1 || migs[i].name != want {
			t.Errorf("migs[%d] = %d_%s, %d_%s attendu", i, migs[i].version, migs[i].name, i+1, want)
		}
	}
}
