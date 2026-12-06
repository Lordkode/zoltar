package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func key(b byte) []byte { return bytes.Repeat([]byte{b}, KeySize) }

func cipherFor(t *testing.T, k []byte) *TokenCipher {
	t.Helper()
	c, err := NewTokenCipher(k)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Aller-retour : le texte chiffré ne contient pas le clair, porte un nonce
// aléatoire, et se déchiffre avec les mêmes données associées.
func TestRoundTrip(t *testing.T) {
	c := cipherFor(t, key(1))
	plain := []byte(`{"access_token":"jeton-secret","refresh_token":"rafraichissement"}`)
	aad := []byte("source-1")
	ct := c.Seal(plain, aad)
	if bytes.Contains(ct, []byte("jeton-secret")) || bytes.Contains(ct, []byte("rafraichissement")) {
		t.Fatal("le texte chiffré contient le clair")
	}
	if len(ct) != len(plain)+28 {
		t.Errorf("%d octets, %d attendus (nonce de 12 et tag de 16)", len(ct), len(plain)+28)
	}
	if again := c.Seal(plain, aad); bytes.Equal(again, ct) {
		t.Error("deux chiffrements identiques : nonce non aléatoire")
	}
	got, err := c.Open(ct, aad)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

// Autres données associées, texte altéré ou autre clé : rejeté.
func TestOpenRejects(t *testing.T) {
	c := cipherFor(t, key(1))
	ct := c.Seal([]byte("jeton"), []byte("source-1"))

	if _, err := c.Open(ct, []byte("source-2")); !errors.Is(err, ErrOpen) {
		t.Errorf("autre AAD : %v, ErrOpen attendue", err)
	}
	for i := range ct {
		altered := bytes.Clone(ct)
		altered[i] ^= 0x01
		if _, err := c.Open(altered, []byte("source-1")); !errors.Is(err, ErrOpen) {
			t.Fatalf("octet %d altéré : %v, ErrOpen attendue", i, err)
		}
	}
	if _, err := c.Open(ct[:10], []byte("source-1")); !errors.Is(err, ErrOpen) {
		t.Errorf("texte tronqué : %v, ErrOpen attendue", err)
	}
	if _, err := cipherFor(t, key(2)).Open(ct, []byte("source-1")); !errors.Is(err, ErrOpen) {
		t.Errorf("autre clé : %v, ErrOpen attendue", err)
	}
}

// Seule une clé de 32 octets est acceptée (AES-256, jamais 128 ni 192).
func TestKeySize(t *testing.T) {
	for _, n := range []int{0, 16, 24, 31, 33, 64} {
		if _, err := NewTokenCipher(bytes.Repeat([]byte{1}, n)); !errors.Is(err, ErrKeySize) {
			t.Errorf("clé de %d octets : %v, ErrKeySize attendue", n, err)
		}
	}
}
