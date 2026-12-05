// Package noyau est le paquet public du module noyau (AD-1) : ce que les
// briques et httpapi ont le droit d'utiliser. Ses détails (sessions, OAuth,
// tables du schéma noyau) vivent sous internal/noyau/internal/, invisibles
// des autres modules.
//
// Sens des dépendances : les briques importent noyau ; noyau n'importe
// aucune brique, seulement platform, config et buildinfo. Le test
// d'architecture (internal/archtest) le vérifie.
package noyau

import "net/http"

// Sessions est le port de session : httpapi en dépend pour fermer /api,
// sans connaître l'implémentation.
type Sessions interface {
	// Authenticate dit si la requête porte une session valide. Une erreur
	// signale une panne (base, etc.), jamais une session absente.
	Authenticate(r *http.Request) (bool, error)
}

// ClosedSessions refuse toute requête : c'est l'implémentation en service
// tant que la vraie session (noyau.sessions, story 1.4) n'existe pas. Il n'y
// a volontairement aucune exemption, ni par variable ni par mode « dev ».
type ClosedSessions struct{}

// Authenticate renvoie toujours faux, sans erreur.
func (ClosedSessions) Authenticate(*http.Request) (bool, error) { return false, nil }
