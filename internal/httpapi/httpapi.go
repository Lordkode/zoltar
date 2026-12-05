// Package httpapi définit les routes HTTP de zoltar-api.
package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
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

// SchemaReader lit la version du schéma de la base (lecture seule : serve ne
// migre jamais, ADR-0006).
type SchemaReader interface {
	SchemaVersion(ctx context.Context) (int, error)
}

// NewHandler assemble les routes. minSchema est la plus petite version de
// schéma acceptée par le binaire.
//   - GET /healthz : le processus répond (liveness, HEALTHCHECK Docker). Ne touche pas la base.
//   - GET /readyz  : la base est joignable et son schéma assez récent (readiness, smoke tests).
//   - GET /version : environnement et identité de l'image.
//   - /api/...     : 503 schema_incompatible tant que le schéma est trop ancien ;
//     aucune route pour l'instant (404).
func NewHandler(env string, db Pinger, schema SchemaReader, minSchema int, log *slog.Logger) http.Handler {
	gate := &schemaGate{reader: schema, min: minSchema}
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
		if !gate.check(ctx, w, log) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "database": "up"})
	})

	mux.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"env": env, "tree": buildinfo.Tree, "commit": buildinfo.Commit,
		})
	})

	// Sous-arbre /api : fermé tant que le schéma est trop ancien. Les routes
	// métier arrivent avec les stories suivantes.
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if !gate.check(ctx, w, log) {
			return
		}
		http.NotFound(w, r)
	})
	mux.Handle("/api", api)
	mux.Handle("/api/", api)

	return mux
}

// schemaGate relit la version du schéma à chaque contrôle, sans cache : l'api
// devient prête dès que migrate passe, sans redémarrage, et se referme si une
// sauvegarde plus ancienne est restaurée sous un serve en marche.
type schemaGate struct {
	reader SchemaReader
	min    int
}

// check renvoie vrai si le schéma est compatible ; sinon il a déjà écrit la
// réponse 503.
func (g *schemaGate) check(ctx context.Context, w http.ResponseWriter, log *slog.Logger) bool {
	v, err := g.reader.SchemaVersion(ctx)
	if err != nil {
		log.Warn("version du schéma illisible", "err", err)
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "base de données indisponible")
		return false
	}
	if v < g.min {
		log.Warn("schéma trop ancien", "schema_version", v, "min_schema_version", g.min)
		writeError(w, http.StatusServiceUnavailable, "schema_incompatible",
			fmt.Sprintf("schéma de la base en version %d, ce binaire exige au moins la version %d : lancer zoltar-api migrate", v, g.min))
		return false
	}
	return true
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]map[string]string{"error": {"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
