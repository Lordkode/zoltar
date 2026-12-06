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
		"ZOLTAR_PUBLIC_URL":                        "https://zoltar.example.com",
		"ZOLTAR_ALLOWED_EMAIL":                     "moi@example.com",
		"ZOLTAR_LOGIN_OAUTH_CLIENT_ID":             "client-id-123",
		"ZOLTAR_LOGIN_OAUTH_CLIENT_SECRET":         "client-secret-456",
		"ZOLTAR_TOKEN_KEY":                         validKey,
		"ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID":     "source-id-789",
		"ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET": "source-secret-012",
	}
}

// validKey est une clé de 32 octets en hexadécimal (64 caractères).
const validKey = "00112233445566778899aabbccddeeff00112233445566778899AABBCCDDEEFF"

// sourceVars sont les trois variables des sources (story 2.1).
var sourceVars = []string{
	"ZOLTAR_TOKEN_KEY", "ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_ID", "ZOLTAR_GOOGLE_SOURCE_OAUTH_CLIENT_SECRET",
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
	if len(cfg.TokenKey) != 32 || cfg.TokenKey[0] != 0x00 || cfg.TokenKey[31] != 0xff ||
		cfg.GoogleSourceClientID != "source-id-789" || cfg.GoogleSourceClientSecret != "source-secret-012" {
		t.Fatalf("config des sources inattendue")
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
	for _, want := range append(append([]string{"ZOLTAR_ENV", "ZOLTAR_API_PORT", "PGHOST", "PGPASSWORD"}, loginVars...),
		sourceVars...) {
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

// Chacune des trois variables des sources est requise, sans valeur de repli.
func TestLoadRequiresSourceVars(t *testing.T) {
	for _, name := range sourceVars {
		m := validEnv()
		delete(m, name)
		_, err := Load(env(m))
		if err == nil || !strings.Contains(err.Error(), name+" requis") {
			t.Errorf("sans %s : erreur %v, « %s requis » attendu", name, err, name)
		}
	}
}

// La clé est hexadécimale et fait exactement 32 octets ; sa valeur n'est
// jamais citée.
func TestTokenKeyFrom(t *testing.T) {
	for _, raw := range []string{
		"zz112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",   // non hexadécimale
		"00112233445566778899aabbccddeeff",                                   // 16 octets
		"00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff00", // 33 octets
		"00112233445566778899aabbccddeeff00112233445566778899aabbccddeef",    // longueur impaire
		" 00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",  // espace
	} {
		_, err := TokenKeyFrom(env(map[string]string{"ZOLTAR_TOKEN_KEY": raw}))
		if err == nil || !strings.Contains(err.Error(), "ZOLTAR_TOKEN_KEY invalide") {
			t.Errorf("%q : %v, « ZOLTAR_TOKEN_KEY invalide » attendu", raw, err)
			continue
		}
		if strings.Contains(err.Error(), strings.TrimSpace(raw)) || strings.Contains(err.Error(), "00112233") {
			t.Errorf("%q : la valeur est citée : %v", raw, err)
		}
	}
	if _, err := TokenKeyFrom(env(map[string]string{})); err == nil || err.Error() != "ZOLTAR_TOKEN_KEY requis" {
		t.Errorf("clé absente : %v", err)
	}
	key, err := TokenKeyFrom(env(map[string]string{"ZOLTAR_TOKEN_KEY": validKey}))
	if err != nil || len(key) != TokenKeySize {
		t.Errorf("clé valide : %d octets, %v", len(key), err)
	}
}

// Aucun secret dans les messages : ni l'adresse autorisée, ni le client OAuth.
func TestLoadNeverLeaksSecrets(t *testing.T) {
	m := validEnv()
	m["ZOLTAR_ALLOWED_EMAIL"] = "pas-une-adresse"
	m["ZOLTAR_ENV"] = "dev"                 // une autre erreur, pour que le message en porte plusieurs
	m["ZOLTAR_TOKEN_KEY"] = validKey + "00" // invalide : 33 octets
	_, err := Load(env(m))
	if err == nil || !strings.Contains(err.Error(), "ZOLTAR_TOKEN_KEY invalide") {
		t.Fatalf("erreur citant ZOLTAR_TOKEN_KEY attendue : %v", err)
	}
	for _, secret := range []string{"pas-une-adresse", "client-id-123", "client-secret-456", "source-id-789",
		"source-secret-012", "00112233", "aabbccdd"} {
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

// healthcheck et migrate ne lisent ni les variables de connexion, ni celles
// des sources.
func TestSubcommandLoadersIgnoreLoginVars(t *testing.T) {
	m := validEnv()
	for _, name := range append(loginVars, sourceVars...) {
		delete(m, name)
	}
	if err := DBFrom(env(m)); err != nil {
		t.Errorf("DBFrom : %v", err)
	}
	if _, err := PortFrom(env(m)); err != nil {
		t.Errorf("PortFrom : %v", err)
	}
}
