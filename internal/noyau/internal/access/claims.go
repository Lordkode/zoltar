package access

import (
	"crypto/subtle"
	"encoding/json"

	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// Erreurs de la connexion (matrice de la story 1.4).
var (
	errStateInvalid = httpx.BadRequest("login_state_invalid",
		"connexion invalide ou déjà utilisée : la relancer")
	errExpired = httpx.BadRequest("login_expired",
		"connexion expirée (plus de 10 minutes) : la relancer")
	errDenied = httpx.Forbidden("login_denied",
		"connexion refusée chez le fournisseur")
	errIDTokenInvalid = httpx.BadRequest("login_id_token_invalid",
		"jeton d'identité invalide")
	errProviderUnavailable = httpx.BadGateway("login_provider_unavailable",
		"fournisseur d'identité injoignable : réessayer plus tard")
	errEmailNotVerified = httpx.Forbidden("login_email_not_verified",
		"adresse e-mail non vérifiée chez le fournisseur")
	errEmailNotAllowed = httpx.Forbidden("login_email_not_allowed",
		"cette adresse n'est pas autorisée à se connecter")
	errDatabase = httpx.Unavailable("database_unavailable",
		"base de données indisponible")
)

// claims sont les revendications de l'ID token dont la connexion a besoin.
type claims struct {
	Email         string  `json:"email"`
	EmailVerified boolish `json:"email_verified"`
}

// boolish accepte un booléen JSON ou sa forme texte ("true"), que certains
// fournisseurs emploient. Toute autre valeur vaut faux.
type boolish bool

func (b *boolish) UnmarshalJSON(data []byte) error {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case bool:
		*b = boolish(v)
	case string:
		*b = v == "true"
	default:
		*b = false
	}
	return nil
}

// checkIdentity applique la règle d'accès (NFR-1) : adresse vérifiée chez le
// fournisseur et égale à l'adresse autorisée, sans tenir compte de la casse.
// Une adresse non vérifiée n'est pas comparée : rien ne prouve qu'elle
// appartient à celui qui se connecte.
func checkIdentity(c claims, allowed string) *httpx.Error {
	if !bool(c.EmailVerified) {
		return errEmailNotVerified
	}
	if c.Email == "" || !sameEmail(c.Email, allowed) {
		return errEmailNotAllowed
	}
	return nil
}

// sameEmail compare deux adresses sans tenir compte de la casse ASCII
// seulement. strings.EqualFold appliquerait le repliement Unicode (ſ U+017F
// → s, K U+212A → k) : une adresse distincte égalerait l'adresse autorisée.
// Un octet non ASCII doit donc être identique.
func sameEmail(a, b string) bool {
	if a == "" || len(a) != len(b) {
		return false
	}
	for i := range len(a) {
		if lowerASCII(a[i]) != lowerASCII(b[i]) {
			return false
		}
	}
	return true
}

func lowerASCII(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// equalSecret compare deux secrets en temps constant (state, nonce).
func equalSecret(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
