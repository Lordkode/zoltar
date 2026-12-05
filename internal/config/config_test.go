package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func validEnv() map[string]string {
	return map[string]string{
		"ZOLTAR_ENV": "staging", "ZOLTAR_API_PORT": "8080",
		"PGHOST": "postgres", "PGPORT": "5432", "PGDATABASE": "zoltar",
		"PGUSER": "zoltar", "PGPASSWORD": "secret",
	}
}

func TestLoadValid(t *testing.T) {
	cfg, err := Load(env(validEnv()))
	if err != nil {
		t.Fatalf("erreur inattendue : %v", err)
	}
	if cfg.Env != "staging" || cfg.Port != 8080 {
		t.Fatalf("config inattendue : %+v", cfg)
	}
}

func TestLoadRejects(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(map[string]string)
		wantErr string
	}{
		{"env inconnu", func(m map[string]string) { m["ZOLTAR_ENV"] = "dev" }, "ZOLTAR_ENV"},
		{"env absent", func(m map[string]string) { delete(m, "ZOLTAR_ENV") }, "ZOLTAR_ENV"},
		{"port non numérique", func(m map[string]string) { m["ZOLTAR_API_PORT"] = "http" }, "ZOLTAR_API_PORT"},
		{"port hors plage", func(m map[string]string) { m["ZOLTAR_API_PORT"] = "70000" }, "ZOLTAR_API_PORT"},
		{"mot de passe absent", func(m map[string]string) { delete(m, "PGPASSWORD") }, "PGPASSWORD requis"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validEnv()
			tt.mutate(m)
			_, err := Load(env(m))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("erreur attendue contenant %q, obtenu : %v", tt.wantErr, err)
			}
		})
	}
}

func TestLoadReportsAllErrors(t *testing.T) {
	_, err := Load(env(map[string]string{}))
	if err == nil {
		t.Fatal("erreur attendue")
	}
	for _, want := range []string{"ZOLTAR_ENV", "ZOLTAR_API_PORT", "PGHOST", "PGPASSWORD"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("l'erreur devrait mentionner %s : %v", want, err)
		}
	}
}

func TestDBFrom(t *testing.T) {
	if err := DBFrom(env(validEnv())); err != nil {
		t.Fatalf("erreur inattendue : %v", err)
	}
	// Seules les PG* comptent : ZOLTAR_ENV et le port ne sont pas requis par migrate.
	m := validEnv()
	delete(m, "ZOLTAR_ENV")
	delete(m, "ZOLTAR_API_PORT")
	if err := DBFrom(env(m)); err != nil {
		t.Fatalf("DBFrom ne doit exiger que PG* : %v", err)
	}
}

func TestDBFromReportsAllMissing(t *testing.T) {
	err := DBFrom(env(map[string]string{"PGHOST": "postgres"}))
	if err == nil {
		t.Fatal("erreur attendue")
	}
	for _, want := range []string{"PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("l'erreur devrait mentionner %s : %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "PGHOST") {
		t.Errorf("PGHOST est présente, elle ne doit pas être citée : %v", err)
	}
}
