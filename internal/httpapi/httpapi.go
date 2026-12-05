// Package httpapi définit les routes HTTP de zoltar-api.
package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Lordkode/zoltar/internal/buildinfo"
	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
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

// Erreurs de la chaîne /api et des chemins fermés.
var (
	errUnauthenticated = httpx.Unauthenticated("unauthenticated", "session requise : se connecter")
	errCSRFMissing     = httpx.Forbidden("csrf_header_missing",
		"en-tête X-Zoltar-Request: 1 requis pour toute écriture")
	errNotFound = httpx.NotFound("not_found", "ressource introuvable")
)

// NewHandler assemble les routes. minSchema est la plus petite version de
// schéma acceptée par le binaire ; sessions est le port de session du noyau.
//   - GET /healthz : le processus répond (liveness, HEALTHCHECK Docker). Ne touche pas la base.
//   - GET /readyz  : la base est joignable et son schéma assez récent (readiness, smoke tests).
//   - GET /version : environnement et identité de l'image.
//   - /api/...     : fermée par défaut, dans cet ordre (NFR-1) : schéma trop
//     ancien (503 schema_incompatible), pas de session (401 unauthenticated),
//     écriture sans X-Zoltar-Request: 1 (403 csrf_header_missing). Aucune
//     route pour l'instant (404 not_found).
//   - /webhooks... : 404 not_found, quelle que soit la méthode.
func NewHandler(env string, db Pinger, schema SchemaReader, minSchema int, sessions noyau.Sessions, log *slog.Logger) http.Handler {
	gate := &schemaGate{reader: schema, min: minSchema}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			log.Warn("readyz : base injoignable", "err", err)
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "database": "down"})
			return
		}
		if err := gate.check(ctx, log); err != nil {
			httpx.WriteError(w, log, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready", "database": "up"})
	})

	mux.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"env": env, "tree": buildinfo.Tree, "commit": buildinfo.Commit,
		})
	})

	// Les routes métier arriveront derrière la chaîne avec les stories suivantes.
	notFound := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, log, errNotFound)
	})
	api := closedAPI(gate, sessions, log, notFound)
	mux.Handle("/api", api)
	mux.Handle("/api/", api)

	// Aucun webhook : Zoltar ne reçoit rien de l'extérieur.
	mux.Handle("/webhooks", notFound)
	mux.Handle("/webhooks/", notFound)

	return mux
}

// closedAPI protège next : schéma, puis session, puis en-tête anti-CSRF sur
// les écritures. L'ordre compte : sur un schéma trop ancien, la session (en
// base à partir de la story 1.4) n'est même pas lue.
func closedAPI(gate *schemaGate, sessions noyau.Sessions, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := gate.check(ctx, log); err != nil {
			httpx.WriteError(w, log, err)
			return
		}
		ok, err := sessions.Authenticate(r.WithContext(ctx))
		if err != nil {
			httpx.WriteError(w, log, fmt.Errorf("lecture de la session : %w", err))
			return
		}
		if !ok {
			httpx.WriteError(w, log, errUnauthenticated)
			return
		}
		if isWrite(r.Method) && r.Header.Get("X-Zoltar-Request") != "1" {
			httpx.WriteError(w, log, errCSRFMissing)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isWrite dit si la méthode est une écriture : tout sauf GET, HEAD et OPTIONS
// (AD-21 n'emploie que POST, mais PUT, PATCH, DELETE… sont fermés aussi).
func isWrite(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// schemaGate relit la version du schéma à chaque contrôle, sans cache : l'api
// devient prête dès que migrate passe, sans redémarrage, et se referme si une
// sauvegarde plus ancienne est restaurée sous un serve en marche.
type schemaGate struct {
	reader SchemaReader
	min    int
}

// check renvoie nil si le schéma est compatible, sinon l'erreur typée à
// répondre (503).
func (g *schemaGate) check(ctx context.Context, log *slog.Logger) error {
	v, err := g.reader.SchemaVersion(ctx)
	if err != nil {
		log.Warn("version du schéma illisible", "err", err)
		return httpx.Unavailable("database_unavailable", "base de données indisponible")
	}
	if v < g.min {
		log.Warn("schéma trop ancien", "schema_version", v, "min_schema_version", g.min)
		return httpx.Unavailable("schema_incompatible",
			fmt.Sprintf("schéma de la base en version %d, ce binaire exige au moins la version %d : lancer zoltar-api migrate", v, g.min))
	}
	return nil
}
