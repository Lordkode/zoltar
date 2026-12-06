// Package crypto chiffre les jetons des sources au repos (AD-18) :
// AES-256-GCM, nonce aléatoire de 96 bits préfixé au texte chiffré
// (cipher.NewGCMWithRandomNonce), et données associées fournies par
// l'appelant (l'identifiant de la source) : un texte chiffré pour une source
// ne se déchiffre pas pour une autre.
//
// La clé (ZOLTAR_TOKEN_KEY) ne sert qu'aux jetons. Paquet technique de
// platform : il n'importe aucun module.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

// KeySize est la taille de la clé : 32 octets (AES-256).
const KeySize = 32

// Erreurs du chiffreur. Elles ne portent jamais ni la clé, ni le texte.
var (
	ErrKeySize = errors.New("clé de chiffrement des jetons : 32 octets attendus")
	ErrOpen    = errors.New("déchiffrement du jeton impossible : texte altéré, autre clé ou autres données associées")
)

// TokenCipher chiffre et déchiffre les jetons. Sûr en concurrence.
type TokenCipher struct {
	aead cipher.AEAD
}

// NewTokenCipher construit le chiffreur à partir d'une clé de KeySize octets.
func NewTokenCipher(key []byte) (*TokenCipher, error) {
	if len(key) != KeySize {
		return nil, ErrKeySize
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrKeySize
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &TokenCipher{aead: aead}, nil
}

// Seal chiffre plain avec les données associées aad ; le résultat porte son
// nonce. Deux appels avec le même texte donnent deux résultats différents.
func (c *TokenCipher) Seal(plain, aad []byte) []byte {
	// Nonce nil : NewGCMWithRandomNonce le tire lui-même à chaque appel.
	return c.aead.Seal(nil, nil, plain, aad) //nolint:gosec // G407 : nonce aléatoire interne, voir ci-dessus
}

// Open déchiffre ct, scellé par Seal avec les mêmes données associées.
// Texte altéré, autre clé ou autres données associées : ErrOpen.
func (c *TokenCipher) Open(ct, aad []byte) ([]byte, error) {
	plain, err := c.aead.Open(nil, nil, ct, aad)
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
