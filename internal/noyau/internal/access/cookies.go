package access

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"
)

// Noms des cookies. Le préfixe __Host- impose au navigateur Secure, Path=/ et
// l'absence de Domain : le cookie ne peut être ni posé ni lu par un
// sous-domaine.
const (
	SessionCookie     = "__Host-zoltar_session"
	TransactionCookie = "__Host-zoltar_login"
)

// idBytes est la taille des identifiants aléatoires : 256 bits.
const idBytes = 32

// newID tire un identifiant aléatoire de 256 bits, encodé pour un cookie ou
// une URL. crypto/rand.Read ne renvoie jamais d'erreur (Go ≥ 1.24).
func newID() string {
	b := make([]byte, idBytes)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashID renvoie le SHA-256 d'un identifiant porté par un cookie, seule forme
// stockée en base. ok est faux si la valeur n'est pas un identifiant de 256
// bits : inutile alors d'interroger la base.
func hashID(value string) (hash []byte, ok bool) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) != idBytes {
		return nil, false
	}
	sum := sha256.Sum256([]byte(value))
	return sum[:], true
}

// cookie construit un cookie HttpOnly, Secure, SameSite=Lax, Path=/, sans
// Domain, quel que soit l'environnement : aucune exemption.
func cookie(name, value string, maxAge time.Duration) *http.Cookie {
	c := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
	if maxAge > 0 {
		c.MaxAge = int(maxAge / time.Second)
	} else {
		c.MaxAge = -1 // Max-Age=0 : effacement immédiat
	}
	return c
}

// clearCookie efface un cookie, avec les mêmes attributs.
func clearCookie(name string) *http.Cookie { return cookie(name, "", 0) }
