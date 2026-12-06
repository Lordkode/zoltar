//go:build integration

// Tests d'intégration des sources (story 2.1) : vraie base (pgtest), faux
// serveur de jetons (httptest), vrai chiffreur. Aucun appel à Google. Une
// ligne par cas de la matrice, plus le chiffrement au repos, la reconnexion,
// la bascule qui garde le jeton et le contenu du journal et des réponses.
package noyau_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/crypto"
	"github.com/Lordkode/zoltar/internal/platform/pgtest"
)

const (
	srcClientID     = "client-des-sources"
	srcClientSecret = "secret-des-sources"
	calendarScope   = "https://www.googleapis.com/auth/calendar.readonly"
	srcCallbackURI  = publicURL + "/api/admin/sources/oauth/callback"
)

// tokenGrant est ce que le faux serveur de jetons associe à un code.
type tokenGrant struct {
	challenge string
	scope     string // champ scope de la réponse
	noRefresh bool   // réponse sans refresh_token
}

// tokenServer est le faux point de terminaison de jeton des sources.
type tokenServer struct {
	srv     *httptest.Server
	mu      sync.Mutex
	grants  map[string]tokenGrant
	fail    bool     // répond 500
	secrets []string // valeurs reçues ou émises, jamais journalisées ni répondues
	issued  []string // jetons de rafraîchissement émis, dans l'ordre
}

func newTokenServer(t *testing.T) *tokenServer {
	t.Helper()
	ts := &tokenServer{grants: map[string]tokenGrant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", ts.token)
	ts.srv = httptest.NewServer(mux)
	t.Cleanup(ts.srv.Close)
	return ts
}

func (ts *tokenServer) token(w http.ResponseWriter, r *http.Request) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	code := r.PostForm.Get("code")
	ts.secrets = append(ts.secrets, code, r.PostForm.Get("code_verifier"))
	if ts.fail {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"server_error"}`))
		return
	}
	g, ok := ts.grants[code]
	delete(ts.grants, code)
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !ok || r.PostForm.Get("grant_type") != "authorization_code" ||
		r.PostForm.Get("client_id") != srcClientID || r.PostForm.Get("client_secret") != srcClientSecret ||
		r.PostForm.Get("redirect_uri") != srcCallbackURI ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	access, refresh := "acces-"+rand.Text(), "rafraichissement-"+rand.Text()
	ts.secrets = append(ts.secrets, access, refresh)
	body := map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 3599, "scope": g.scope}
	if !g.noRefresh {
		body["refresh_token"] = refresh
		ts.issued = append(ts.issued, refresh)
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (ts *tokenServer) issue(code string, g tokenGrant) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.grants[code] = g
}

func (ts *tokenServer) setFail(fail bool) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.fail = fail
}

func (ts *tokenServer) allSecrets() []string {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return append([]string(nil), ts.secrets...)
}

func (ts *tokenServer) lastRefresh() string {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.issued[len(ts.issued)-1]
}

type srcHarness struct {
	t       *testing.T
	pool    *pgxpool.Pool
	clock   *clock
	tokens  *tokenServer
	cipher  *crypto.TokenCipher
	flagOn  bool // état de source_google_calendar
	svc     *noyau.SourcesService
	logs    *syncBuffer
	session *http.Cookie
	bodies  []string // corps de toutes les réponses
	mu      sync.Mutex
}

func newSrcHarness(t *testing.T) *srcHarness {
	t.Helper()
	cipher, err := crypto.NewTokenCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	h := &srcHarness{
		t:       t,
		pool:    pgtest.New(t),
		clock:   &clock{now: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)},
		tokens:  newTokenServer(t),
		cipher:  cipher,
		flagOn:  true,
		logs:    &syncBuffer{},
		session: reqCookie(sessionName, newSessionValue()),
	}
	h.svc = noyau.NewSources(h.pool, flagsFunc(func(f noyau.Flag) bool {
		return f == noyau.SourceGoogleCalendar && h.flagOn
	}), cipher, noyau.SourcesConfig{
		PublicURL:    publicURL,
		ClientID:     srcClientID,
		ClientSecret: srcClientSecret,
		AuthURL:      h.tokens.srv.URL + "/auth",
		TokenURL:     h.tokens.srv.URL + "/token",
		HTTPClient:   h.tokens.srv.Client(),
	}, h.clock.Now, uuid.NewV7, slog.New(slog.NewJSONHandler(h.logs, nil)))
	return h
}

func newSessionValue() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// do appelle handler comme le ferait httpapi (motif {id} compris), avec le
// cookie de session c s'il n'est pas nil, et garde le corps de la réponse.
func (h *srcHarness) do(handler http.HandlerFunc, method, target, id, body string, c *http.Cookie) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequestWithContext(h.t.Context(), method, target, strings.NewReader(body))
	if id != "" {
		r.SetPathValue("id", id)
	}
	if c != nil {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	handler(rec, r)
	h.mu.Lock()
	h.bodies = append(h.bodies, rec.Body.String())
	h.mu.Unlock()
	return rec
}

// sourceBody est la forme JSON d'une source.
type sourceBody struct {
	ID          uuid.UUID  `json:"id"`
	ClientID    uuid.UUID  `json:"client_id"`
	Kind        string     `json:"kind"`
	Label       string     `json:"label"`
	Enabled     bool       `json:"enabled"`
	Connected   bool       `json:"connected"`
	ConnectedAt *time.Time `json:"connected_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func decodeSource(t *testing.T, rec *httptest.ResponseRecorder) sourceBody {
	t.Helper()
	var s sourceBody
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatalf("corps %q : %v", rec.Body.String(), err)
	}
	return s
}

// declare déclare une source du contexte perso et renvoie son id.
func (h *srcHarness) declare(label string) uuid.UUID {
	h.t.Helper()
	rec := h.do(h.svc.DeclareSource, "POST", "/api/admin/sources", "",
		`{"client_id":"`+noyau.PersonalClientID().String()+`","kind":"google_calendar","label":"`+label+`"}`, h.session)
	if rec.Code != http.StatusCreated {
		h.t.Fatalf("déclaration = %d %q", rec.Code, rec.Body.String())
	}
	return decodeSource(h.t, rec).ID
}

// srcStarted est une connexion de source lancée.
type srcStarted struct {
	location               *url.URL
	state, challenge, code string
}

func (h *srcHarness) start(id uuid.UUID) srcStarted {
	h.t.Helper()
	rec := h.do(h.svc.StartSourceOAuth, "GET", "/api/admin/sources/"+id.String()+"/oauth/start", id.String(), "", h.session)
	if rec.Code != http.StatusFound {
		h.t.Fatalf("lancement = %d %q, 302 attendu", rec.Code, rec.Body.String())
	}
	h.mu.Lock()
	h.bodies = h.bodies[:len(h.bodies)-1] // corps de la redirection : il porte le state, à destination de Google
	h.mu.Unlock()
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		h.t.Fatal(err)
	}
	q := loc.Query()
	return srcStarted{location: loc, state: q.Get("state"), challenge: q.Get("code_challenge"), code: "code-" + rand.Text()}
}

func (h *srcHarness) callback(q url.Values, c *http.Cookie) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(h.svc.SourceOAuthCallback, "GET", "/api/admin/sources/oauth/callback?"+q.Encode(), "", "", c)
}

// connect mène une connexion valide à son terme.
func (h *srcHarness) connect(id uuid.UUID) sourceBody {
	h.t.Helper()
	s := h.start(id)
	h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: calendarScope})
	rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, h.session)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		h.t.Fatalf("retour valide = %d %q %v, 200 no-store attendu", rec.Code, rec.Body.String(), rec.Header())
	}
	return decodeSource(h.t, rec)
}

// ciphertext lit le jeton chiffré de la source ; nil s'il n'y en a pas.
func (h *srcHarness) ciphertext(id uuid.UUID) []byte {
	h.t.Helper()
	var ct []byte
	err := h.pool.QueryRow(h.t.Context(), `SELECT ciphertext FROM noyau.source_tokens WHERE source_id = $1`, id.String()).Scan(&ct)
	if err != nil && !strings.Contains(err.Error(), "no rows") {
		h.t.Fatal(err)
	}
	return ct
}

func (h *srcHarness) count(table string) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(h.t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

// flagsFunc adapte une fonction au port noyau.Flags.
type flagsFunc func(noyau.Flag) bool

func (f flagsFunc) Enabled(_ context.Context, fl noyau.Flag) (bool, error) { return f(fl), nil }

// Déclarer, lister, désactiver et réactiver : le jeton d'une source connectée
// est gardé tel quel.
func TestSourcesAdmin(t *testing.T) {
	h := newSrcHarness(t)
	id := h.declare("  Agenda perso ")
	rec := h.do(h.svc.ListSources, "GET", "/api/admin/sources", "", "", h.session)
	var list struct{ Sources []sourceBody }
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 || len(list.Sources) != 1 {
		t.Fatalf("liste = %d %q", rec.Code, rec.Body.String())
	}
	s := list.Sources[0]
	if s.ID != id || s.ClientID != noyau.PersonalClientID() || s.Kind != "google_calendar" || s.Label != "Agenda perso" ||
		!s.Enabled || s.Connected || s.ConnectedAt != nil || !s.CreatedAt.Equal(h.clock.Now()) || id[6]>>4 != 7 {
		t.Fatalf("source listée : %+v", s)
	}

	h.connect(id)
	before := h.ciphertext(id)
	off := decodeSource(t, h.do(h.svc.DisableSource, "POST", "/x", id.String(), "", h.session))
	on := decodeSource(t, h.do(h.svc.EnableSource, "POST", "/x", id.String(), "", h.session))
	if off.Enabled || !off.Connected || !on.Enabled || !on.Connected {
		t.Fatalf("désactivée %+v, réactivée %+v", off, on)
	}
	if after := h.ciphertext(id); !bytes.Equal(before, after) {
		t.Fatal("la bascule a modifié le jeton")
	}
	for _, handler := range []http.HandlerFunc{h.svc.EnableSource, h.svc.DisableSource} {
		rec := h.do(handler, "POST", "/x", uuid.NewV7().String(), "", h.session)
		if rec.Code != 404 || errorCode(t, rec) != "source_not_found" {
			t.Errorf("source inconnue = %d %q", rec.Code, rec.Body.String())
		}
	}
}

// Lancement : flag désactivé, 404 feature_disabled ; activé, 302 vers le
// fournisseur avec le seul droit calendar.readonly, PKCE S256, accès hors
// ligne et consentement ; transaction liée à la session, repérée par le
// SHA-256 du state.
func TestSourceOAuthStart(t *testing.T) {
	h := newSrcHarness(t)
	id := h.declare("Agenda perso")

	h.flagOn = false
	rec := h.do(h.svc.StartSourceOAuth, "GET", "/x", id.String(), "", h.session)
	if rec.Code != 404 || errorCode(t, rec) != "feature_disabled" || h.count("noyau.source_oauth_transactions") != 0 {
		t.Fatalf("flag désactivé = %d %q", rec.Code, rec.Body.String())
	}
	h.flagOn = true
	rec = h.do(h.svc.StartSourceOAuth, "GET", "/x", uuid.NewV7().String(), "", h.session)
	if rec.Code != 404 || errorCode(t, rec) != "source_not_found" || h.count("noyau.source_oauth_transactions") != 0 {
		t.Fatalf("source inconnue = %d %q", rec.Code, rec.Body.String())
	}

	s := h.start(id)
	if !strings.HasPrefix(s.location.String(), h.tokens.srv.URL+"/auth?") {
		t.Errorf("redirection vers %s", s.location)
	}
	q := s.location.Query()
	for k, want := range map[string]string{
		"client_id": srcClientID, "redirect_uri": srcCallbackURI, "response_type": "code",
		"scope": calendarScope, "code_challenge_method": "S256", "access_type": "offline", "prompt": "consent",
	} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, %q attendu", k, q.Get(k), want)
		}
	}
	if q.Has("nonce") || q.Has("include_granted_scopes") || len(s.state) != 43 || len(s.challenge) != 43 {
		t.Errorf("paramètres : %v", q)
	}
	var (
		sourceID string
		session  []byte
		verifier string
		created  time.Time
	)
	if err := h.pool.QueryRow(t.Context(),
		`SELECT source_id::text, session_hash, code_verifier, created_at FROM noyau.source_oauth_transactions
		 WHERE state_hash = $1`, hashOf(s.state)).Scan(&sourceID, &session, &verifier, &created); err != nil {
		t.Fatalf("transaction introuvable par le SHA-256 du state : %v", err)
	}
	sum := sha256.Sum256([]byte(verifier))
	if sourceID != id.String() || !bytes.Equal(session, hashOf(h.session.Value)) || b64(sum[:]) != s.challenge ||
		!created.Equal(h.clock.Now()) {
		t.Error("transaction différente des paramètres envoyés")
	}
}

// Retour réussi : 200 et la source connectée ; le jeton est chiffré (le
// clair n'est pas en base), ne se déchiffre qu'avec l'id de sa source, et
// porte le jeton de rafraîchissement et l'échéance de l'horloge injectée.
// Reconnecter garde l'id et remplace le jeton.
func TestSourceOAuthCallbackValid(t *testing.T) {
	h := newSrcHarness(t)
	id := h.declare("Agenda perso")
	other := h.declare("Autre agenda")
	got := h.connect(id)
	if got.ID != id || !got.Connected || got.ConnectedAt == nil || !got.ConnectedAt.Equal(h.clock.Now()) || !got.Enabled {
		t.Fatalf("source connectée : %+v", got)
	}
	if h.count("noyau.source_oauth_transactions") != 0 {
		t.Error("transaction non consommée")
	}
	first := h.tokens.lastRefresh()
	ct := h.ciphertext(id)
	for _, secret := range h.tokens.allSecrets() {
		if bytes.Contains(ct, []byte(secret)) {
			t.Fatal("le texte chiffré contient un secret en clair")
		}
	}
	var plainInDB int
	if err := h.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM noyau.source_tokens WHERE position(convert_to($1, 'UTF8') in ciphertext) > 0`, first).
		Scan(&plainInDB); err != nil || plainInDB != 0 {
		t.Fatalf("jeton de rafraîchissement en clair en base (%d, %v)", plainInDB, err)
	}
	plain, err := h.cipher.Open(ct, id[:])
	if err != nil {
		t.Fatalf("déchiffrement avec l'id de la source : %v", err)
	}
	var tok struct {
		RefreshToken string    `json:"refresh_token"`
		Expiry       time.Time `json:"expiry"`
	}
	if err := json.Unmarshal(plain, &tok); err != nil || tok.RefreshToken != first ||
		!tok.Expiry.Equal(h.clock.Now().Add(3599*time.Second)) {
		t.Fatalf("jeton déchiffré : refresh %v, échéance %v (%v)", tok.RefreshToken == first, tok.Expiry, err)
	}
	if _, err := h.cipher.Open(ct, other[:]); err == nil {
		t.Fatal("jeton déchiffré avec l'id d'une autre source")
	}

	h.clock.advance(time.Hour)
	again := h.connect(id)
	if again.ID != id || !again.ConnectedAt.Equal(h.clock.Now()) || h.count("noyau.source_tokens") != 1 ||
		h.count("noyau.sources") != 2 {
		t.Fatalf("reconnexion : %+v", again)
	}
	plain, err = h.cipher.Open(h.ciphertext(id), id[:])
	if err != nil || !bytes.Contains(plain, []byte(h.tokens.lastRefresh())) || bytes.Contains(plain, []byte(first)) {
		t.Fatalf("reconnexion : ancien jeton non remplacé (%v)", err)
	}
}

// Fenêtre de 10 minutes : un retour à 10 min moins 1 s réussit.
func TestSourceOAuthCallbackJustInTime(t *testing.T) {
	h := newSrcHarness(t)
	id := h.declare("Agenda perso")
	s := h.start(id)
	h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: calendarScope})
	h.clock.advance(10*time.Minute - time.Second)
	rec := h.callback(url.Values{"state": {s.state}, "code": {s.code}}, h.session)
	if rec.Code != http.StatusOK || !decodeSource(t, rec).Connected || h.count("noyau.source_tokens") != 1 {
		t.Fatalf("retour à 10 min moins 1 s = %d %q, 200 attendu", rec.Code, rec.Body.String())
	}
}

// Chaque lancement purge les transactions expirées et garde les autres.
func TestSourceOAuthStartPurgesExpired(t *testing.T) {
	h := newSrcHarness(t)
	id := h.declare("Agenda perso")
	expired := h.start(id)
	h.clock.advance(10*time.Minute - time.Second)
	fresh := h.start(id)
	h.clock.advance(time.Second) // la première a 10 min, la seconde 1 s
	_ = h.start(id)
	exists := func(state string) bool {
		var n int
		if err := h.pool.QueryRow(t.Context(),
			`SELECT count(*) FROM noyau.source_oauth_transactions WHERE state_hash = $1`, hashOf(state)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	if exists(expired.state) {
		t.Error("transaction expirée non purgée")
	}
	if !exists(fresh.state) {
		t.Error("transaction encore valable purgée")
	}
}

// Chaque refus de la matrice : erreur typée, rien n'est stocké. À la fin,
// aucun jeton, code, state, vérificateur ni identifiant de session dans le
// journal ni dans une réponse.
func TestSourceOAuthCallbackMatrix(t *testing.T) {
	h := newSrcHarness(t)
	id := h.declare("Agenda perso")
	var secrets []string
	valid := func(s srcStarted) url.Values { return url.Values{"state": {s.state}, "code": {s.code}} }

	for _, tc := range []struct {
		name   string
		run    func() *httptest.ResponseRecorder
		status int
		code   string
	}{
		{"state inconnu", func() *httptest.ResponseRecorder {
			return h.callback(url.Values{"state": {newSessionValue()}, "code": {"code-x"}}, h.session)
		}, 400, "source_oauth_state_invalid"},
		{"sans state", func() *httptest.ResponseRecorder {
			return h.callback(url.Values{"code": {"code-x"}}, h.session)
		}, 400, "source_oauth_state_invalid"},
		{"autre session", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: calendarScope})
			return h.callback(valid(s), reqCookie(sessionName, newSessionValue()))
		}, 400, "source_oauth_state_invalid"},
		{"sans session", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			return h.callback(valid(s), nil)
		}, 400, "source_oauth_state_invalid"},
		{"déjà utilisé", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			if rec := h.callback(url.Values{"state": {s.state}, "error": {"access_denied"}}, h.session); rec.Code != 400 {
				t.Fatalf("premier retour = %d", rec.Code)
			}
			h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: calendarScope})
			return h.callback(valid(s), h.session)
		}, 400, "source_oauth_state_invalid"},
		{"code absent", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			return h.callback(url.Values{"state": {s.state}}, h.session)
		}, 400, "source_oauth_state_invalid"},
		{"expiré", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: calendarScope})
			h.clock.advance(10 * time.Minute)
			return h.callback(valid(s), h.session)
		}, 400, "source_oauth_expired"},
		{"flag désactivé entre lancement et retour", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: calendarScope})
			h.flagOn = false
			defer func() { h.flagOn = true }()
			rec := h.callback(valid(s), h.session)
			// Transaction non consommée : elle expirera ; on la retire pour
			// garder le compte final.
			if n := h.count("noyau.source_oauth_transactions"); n != 1 {
				t.Errorf("%d transaction(s), la transaction non consommée attendue", n)
			}
			if _, err := h.pool.Exec(t.Context(), `DELETE FROM noyau.source_oauth_transactions`); err != nil {
				t.Fatal(err)
			}
			return rec
		}, 404, "feature_disabled"},
		{"refus chez Google", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			return h.callback(url.Values{"state": {s.state}, "error": {"access_denied"}}, h.session)
		}, 400, "source_oauth_denied"},
		{"droit décoché", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: "openid email"})
			return h.callback(valid(s), h.session)
		}, 400, "source_oauth_scope_missing"},
		{"sans jeton de rafraîchissement", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			h.tokens.issue(s.code, tokenGrant{challenge: s.challenge, scope: calendarScope, noRefresh: true})
			return h.callback(valid(s), h.session)
		}, 400, "source_oauth_scope_missing"},
		{"code refusé par le fournisseur", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			return h.callback(valid(s), h.session) // aucun grant : invalid_grant
		}, 502, "source_oauth_provider_unavailable"},
		{"Google injoignable", func() *httptest.ResponseRecorder {
			s := h.start(id)
			secrets = append(secrets, s.state)
			h.tokens.setFail(true)
			defer h.tokens.setFail(false)
			return h.callback(valid(s), h.session)
		}, 502, "source_oauth_provider_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := tc.run()
			if rec.Code != tc.status || errorCode(t, rec) != tc.code {
				t.Fatalf("= %d %q, %d %s attendu", rec.Code, rec.Body.String(), tc.status, tc.code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control %q, no-store attendu", cc)
			}
			if n := h.count("noyau.source_tokens"); n != 0 {
				t.Fatalf("%d jeton(s) stocké(s) sur un refus", n)
			}
		})
	}
	if n := h.count("noyau.source_oauth_transactions"); n != 0 {
		t.Errorf("%d transaction(s) non consommée(s)", n)
	}
	// Une connexion réussie pour que le journal porte aussi ce cas.
	h.connect(id)

	logs := h.logs.String()
	secrets = append(append(secrets, h.tokens.allSecrets()...), h.session.Value, b64(hashOf(h.session.Value)))
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		if strings.Contains(logs, secret) {
			t.Errorf("journal : secret %q présent", secret)
		}
		for _, body := range h.bodies {
			if strings.Contains(body, secret) {
				t.Errorf("réponse %q : secret présent", body)
			}
		}
	}
	for _, want := range []string{"source connectée", "access_denied", "source_id"} {
		if !strings.Contains(logs, want) {
			t.Errorf("journal sans %q : %s", want, logs)
		}
	}
}
