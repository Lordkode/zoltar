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
		"ZOLTAR_PUBLIC_URL":                "https://zoltar.example.com",
		"ZOLTAR_ALLOWED_EMAIL":             "moi@example.com",
		"ZOLTAR_LOGIN_OAUTH_CLIENT_ID":     "client-id-123",
		"ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET": "client-secret-456",
	}
}

// loginVars sont les quatre variables de la connexion Google (story 1.4).
var loginVars = []string{
	"ZOLTAR_PUBLIC_URL", "ZOLTAR_ALLOWED_EMAIL", "ZOLTAR_LOGIN_OAUTH_CLIENT_ID", "ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET",
}

func TestLoadValid(t *testing.T) {
	cfg, err := Load(env(validEnv()))
	if err != nil {
		t.Fatalf("erreur inattendue : %v", err)
	}
	if cfg.Env != "staging" || cfg.Port != 8080 {
		t.Fatalf("config inattendue : %+v", cfg)
	}
	if cfg.PublicURL != "https://zoltar.example.com" || cfg.AllowedEmail != "moi@example.com" ||
		cfg.LoginClientID != "client-id-123" || cfg.LoginClientSecret != "client-secret-456" {
		t.Fatalf("config de connexion inattendue : %+v", cfg)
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
	for _, want := range append([]string{"ZOLTAR_ENV", "ZOLTAR_API_PORT", "PGHOST", "PGPASSWORD"}, loginVars...) {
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

// Chacune des quatre variables de connexion est requise, sans valeur de repli.
func TestLoadRequiresLoginVars(t *testing.T) {
	for _, name := range loginVars {
		m := validEnv()
		delete(m, name)
		_, err := Load(env(m))
		if err == nil || !strings.Contains(err.Error(), name+" requis") {
			t.Errorf("sans %s : erreur %v, « %s requis » attendu", name, err, name)
		}
	}
}

// Aucun secret dans les messages : ni l'adresse autorisée, ni le client OAuth.
func TestLoadNeverLeaksSecrets(t *testing.T) {
	m := validEnv()
	m["ZOLTAR_ALLOWED_EMAIL"] = "pas-une-adresse"
	m["ZOLTAR_ENV"] = "dev" // une autre erreur, pour que le message en porte plusieurs
	_, err := Load(env(m))
	if err == nil {
		t.Fatal("erreur attendue")
	}
	for _, secret := range []string{"pas-une-adresse", "client-id-123", "client-secret-456"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("le message cite %q : %v", secret, err)
		}
	}
}

func TestPublicURLFrom(t *testing.T) {
	valid := map[string]string{
		"https://zoltar.example.com":      "https://zoltar.example.com",
		"https://zoltar.example.com/":     "https://zoltar.example.com",
		"https://zoltar.example.com:8443": "https://zoltar.example.com:8443",
		"http://localhost:8080":           "http://localhost:8080",
		"http://127.0.0.1:8080/":          "http://127.0.0.1:8080",
	}
	for raw, want := range valid {
		got, err := PublicURLFrom(env(map[string]string{"ZOLTAR_PUBLIC_URL": raw}))
		if err != nil || got != want {
			t.Errorf("%q : %q %v, %q attendu", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"", "zoltar.example.com", "/chemin", "http://zoltar.example.com", "ftp://zoltar.example.com",
		"https://", "https://zoltar.example.com/app", "https://zoltar.example.com?x=1",
		"https://zoltar.example.com?", "https://zoltar.example.com#f", "https://zoltar.example.com/#",
		"https://moi@zoltar.example.com", "http://localhost.evil.com",
	} {
		if got, err := PublicURLFrom(env(map[string]string{"ZOLTAR_PUBLIC_URL": raw})); err == nil ||
			!strings.Contains(err.Error(), "ZOLTAR_PUBLIC_URL") {
			t.Errorf("%q : %q %v, erreur attendue", raw, got, err)
		}
	}
}

func TestAllowedEmailFrom(t *testing.T) {
	for _, raw := range []string{
		"", "moi", " moi@example.com", "moi@example.com ", "@", "a@", "@example.com", "a@b@c",
		"Moi <moi@example.com>", "<moi@example.com>", "moi@example.com, autre@example.com",
	} {
		_, err := AllowedEmailFrom(env(map[string]string{"ZOLTAR_ALLOWED_EMAIL": raw}))
		if err == nil {
			t.Errorf("%q : erreur attendue", raw)
			continue
		}
		if raw != "" && strings.Contains(err.Error(), raw) {
			t.Errorf("%q : la valeur est citée : %v", raw, err)
		}
	}
	if got, err := AllowedEmailFrom(env(map[string]string{"ZOLTAR_ALLOWED_EMAIL": "Moi@Example.com"})); err != nil || got != "Moi@Example.com" {
		t.Errorf("adresse valide : %q %v", got, err)
	}
}

// healthcheck et migrate ne lisent pas les variables de connexion.
func TestSubcommandLoadersIgnoreLoginVars(t *testing.T) {
	m := validEnv()
	for _, name := range loginVars {
		delete(m, name)
	}
	if err := DBFrom(env(m)); err != nil {
		t.Errorf("DBFrom : %v", err)
	}
	if _, err := PortFrom(env(m)); err != nil {
		t.Errorf("PortFrom : %v", err)
	}
}
