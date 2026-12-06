//go:build integration

// Tests d'intégration de la connexion (story 1.4) : vraie base (pgtest) et
// faux fournisseur OIDC (httptest), dont l'ID token est un JWT RS256 signé
// avec la bibliothèque standard. Aucun appel à Google. Une ligne par cas de la
// matrice, plus l'expiration glissante et le contenu du journal.
package noyau_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

const (
	publicURL    = "https://zoltar.example.com"
	allowedEmail = "Moi@Example.com"
	clientID     = "client-de-connexion"
	clientSecret = "secret-du-client"
	sessionName  = "__Host-zoltar_session"
	txnName      = "__Host-zoltar_login"
)

// clock est l'horloge injectée : les tests d'expiration avancent le temps.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// syncBuffer est un journal partagé, sûr sous -race.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// grant est ce que le faux fournisseur associe à un code d'autorisation.
type grant struct {
	challenge string
	claims    map[string]any
	key       *rsa.PrivateKey // nil : clé publiée
	noIDToken bool            // réponse de jeton sans id_token
}

// idp est le faux fournisseur OIDC : point de terminaison de jeton et JWKS.
type idp struct {
	t       *testing.T
	srv     *httptest.Server
	key     *rsa.PrivateKey
	mu      sync.Mutex
	grants  map[string]grant
	fail    bool     // le point de terminaison de jeton répond 500
	secrets []string // valeurs reçues qui ne doivent jamais être journalisées
}

func newIDP(t *testing.T) *idp {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &idp{t: t, key: key, grants: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", p.token)
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		pub := key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "k1",
			"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
		}}})
	})
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *idp) provider() noyau.Provider {
	return noyau.Provider{
		Issuer:   p.srv.URL,
		AuthURL:  p.srv.URL + "/auth",
		TokenURL: p.srv.URL + "/token",
		JWKSURL:  p.srv.URL + "/jwks",
	}
}

func (p *idp) token(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulaire", http.StatusBadRequest)
		return
	}
	p.secrets = append(p.secrets, r.PostForm.Get("code_verifier"))
	if p.fail {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"server_error"}`))
		return
	}
	g, ok := p.grants[r.PostForm.Get("code")]
	delete(p.grants, r.PostForm.Get("code"))
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	switch {
	case !ok,
		r.PostForm.Get("grant_type") != "authorization_code",
		r.PostForm.Get("client_id") != clientID,
		r.PostForm.Get("client_secret") != clientSecret,
		r.PostForm.Get("redirect_uri") != publicURL+"/auth/callback",
		b64(sum[:]) != g.challenge:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	if g.noIDToken {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{ //nolint:gosec // G101 : jeton factice du faux fournisseur
			"access_token": "jeton-d-acces", "token_type": "Bearer", "expires_in": 3600,
		})
		return
	}
	key := g.key
	if key == nil {
		key = p.key
	}
	idToken := signJWT(p.t, key, g.claims)
	p.secrets = append(p.secrets, idToken)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{ //nolint:gosec // G101 : jeton factice du faux fournisseur
		"access_token": "jeton-d-acces", "token_type": "Bearer", "expires_in": 3600, "id_token": idToken,
	})
}

func (p *idp) issue(code string, g grant) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.grants[code] = g
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// signJWT signe claims en RS256 avec la bibliothèque standard.
func signJWT(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	input := b64(header) + "." + b64(payload)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + b64(sig)
}

type harness struct {
	t      *testing.T
	pool   *pgxpool.Pool
	clock  *clock
	idp    *idp
	access *noyau.AccessService
	logs   *syncBuffer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		t:     t,
		pool:  pgtest.New(t),
		clock: &clock{now: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)},
		idp:   newIDP(t),
		logs:  &syncBuffer{},
	}
	h.access = h.newAccess(allowedEmail)
	return h
}

// newAccess construit un accès sur la base et le fournisseur du harnais,
// avec l'adresse autorisée donnée.
func (h *harness) newAccess(allowed string) *noyau.AccessService {
	return noyau.NewAccess(noyau.AccessConfig{
		PublicURL:    publicURL,
		AllowedEmail: allowed,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Provider:     h.idp.provider(),
		HTTPClient:   h.idp.srv.Client(),
	}, h.pool, h.clock.Now, slog.New(slog.NewJSONHandler(h.logs, nil)))
}

// started est une connexion lancée : le cookie de transaction et les
// paramètres envoyés au fournisseur.
type started struct {
	cookie                                  *http.Cookie
	state, nonce, challenge, location, code string
}

func (h *harness) login() started {
	h.t.Helper()
	rec := httptest.NewRecorder()
	h.access.Login(rec, httptest.NewRequestWithContext(h.t.Context(), "GET", "/auth/login", nil))
	if rec.Code != http.StatusFound {
		h.t.Fatalf("lancement = %d %q, 302 attendu", rec.Code, rec.Body.String())
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		h.t.Fatal(err)
	}
	c := findCookie(rec, txnName)
	if c == nil {
		h.t.Fatalf("lancement sans cookie de transaction : %v", rec.Header().Values("Set-Cookie"))
	}
	q := loc.Query()
	return started{
		cookie: c, state: q.Get("state"), nonce: q.Get("nonce"), challenge: q.Get("code_challenge"),
		location: loc.String(), code: "code-" + rand.Text(),
	}
}

// claims renvoie des revendications valides pour s, modifiables par le cas.
func (h *harness) claims(s started) map[string]any {
	now := h.clock.Now()
	return map[string]any{
		"iss": h.idp.srv.URL, "aud": clientID, "sub": "1234",
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		"nonce": s.nonce, "email": "moi@example.com", "email_verified": true,
	}
}

// callback rejoue le retour du navigateur, avec le cookie c s'il n'est pas nil.
func (h *harness) callback(query url.Values, c *http.Cookie) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequestWithContext(h.t.Context(), "GET", "/auth/callback?"+query.Encode(), nil)
	if c != nil {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.access.Callback(rec, r)
	return rec
}

// complete mène une connexion valide à son terme et renvoie le cookie de session.
func (h *harness) complete() *http.Cookie {
	h.t.Helper()
	s := h.login()
	h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
	rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
	if rec.Code != http.StatusFound {
		h.t.Fatalf("retour valide = %d %q, 302 attendu", rec.Code, rec.Body.String())
	}
	c := findCookie(rec, sessionName)
	if c == nil || c.Value == "" {
		h.t.Fatal("retour valide sans cookie de session")
	}
	return c
}

func (h *harness) authenticate(c *http.Cookie) (noyau.Session, bool) {
	h.t.Helper()
	r := httptest.NewRequestWithContext(h.t.Context(), "GET", "/api/me", nil)
	if c != nil {
		r.AddCookie(c)
	}
	s, ok, err := h.access.Authenticate(r)
	if err != nil {
		h.t.Fatalf("Authenticate : %v", err)
	}
	return s, ok
}

func (h *harness) count(table string) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Message == "" {
		t.Fatalf("corps d'erreur invalide : %q", rec.Body.String())
	}
	return body.Error.Code
}

// reqCookie est un cookie de requête forgé par le test : les attributs
// (Secure, HttpOnly…) ne voyagent pas dans une requête.
func reqCookie(name, value string) *http.Cookie {
	return &http.Cookie{Name: name, Value: value} //nolint:gosec // G124 : cookie de requête
}

func hashOf(v string) []byte {
	sum := sha256.Sum256([]byte(v))
	return sum[:]
}

// Lancement : transaction en base (hachée), cookie, redirection PKCE S256.
func TestLogin(t *testing.T) {
	h := newHarness(t)
	s := h.login()

	loc, _ := url.Parse(s.location)
	q := loc.Query()
	if !strings.HasPrefix(s.location, h.idp.srv.URL+"/auth?") {
		t.Errorf("redirection vers %q", s.location)
	}
	for k, want := range map[string]string{
		"client_id": clientID, "redirect_uri": publicURL + "/auth/callback", "response_type": "code",
		"code_challenge_method": "S256",
	} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, %q attendu", k, q.Get(k), want)
		}
	}
	if scope := q.Get("scope"); !strings.Contains(scope, "openid") || !strings.Contains(scope, "email") {
		t.Errorf("scope = %q", scope)
	}
	if len(s.state) < 43 || len(s.nonce) < 43 || len(s.challenge) != 43 || s.state == s.nonce {
		t.Errorf("state %q, nonce %q, code_challenge %q", s.state, s.nonce, s.challenge)
	}
	c := s.cookie
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" || c.MaxAge != 600 {
		t.Errorf("cookie de transaction : %+v", c)
	}

	var state, nonce, verifier string
	if err := h.pool.QueryRow(t.Context(),
		`SELECT state, nonce, code_verifier FROM noyau.oauth_transactions WHERE id_hash = $1`, hashOf(c.Value)).
		Scan(&state, &nonce, &verifier); err != nil {
		t.Fatalf("transaction introuvable par le SHA-256 du cookie : %v", err)
	}
	sum := sha256.Sum256([]byte(verifier))
	if state != s.state || nonce != s.nonce || b64(sum[:]) != s.challenge {
		t.Error("transaction différente des paramètres envoyés")
	}
	var plain int
	if err := h.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM noyau.oauth_transactions WHERE id_hash = convert_to($1, 'UTF8')`, c.Value).Scan(&plain); err != nil || plain != 0 {
		t.Errorf("identifiant de transaction stocké en clair (%d, %v)", plain, err)
	}
}

// Retour valide : session en base (hachée), cookie, transaction supprimée,
// redirection vers l'URL publique ; la session est ensuite reconnue.
func TestCallbackValid(t *testing.T) {
	h := newHarness(t)
	s := h.login()
	h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
	rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != publicURL+"/" {
		t.Fatalf("= %d %q, 302 vers %s/ attendu", rec.Code, rec.Header().Get("Location"), publicURL)
	}
	c := findCookie(rec, sessionName)
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" ||
		c.MaxAge != 7*24*3600 {
		t.Fatalf("cookie de session : %+v", c)
	}
	if raw, err := base64.RawURLEncoding.DecodeString(c.Value); err != nil || len(raw) != 32 {
		t.Fatalf("identifiant de session de %d octets, 32 attendus (%v)", len(raw), err)
	}
	if tc := findCookie(rec, txnName); tc == nil || tc.MaxAge >= 0 {
		t.Errorf("cookie de transaction non effacé : %+v", tc)
	}
	if n := h.count("noyau.oauth_transactions"); n != 0 {
		t.Errorf("%d transaction(s) restante(s)", n)
	}
	var email string
	if err := h.pool.QueryRow(t.Context(), `SELECT email FROM noyau.sessions WHERE id_hash = $1`, hashOf(c.Value)).
		Scan(&email); err != nil || email != "moi@example.com" {
		t.Fatalf("session introuvable par le SHA-256 du cookie : %q %v", email, err)
	}
	if sess, ok := h.authenticate(c); !ok || sess.Email != "moi@example.com" {
		t.Fatalf("session non reconnue : %+v %v", sess, ok)
	}
}

// Une ligne par cas d'échec de la matrice : aucune session n'est créée.
func TestCallbackFailures(t *testing.T) {
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	type tc struct {
		name     string
		run      func(h *harness) *httptest.ResponseRecorder
		want     int
		wantCode string
	}
	// valid lance une connexion, déclare le code avec mutate appliqué aux
	// revendications, et rejoue le retour.
	valid := func(mutate func(h *harness, s started, c map[string]any), g func(*grant)) func(h *harness) *httptest.ResponseRecorder {
		return func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			c := h.claims(s)
			if mutate != nil {
				mutate(h, s, c)
			}
			gr := grant{challenge: s.challenge, claims: c}
			if g != nil {
				g(&gr)
			}
			h.idp.issue(s.code, gr)
			return h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
		}
	}
	tests := []tc{
		{"autre adresse", valid(func(_ *harness, _ started, c map[string]any) { c["email"] = "autre@example.com" }, nil),
			http.StatusForbidden, "login_email_not_allowed"},
		{"adresse non vérifiée", valid(func(_ *harness, _ started, c map[string]any) { c["email_verified"] = false }, nil),
			http.StatusForbidden, "login_email_not_verified"},
		{"vérification absente", valid(func(_ *harness, _ started, c map[string]any) { delete(c, "email_verified") }, nil),
			http.StatusForbidden, "login_email_not_verified"},
		{"cookie absent", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			return h.callback(url.Values{"state": {s.state}, "code": {s.code}}, nil)
		}, http.StatusBadRequest, "login_state_invalid"},
		{"transaction inconnue", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			return h.callback(url.Values{"state": {s.state}, "code": {s.code}}, reqCookie(txnName, b64(make([]byte, 32))))
		}, http.StatusBadRequest, "login_state_invalid"},
		{"cookie mal formé", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			return h.callback(url.Values{"state": {s.state}, "code": {s.code}}, reqCookie(txnName, "x"))
		}, http.StatusBadRequest, "login_state_invalid"},
		{"state différent", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
			rec := h.callback(url.Values{"state": {s.state + "x"}, "code": {s.code}}, s.cookie)
			if n := h.count("noyau.oauth_transactions"); n != 0 {
				h.t.Errorf("transaction non consommée sur un échec : %d ligne(s)", n)
			}
			return rec
		}, http.StatusBadRequest, "login_state_invalid"},
		{"error sans cookie", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			rec := h.callback(url.Values{"state": {s.state}, "error": {"valeur-choisie-par-un-tiers"}}, nil)
			if strings.Contains(h.logs.String(), "valeur-choisie-par-un-tiers") {
				h.t.Errorf("paramètre error journalisé sans transaction valide : %s", h.logs.String())
			}
			return rec
		}, http.StatusBadRequest, "login_state_invalid"},
		{"error avec state différent", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			return h.callback(url.Values{"state": {s.state + "x"}, "error": {"access_denied"}}, s.cookie)
		}, http.StatusBadRequest, "login_state_invalid"},
		{"code absent", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			return h.callback(url.Values{"state": {s.state}}, s.cookie)
		}, http.StatusBadRequest, "login_state_invalid"},
		{"réponse sans ID token", valid(nil, func(g *grant) { g.noIDToken = true }),
			http.StatusBadRequest, "login_id_token_invalid"},
		{"state absent", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			return h.callback(url.Values{"code": {s.code}}, s.cookie)
		}, http.StatusBadRequest, "login_state_invalid"},
		{"transaction déjà utilisée (succès)", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
			if rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie); rec.Code != http.StatusFound {
				h.t.Fatalf("premier retour = %d", rec.Code)
			}
			if _, err := h.pool.Exec(context.Background(), `DELETE FROM noyau.sessions`); err != nil {
				h.t.Fatal(err)
			}
			h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
			return h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
		}, http.StatusBadRequest, "login_state_invalid"},
		{"transaction déjà utilisée (échec)", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			_ = h.callback(url.Values{"state": {s.state}, "error": {"access_denied"}}, s.cookie)
			h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
			return h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
		}, http.StatusBadRequest, "login_state_invalid"},
		{"transaction expirée", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			h.clock.advance(10*time.Minute + time.Second)
			h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
			rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
			if n := h.count("noyau.oauth_transactions"); n != 0 {
				h.t.Errorf("transaction expirée non supprimée : %d ligne(s)", n)
			}
			return rec
		}, http.StatusBadRequest, "login_expired"},
		{"refus chez le fournisseur", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			rec := h.callback(url.Values{"state": {s.state}, "error": {"access_denied"}}, s.cookie)
			if n := h.count("noyau.oauth_transactions"); n != 0 {
				h.t.Errorf("transaction non consommée sur un refus : %d ligne(s)", n)
			}
			return rec
		}, http.StatusForbidden, "login_denied"},
		{"signature invalide", valid(nil, func(g *grant) { g.key = otherKey }),
			http.StatusBadRequest, "login_id_token_invalid"},
		{"audience invalide", valid(func(_ *harness, _ started, c map[string]any) { c["aud"] = "autre-client" }, nil),
			http.StatusBadRequest, "login_id_token_invalid"},
		{"émetteur invalide", valid(func(_ *harness, _ started, c map[string]any) { c["iss"] = "https://evil.example.com" }, nil),
			http.StatusBadRequest, "login_id_token_invalid"},
		{"ID token expiré", valid(func(h *harness, _ started, c map[string]any) {
			c["exp"] = h.clock.Now().Add(-time.Minute).Unix()
		}, nil), http.StatusBadRequest, "login_id_token_invalid"},
		{"nonce différent", valid(func(_ *harness, _ started, c map[string]any) { c["nonce"] = "autre-nonce" }, nil),
			http.StatusBadRequest, "login_id_token_invalid"},
		{"nonce absent", valid(func(_ *harness, _ started, c map[string]any) { delete(c, "nonce") }, nil),
			http.StatusBadRequest, "login_id_token_invalid"},
		{"vérificateur PKCE refusé", valid(nil, func(g *grant) { g.challenge = "autre" }),
			http.StatusBadGateway, "login_provider_unavailable"},
		{"fournisseur en panne", func(h *harness) *httptest.ResponseRecorder {
			s := h.login()
			h.idp.mu.Lock()
			h.idp.fail = true
			h.idp.mu.Unlock()
			return h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
		}, http.StatusBadGateway, "login_provider_unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			rec := tt.run(h)
			if rec.Code != tt.want {
				t.Fatalf("= %d %q, %d attendu", rec.Code, rec.Body.String(), tt.want)
			}
			if code := errorCode(t, rec); code != tt.wantCode {
				t.Fatalf("error.code = %q, %q attendu", code, tt.wantCode)
			}
			if c := findCookie(rec, sessionName); c != nil {
				t.Fatalf("cookie de session posé sur un échec : %+v", c)
			}
			if c := findCookie(rec, txnName); c == nil || c.MaxAge >= 0 {
				t.Fatalf("cookie de transaction non effacé sur un échec : %+v", c)
			}
			if n := h.count("noyau.sessions"); n != 0 {
				t.Fatalf("%d session(s) créée(s) sur un échec", n)
			}
		})
	}
}

// Fournisseur injoignable : 502, et le détail journalisé ne contient pas le code.
func TestProviderUnreachableLogsWithoutCode(t *testing.T) {
	h := newHarness(t)
	s := h.login()
	h.idp.srv.Close()
	rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
	if rec.Code != http.StatusBadGateway || errorCode(t, rec) != "login_provider_unavailable" {
		t.Fatalf("= %d %q, 502 login_provider_unavailable attendu", rec.Code, rec.Body.String())
	}
	logs := h.logs.String()
	if !strings.Contains(logs, "échange du code en échec") {
		t.Fatalf("détail absent du journal : %s", logs)
	}
	if strings.Contains(logs, s.code) {
		t.Fatalf("le code figure dans le journal : %s", logs)
	}
}

// Expiration glissante : 11 h puis encore 11 h, acceptée ; 12 h sans
// activité, refusée ; au-delà de 7 jours, refusée malgré l'activité.
func TestSessionExpiry(t *testing.T) {
	t.Run("glissante", func(t *testing.T) {
		h := newHarness(t)
		c := h.complete()
		for i := range 2 {
			h.clock.advance(11 * time.Hour)
			if _, ok := h.authenticate(c); !ok {
				t.Fatalf("refusée après %d × 11 h d'inactivité", i+1)
			}
		}
	})
	t.Run("inactive", func(t *testing.T) {
		h := newHarness(t)
		c := h.complete()
		h.clock.advance(12 * time.Hour)
		if _, ok := h.authenticate(c); ok {
			t.Fatal("acceptée après 12 h sans requête")
		}
	})
	t.Run("sept jours", func(t *testing.T) {
		h := newHarness(t)
		c := h.complete()
		elapsed := time.Duration(0)
		for elapsed+11*time.Hour < 7*24*time.Hour {
			h.clock.advance(11 * time.Hour)
			elapsed += 11 * time.Hour
			if _, ok := h.authenticate(c); !ok {
				t.Fatalf("refusée à %v, avant 7 jours", elapsed)
			}
		}
		h.clock.advance(7*24*time.Hour - elapsed)
		if _, ok := h.authenticate(c); ok {
			t.Fatal("acceptée à 7 jours")
		}
	})
	t.Run("cookie absent ou forgé", func(t *testing.T) {
		h := newHarness(t)
		h.complete()
		for _, c := range []*http.Cookie{nil, reqCookie(sessionName, "x"), reqCookie(sessionName, b64(make([]byte, 32)))} {
			if _, ok := h.authenticate(c); ok {
				t.Fatalf("cookie %+v accepté", c)
			}
		}
	})
}

// Les lignes expirées des deux tables sont purgées au lancement suivant.
func TestLoginPurgesExpired(t *testing.T) {
	h := newHarness(t)
	h.complete()
	_ = h.login() // transaction laissée en plan
	h.clock.advance(13 * time.Hour)
	_ = h.login()
	if n := h.count("noyau.sessions"); n != 0 {
		t.Errorf("%d session(s) expirée(s) non purgée(s)", n)
	}
	if n := h.count("noyau.oauth_transactions"); n != 1 {
		t.Errorf("%d transaction(s), seule la nouvelle attendue", n)
	}
}

// Moi et déconnexion : la session suivante est refusée.
func TestMeAndLogout(t *testing.T) {
	h := newHarness(t)
	c := h.complete()
	sess, ok := h.authenticate(c)
	if !ok {
		t.Fatal("session refusée")
	}
	rec := httptest.NewRecorder()
	h.access.Me(rec, httptest.NewRequestWithContext(noyau.WithSession(t.Context(), sess), "GET", "/api/me", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"email":"moi@example.com"}` {
		t.Fatalf("me = %d %q", rec.Code, rec.Body.String())
	}

	r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/logout", nil)
	r.AddCookie(c)
	rec = httptest.NewRecorder()
	h.access.Logout(rec, r)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("déconnexion = %d, 204 attendu", rec.Code)
	}
	if cleared := findCookie(rec, sessionName); cleared == nil || cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Fatalf("cookie non effacé : %+v", cleared)
	}
	if n := h.count("noyau.sessions"); n != 0 {
		t.Fatalf("%d session(s) après déconnexion", n)
	}
	if _, ok := h.authenticate(c); ok {
		t.Fatal("session acceptée après déconnexion")
	}
}

// Base en panne pendant la lecture de la session : une erreur (que httpapi
// traduit en 503), jamais une ouverture.
func TestAuthenticateDatabaseDown(t *testing.T) {
	h := newHarness(t)
	c := h.complete()
	h.pool.Close()
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/api/me", nil)
	r.AddCookie(c)
	if _, ok, err := h.access.Authenticate(r); err == nil || ok {
		t.Fatalf("Authenticate base fermée = %v %v, erreur attendue", ok, err)
	}
}

// Le journal ne contient ni code, ni state, ni nonce, ni vérificateur PKCE,
// ni jeton, ni identifiant de transaction ou de session.
func TestLogsCarryNoSecret(t *testing.T) {
	h := newHarness(t)
	var secrets []string
	// Succès, puis les principaux échecs.
	s := h.login()
	h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
	rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
	session := findCookie(rec, sessionName)
	secrets = append(secrets, s.code, s.state, s.nonce, s.challenge, s.cookie.Value, session.Value)
	h.authenticate(session)

	for _, mutate := range []func(started, map[string]any){
		func(_ started, c map[string]any) { c["email"] = "autre@example.com" },
		func(_ started, c map[string]any) { c["nonce"] = "x" },
	} {
		s := h.login()
		c := h.claims(s)
		mutate(s, c)
		h.idp.issue(s.code, grant{challenge: s.challenge, claims: c})
		h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
		secrets = append(secrets, s.code, s.state, s.nonce, s.cookie.Value)
	}
	s = h.login()
	h.callback(url.Values{"state": {s.state + "x"}, "code": {s.code}}, s.cookie)
	secrets = append(secrets, s.code, s.state, s.cookie.Value)
	s = h.login()
	h.idp.mu.Lock()
	h.idp.fail = true
	h.idp.mu.Unlock()
	h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
	secrets = append(secrets, s.code, s.state, s.cookie.Value)

	r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/logout", nil)
	r.AddCookie(session)
	h.access.Logout(httptest.NewRecorder(), r)

	h.idp.mu.Lock()
	secrets = append(secrets, h.idp.secrets...)
	h.idp.mu.Unlock()
	secrets = append(secrets, clientSecret)

	logs := h.logs.String()
	if !strings.Contains(logs, "connexion réussie") || !strings.Contains(logs, "échange du code en échec") {
		t.Fatalf("journal incomplet, le test passerait à vide : %s", logs)
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(logs, secret) {
			t.Errorf("le journal contient %q :\n%s", secret, logs)
		}
	}
}

// Base en panne pendant la connexion ou la déconnexion : 503
// database_unavailable, et aucun cookie de session posé.
func TestHandlersDatabaseDown(t *testing.T) {
	h := newHarness(t)
	session := h.complete()
	s := h.login()
	h.idp.issue(s.code, grant{challenge: s.challenge, claims: h.claims(s)})
	h.pool.Close()

	rec := httptest.NewRecorder()
	h.access.Login(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/auth/login", nil))
	if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "database_unavailable" {
		t.Errorf("Login = %d %q, 503 database_unavailable attendu", rec.Code, rec.Body.String())
	}

	rec = h.callback(url.Values{"state": {s.state}, "code": {s.code}}, s.cookie)
	if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "database_unavailable" {
		t.Errorf("Callback = %d %q, 503 database_unavailable attendu", rec.Code, rec.Body.String())
	}
	if c := findCookie(rec, sessionName); c != nil {
		t.Errorf("Callback : cookie de session posé base en panne : %+v", c)
	}

	r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/logout", nil)
	r.AddCookie(session)
	rec = httptest.NewRecorder()
	h.access.Logout(rec, r)
	if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "database_unavailable" {
		t.Errorf("Logout = %d %q, 503 database_unavailable attendu", rec.Code, rec.Body.String())
	}
}

// Une session créée sous une adresse autorisée est refusée dès que
// ZOLTAR_ALLOWED_EMAIL change (même base, nouvel accès).
func TestSessionRefusedAfterAllowedEmailChange(t *testing.T) {
	h := newHarness(t)
	c := h.complete()
	if _, ok := h.authenticate(c); !ok {
		t.Fatal("session refusée avant le changement d'adresse")
	}
	h.access = h.newAccess("autre@example.com")
	if s, ok := h.authenticate(c); ok {
		t.Fatalf("session %+v acceptée après le changement d'adresse autorisée", s)
	}
	// Refusée, elle est supprimée : revenir à l'ancienne adresse ne la
	// ressuscite pas (rétrospective de l'epic 1, F5).
	var n int
	if err := h.pool.QueryRow(t.Context(), `SELECT count(*) FROM noyau.sessions WHERE id_hash = $1`,
		hashOf(c.Value)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("session refusée encore en base (%d ligne)", n)
	}
	h.access = h.newAccess(allowedEmail)
	if s, ok := h.authenticate(c); ok {
		t.Fatalf("session %+v acceptée après retour à l'ancienne adresse", s)
	}
}
