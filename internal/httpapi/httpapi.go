// Package httpapi définit les routes HTTP de zoltar-api.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/Lordkode/zoltar/internal/buildinfo"
)

// Pinger est la seule dépendance base de données des routes de santé
// (interface pour pouvoir tester sans Postgres).
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewHandler assemble les routes.
//   - GET /healthz : le processus répond (liveness, HEALTHCHECK Docker). Ne touche pas la base.
//   - GET /readyz  : la base est joignable (readiness, smoke tests).
//   - GET /version : environnement et identité de l'image.
func NewHandler(env string, db Pinger, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			log.Warn("readyz : base injoignable", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "database": "down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "database": "up"})
	})

	mux.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"env": env, "tree": buildinfo.Tree, "commit": buildinfo.Commit,
		})
	})

	return mux
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
