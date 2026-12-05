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
	errNotFound            = httpx.NotFound("not_found", "ressource introuvable")
	errDatabaseUnavailable = httpx.Unavailable("database_unavailable", "base de données indisponible")
)

// NewHandler assemble les routes. minSchema est la plus petite version de
// schéma acceptée par le binaire ; access est le port de session et le
// parcours de connexion du noyau ; admin, l'administration des clients.
//   - GET /healthz : le processus répond (liveness, HEALTHCHECK Docker). Ne touche pas la base.
//   - GET /readyz  : la base est joignable et son schéma assez récent (readiness, smoke tests).
//   - GET /version : environnement et identité de l'image.
//   - GET /auth/login, GET /auth/callback : parcours de connexion, publics
//     mais derrière le contrôle de schéma (503 schema_incompatible).
//   - /api/...     : fermée par défaut, dans cet ordre (NFR-1) : schéma trop
//     ancien (503 schema_incompatible), pas de session (401 unauthenticated),
//     écriture sans X-Zoltar-Request: 1 (403 csrf_header_missing). Routes :
//     GET /api/me, POST /api/logout, GET et POST /api/admin/clients,
//     POST /api/admin/clients/{id}/retire et …/reactivate ; toute autre :
//     404 not_found.
//   - /webhooks... : 404 not_found, quelle que soit la méthode.
func NewHandler(env string, db Pinger, schema SchemaReader, minSchema int, access noyau.Access, admin noyau.Admin, log *slog.Logger) http.Handler {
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

	// Parcours de connexion : sans session (on vient justement en chercher
	// une), mais jamais sur un schéma sans les tables du noyau.
	mux.Handle("GET /auth/login", schemaOnly(gate, log, http.HandlerFunc(access.Login)))
	mux.Handle("GET /auth/callback", schemaOnly(gate, log, http.HandlerFunc(access.Callback)))

	notFound := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, log, errNotFound)
	})
	routes := http.NewServeMux()
	routes.HandleFunc("GET /api/me", access.Me)
	routes.HandleFunc("POST /api/logout", access.Logout)
	routes.HandleFunc("GET /api/admin/clients", admin.ListClients)
	routes.HandleFunc("POST /api/admin/clients", admin.DeclareClient)
	routes.HandleFunc("POST /api/admin/clients/{id}/retire", admin.RetireClient)
	routes.HandleFunc("POST /api/admin/clients/{id}/reactivate", admin.ReactivateClient)
	routes.Handle("/", notFound)
	api := closedAPI(gate, access, log, routes)
	mux.Handle("/api", api)
	mux.Handle("/api/", api)

	// Aucun webhook : Zoltar ne reçoit rien de l'extérieur.
	mux.Handle("/webhooks", notFound)
	mux.Handle("/webhooks/", notFound)

	return mux
}

// schemaOnly ne laisse passer vers next que sur un schéma compatible.
func schemaOnly(gate *schemaGate, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := gate.check(ctx, log); err != nil {
			httpx.WriteError(w, log, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// closedAPI protège next : schéma, puis session, puis en-tête anti-CSRF sur
// les écritures. L'ordre compte : sur un schéma trop ancien, la session (en
// base) n'est même pas lue. next reçoit la session dans le contexte
// (noyau.SessionFrom). Une panne à la lecture de la session donne 503
// database_unavailable, jamais une ouverture.
func closedAPI(gate *schemaGate, sessions noyau.Sessions, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := gate.check(ctx, log); err != nil {
			httpx.WriteError(w, log, err)
			return
		}
		session, ok, err := sessions.Authenticate(r.WithContext(ctx))
		if err != nil {
			log.Error("lecture de la session impossible", "err", err)
			httpx.WriteError(w, log, errDatabaseUnavailable)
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
		next.ServeHTTP(w, r.WithContext(noyau.WithSession(r.Context(), session)))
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
		return errDatabaseUnavailable
	}
	if v < g.min {
		log.Warn("schéma trop ancien", "schema_version", v, "min_schema_version", g.min)
		return httpx.Unavailable("schema_incompatible",
			fmt.Sprintf("schéma de la base en version %d, ce binaire exige au moins la version %d : lancer zoltar-api migrate", v, g.min))
	}
	return nil
}
