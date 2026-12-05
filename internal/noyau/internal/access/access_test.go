package access

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewIDIs256Bits(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		id := newID()
		h, ok := hashID(id)
		if !ok || len(h) != sha256.Size {
			t.Fatalf("newID() = %q : hashID %x %v", id, h, ok)
		}
		if seen[id] {
			t.Fatalf("identifiant répété : %q", id)
		}
		seen[id] = true
	}
}

func TestHashIDRejectsMalformed(t *testing.T) {
	short := newID()[:20]
	for _, v := range []string{"", "x", short, newID() + "AA", "!!!!", strings.Repeat("A", 43) + "="} {
		if _, ok := hashID(v); ok {
			t.Errorf("hashID(%q) accepté", v)
		}
	}
	id := newID()
	h1, _ := hashID(id)
	h2, _ := hashID(id)
	if string(h1) != string(h2) {
		t.Fatal("hashID non déterministe")
	}
	sum := sha256.Sum256([]byte(id))
	if string(h1) != string(sum[:]) {
		t.Fatal("hashID n'est pas le SHA-256 de la valeur du cookie")
	}
}

// Attributs exigés : HttpOnly, Secure, SameSite=Lax, Path=/, sans Domain.
func TestCookieAttributes(t *testing.T) {
	for name, c := range map[string]*http.Cookie{
		"session":     cookie(SessionCookie, "v", SessionMaxAge),
		"transaction": cookie(TransactionCookie, "v", TransactionTTL),
		"effacement":  clearCookie(SessionCookie),
	} {
		rec := httptest.NewRecorder()
		http.SetCookie(rec, c)
		line := rec.Header().Get("Set-Cookie")
		for _, want := range []string{"HttpOnly", "Secure", "SameSite=Lax", "Path=/"} {
			if !strings.Contains(line, want) {
				t.Errorf("%s : %q sans %s", name, line, want)
			}
		}
		if strings.Contains(line, "Domain") {
			t.Errorf("%s : %q porte un Domain", name, line)
		}
		if !strings.HasPrefix(line, "__Host-") {
			t.Errorf("%s : %q sans préfixe __Host-", name, line)
		}
	}
	check := func(c *http.Cookie, want string) {
		rec := httptest.NewRecorder()
		http.SetCookie(rec, c)
		if line := rec.Header().Get("Set-Cookie"); !strings.Contains(line, want) {
			t.Errorf("%q : %s attendu", line, want)
		}
	}
	check(cookie(SessionCookie, "v", SessionMaxAge), "Max-Age=604800")
	check(cookie(TransactionCookie, "v", TransactionTTL), "Max-Age=600")
	check(clearCookie(TransactionCookie), "Max-Age=0")
}

func TestClaims(t *testing.T) {
	const allowed = "Moi@Example.com"
	tests := []struct {
		name string
		json string
		want error // nil : admise
	}{
		{"admise", `{"email":"moi@example.com","email_verified":true}`, nil},
		{"admise, casse différente", `{"email":"MOI@EXAMPLE.COM","email_verified":true}`, nil},
		{"vérifiée en texte", `{"email":"moi@example.com","email_verified":"true"}`, nil},
		{"autre adresse", `{"email":"autre@example.com","email_verified":true}`, errEmailNotAllowed},
		{"préfixe de l'adresse", `{"email":"moi@example.com.evil","email_verified":true}`, errEmailNotAllowed},
		{"adresse vide", `{"email":"","email_verified":true}`, errEmailNotAllowed},
		{"non vérifiée", `{"email":"moi@example.com","email_verified":false}`, errEmailNotVerified},
		{"vérification absente", `{"email":"moi@example.com"}`, errEmailNotVerified},
		{"vérification en texte faux", `{"email":"moi@example.com","email_verified":"false"}`, errEmailNotVerified},
		{"vérification numérique", `{"email":"moi@example.com","email_verified":1}`, errEmailNotVerified},
		{"autre adresse non vérifiée", `{"email":"autre@example.com","email_verified":false}`, errEmailNotVerified},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c claims
			if err := json.Unmarshal([]byte(tt.json), &c); err != nil {
				t.Fatalf("décodage : %v", err)
			}
			got := checkIdentity(c, allowed)
			if (got == nil) != (tt.want == nil) || (got != nil && !errors.Is(got, tt.want)) {
				t.Fatalf("checkIdentity = %v, %v attendu", got, tt.want)
			}
		})
	}
}

func TestEqualSecret(t *testing.T) {
	if !equalSecret("abc", "abc") || equalSecret("abc", "abd") || equalSecret("", "abc") || equalSecret("abc", "") {
		t.Fatal("equalSecret incorrect")
	}
}

func TestDurations(t *testing.T) {
	if TransactionTTL != 10*time.Minute || SessionIdle != 12*time.Hour || SessionMaxAge != 7*24*time.Hour {
		t.Fatal("durées de vie différentes d'AD-16")
	}
}

// Seule la casse ASCII est ignorée : ſ (U+017F) et K (U+212A) ne se replient
// pas sur s et k.
func TestSameEmailASCIIOnly(t *testing.T) {
	const (
		longS  = "\u017f" // ſ, repliée sur s par strings.EqualFold
		kelvin = "\u212a" // K, repliée sur k par strings.EqualFold
	)
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"moi@example.com", "MOI@Example.COM", true},
		{longS + "am@example.com", "sam@example.com", false},
		{longS + "am@example.com", "SAM@example.com", false},
		{kelvin + "im@example.com", "kim@example.com", false},
		{kelvin + "im@example.com", "Kim@example.com", false},
		{kelvin + "im@example.com", kelvin + "im@example.com", true},
		{"\u00e9mile@example.com", "\u00e9mile@example.com", true},
		{"\u00e9mile@example.com", "\u00c9mile@example.com", false},
		{"", "", false},
	} {
		if got := sameEmail(tc.a, tc.b); got != tc.want {
			t.Errorf("sameEmail(%q, %q) = %v, %v attendu", tc.a, tc.b, got, tc.want)
		}
	}
	for _, tc := range []struct{ email, allowed string }{
		{longS + "am@example.com", "sam@example.com"},
		{kelvin + "im@example.com", "kim@example.com"},
	} {
		c := claims{Email: tc.email, EmailVerified: true}
		if err := checkIdentity(c, tc.allowed); !errors.Is(err, errEmailNotAllowed) {
			t.Errorf("checkIdentity(%q, %q) = %v, refus attendu", tc.email, tc.allowed, err)
		}
	}
}
