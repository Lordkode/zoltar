package access

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// dbTimeout borne les requêtes en base des routes de connexion.
const dbTimeout = 2 * time.Second

// Authenticate lit le cookie de session et prolonge la session si elle est
// valide. Une erreur signale une panne, jamais une session absente.
func (s *Service) Authenticate(r *http.Request) (email string, ok bool, err error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return "", false, nil
	}
	idHash, valid := hashID(c.Value)
	if !valid {
		return "", false, nil
	}
	email, ok, err = s.touchSession(r.Context(), idHash, s.now())
	if err != nil || !ok {
		return "", false, err
	}
	// Adresse autorisée changée depuis la connexion : la session ne vaut plus,
	// elle est supprimée pour ne pas revivre si l'adresse revient.
	if !sameEmail(email, s.allowed) {
		if err := s.deleteSession(r.Context(), idHash); err != nil {
			return "", false, err
		}
		return "", false, nil
	}
	return email, true, nil
}

// Login lance la connexion : purge, transaction en base, cookie de
// transaction, puis redirection vers le fournisseur avec state, nonce et
// code_challenge S256.
func (s *Service) Login(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	now := s.now()
	if err := s.purge(ctx, now); err != nil {
		s.fail(w, errors.Join(errDatabase, err))
		return
	}
	id := newID()
	idHash, _ := hashID(id)
	t := transaction{state: newID(), nonce: newID(), verifier: oauth2.GenerateVerifier(), createdAt: now}
	if err := s.insertTransaction(ctx, idHash, t); err != nil {
		s.fail(w, errors.Join(errDatabase, err))
		return
	}
	http.SetCookie(w, cookie(TransactionCookie, id, TransactionTTL))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, s.oauth.AuthCodeURL(t.state, oidc.Nonce(t.nonce), oauth2.S256ChallengeOption(t.verifier)),
		http.StatusFound)
}

// Callback traite le retour du fournisseur. La transaction est consommée dès
// l'entrée, réussite ou non ; le cookie de transaction est toujours effacé.
// Succès : session en base, cookie de session, 302 vers l'URL publique.
func (s *Service) Callback(w http.ResponseWriter, r *http.Request) {
	// Un seul budget pour tout le retour : chaque étape en tire son délai, et
	// leur somme ne peut plus dépasser CallbackBudget.
	ctx, cancel := context.WithTimeout(r.Context(), CallbackBudget)
	defer cancel()
	r = r.WithContext(ctx)
	http.SetCookie(w, clearCookie(TransactionCookie))
	email, err := s.callback(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	// Budget épuisé par un fournisseur lent : ce n'est pas une panne de base.
	if r.Context().Err() != nil {
		s.log.Warn("connexion abandonnée : budget du retour épuisé")
		s.fail(w, errProviderUnavailable)
		return
	}
	dbCtx, dbCancel := context.WithTimeout(r.Context(), dbTimeout)
	defer dbCancel()
	now := s.now()
	id := newID()
	idHash, _ := hashID(id)
	if err := s.insertSession(dbCtx, idHash, email, now); err != nil {
		s.fail(w, errors.Join(errDatabase, err))
		return
	}
	s.log.Info("connexion réussie")
	http.SetCookie(w, cookie(SessionCookie, id, SessionMaxAge))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, s.publicURL+"/", http.StatusFound)
}

// callback vérifie le retour et renvoie l'adresse admise. Les erreurs typées
// sont renvoyées telles quelles ; les autres sont des pannes de base.
func (s *Service) callback(r *http.Request) (string, error) {
	q := r.URL.Query()
	var (
		t     transaction
		found bool
	)
	if c, err := r.Cookie(TransactionCookie); err == nil {
		if idHash, ok := hashID(c.Value); ok {
			ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
			t, found, err = s.consumeTransaction(ctx, idHash)
			cancel()
			if err != nil {
				return "", errors.Join(errDatabase, err)
			}
		}
	}
	// La transaction et le state passent avant le paramètre error : une
	// navigation tierce vers le retour n'obtient que login_state_invalid, et
	// rien de ce qu'elle choisit n'est journalisé.
	if !found || !equalSecret(q.Get("state"), t.state) {
		s.log.Warn("connexion refusée : transaction absente, inconnue ou state différent")
		return "", errStateInvalid
	}
	if q.Get("error") != "" {
		// Le paramètre error est une valeur courte de la RFC 6749 (access_denied…).
		s.log.Warn("connexion refusée chez le fournisseur", "provider_error", truncate(q.Get("error"), 64))
		return "", errDenied
	}
	if !s.now().Before(t.createdAt.Add(TransactionTTL)) {
		s.log.Warn("connexion refusée : transaction expirée")
		return "", errExpired
	}
	code := q.Get("code")
	if code == "" {
		s.log.Warn("connexion refusée : code absent")
		return "", errStateInvalid
	}

	// Échange et vérification sous le budget du retour (CallbackBudget).
	ctx := context.WithValue(r.Context(), oauth2.HTTPClient, s.client)
	tok, err := s.oauth.Exchange(ctx, code, oauth2.VerifierOption(t.verifier))
	if err != nil {
		s.log.Warn("échange du code en échec", "err", exchangeError(err))
		return "", errProviderUnavailable
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		s.log.Warn("connexion refusée : aucun ID token dans la réponse du fournisseur")
		return "", errIDTokenInvalid
	}
	idt, err := s.verifier.Verify(ctx, raw)
	if err != nil {
		s.log.Warn("connexion refusée : ID token invalide", "err", err.Error())
		return "", errIDTokenInvalid
	}
	if !equalSecret(idt.Nonce, t.nonce) {
		s.log.Warn("connexion refusée : nonce différent")
		return "", errIDTokenInvalid
	}
	var c claims
	if err := idt.Claims(&c); err != nil {
		s.log.Warn("connexion refusée : revendications illisibles")
		return "", errIDTokenInvalid
	}
	if e := checkIdentity(c, s.allowed); e != nil {
		s.log.Warn("connexion refusée : adresse non admise", "reason", e.Code)
		return "", e
	}
	return c.Email, nil
}

// exchangeError résume une erreur d'échange sans rien qui vienne de la
// requête (le code n'y figure jamais) : pour une réponse d'erreur du
// fournisseur, seuls le statut HTTP et le code d'erreur OAuth (invalid_grant…)
// sont gardés.
func exchangeError(err error) string {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		status := 0
		if re.Response != nil {
			status = re.Response.StatusCode
		}
		return fmt.Sprintf("réponse HTTP %d du fournisseur, erreur %q", status, truncate(re.ErrorCode, 64))
	}
	return err.Error()
}

// Logout supprime la session de la requête et efface son cookie.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if idHash, ok := hashID(c.Value); ok {
			ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
			defer cancel()
			if err := s.deleteSession(ctx, idHash); err != nil {
				s.fail(w, errors.Join(errDatabase, err))
				return
			}
		}
	}
	http.SetCookie(w, clearCookie(SessionCookie))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// fail répond err, typée par httpx. Une panne de base (errDatabase jointe à
// sa cause) est journalisée avec sa cause ; la réponse n'en dit rien.
func (s *Service) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, errDatabase) {
		s.log.Error("connexion : base indisponible", "err", err)
	}
	httpx.WriteError(w, s.log, err)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
