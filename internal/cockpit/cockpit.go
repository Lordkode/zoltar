// Package cockpit est le paquet public de la brique cockpit (brique 1, le
// cockpit de la journée) : ce que cmd enregistre et ce que httpapi monte
// sous /api/cockpit/. Ses détails vivront sous internal/cockpit/internal/.
//
// Sens des dépendances (AD-1) : cockpit importe le paquet public du noyau et
// platform, rien d'autre ; aucun autre module ne l'importe. Le test
// d'architecture (internal/archtest) le vérifie.
//
// L'interrupteur de la brique (503 module_disabled) est contrôlé par httpapi
// avant d'atteindre Routes ; chaque route derrière un flag le vérifie ici
// (404 feature_disabled), côté serveur.
package cockpit

import (
	"log/slog"
	"net/http"

	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// Name est le nom de la brique : préfixe /api/cockpit/ et ligne de
// noyau.modules (migration 0004).
const Name = "cockpit"

// Preview est le flag de démonstration de la story 1.6, créé désactivé par
// la migration 0004 : il garde GET /api/cockpit/preview. Lui et sa route
// seront retirés (migration contract) quand le premier vrai flag arrivera.
const Preview noyau.Flag = "cockpit_preview"

// Flags renvoie les flags de la brique, que cmd déclare au noyau.
func Flags() []noyau.Flag { return []noyau.Flag{Preview} }

// Routes renvoie le handler de /api/cockpit/... : les chemins sont complets
// (/api/cockpit/preview). Toute autre route de la brique : 404 not_found.
//   - GET /api/cockpit/preview, derrière Preview : 200 {"preview":true}.
func Routes(flags noyau.Flags, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/cockpit/preview", noyau.RequireFlag(flags, Preview, log,
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteJSON(w, http.StatusOK, map[string]bool{"preview": true})
		})))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, log, errNotFound)
	}))
	return mux
}

var errNotFound = httpx.NotFound("not_found", "ressource introuvable")
