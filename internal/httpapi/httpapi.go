// Package httpapi définit les routes HTTP de zoltar-api.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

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
	errUnauthenticated = httpx.ErrUnauthenticated
	errCSRFMissing     = httpx.Forbidden("csrf_header_missing",
		"en-tête X-Zoltar-Request: 1 requis pour toute écriture")
	errNotFound            = httpx.ErrNotFound
	errDatabaseUnavailable = httpx.ErrDatabaseUnavailable
)

// moduleDisabled est l'erreur d'une brique éteinte : le message dit comment
// rallumer cette brique-là.
func moduleDisabled(name string) *httpx.Error {
	return httpx.Unavailable("module_disabled",
		"brique éteinte : la rallumer par POST /api/admin/modules/"+name+"/enable")
}

// Brick est une brique montée sous /api/<Name>/, derrière son interrupteur.
// Routes reçoit les chemins complets (/api/<Name>/...).
type Brick struct {
	Name   string
	Routes http.Handler
}

// NewHandler assemble les routes. minSchema est la plus petite version de
// schéma acceptée par le binaire ; access est le port de session et le
// parcours de connexion du noyau ; admin, l'administration du noyau (clients,
// briques, flags) ; modules, le port des interrupteurs ; bricks, les briques
// enregistrées par cmd.
//   - GET /healthz : le processus répond (liveness, HEALTHCHECK Docker). Ne touche pas la base.
//   - GET /readyz  : la base est joignable et son schéma assez récent (readiness, smoke tests).
//   - GET /version : environnement et identité de l'image.
//   - GET /auth/login, GET /auth/callback : parcours de connexion, publics
//     mais derrière le contrôle de schéma (503 schema_incompatible).
//   - /api/...     : fermée par défaut, dans cet ordre (NFR-1) : schéma trop
//     ancien (503 schema_incompatible), pas de session (401 unauthenticated),
//     écriture sans X-Zoltar-Request: 1 (403 csrf_header_missing). Routes du
//     noyau : la table coreRoutes ; toute autre : 404 not_found.
//   - /api/<brique>/... : après la chaîne /api, 503 module_disabled si la
//     brique est éteinte (503 database_unavailable si l'interrupteur est
//     illisible), puis les routes de la brique. Tout le reste de /api est
//     servi brique éteinte.
//   - /webhooks... : 404 not_found, quelle que soit la méthode.
func NewHandler(env string, db Pinger, schema SchemaReader, minSchema int, access noyau.Access, admin noyau.Admin,
	modules noyau.Modules, bricks []Brick, log *slog.Logger) http.Handler {
	gate := &schemaGate{reader: schema, min: minSchema}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), httpx.DBTimeout)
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
	for _, c := range coreRoutes {
		routes.HandleFunc(c.method+" "+c.path, c.handler(access, admin))
	}
	for _, b := range bricks {
		h := moduleGate(modules, b.Name, log, b.Routes)
		routes.Handle("/api/"+b.Name, h)
		routes.Handle("/api/"+b.Name+"/", h)
	}
	routes.Handle("/", notFound)
	api := closedAPI(gate, access, log, routes)
	mux.Handle("/api", api)
	mux.Handle("/api/", api)

	// Aucun webhook : Zoltar ne reçoit rien de l'extérieur.
	mux.Handle("/webhooks", notFound)
	mux.Handle("/webhooks/", notFound)

	return mux
}

// coreRoute est une route du noyau sous /api. handler choisit la méthode à
// appeler : la table se lit sans instance, ce qui permet d'en déduire les
// préfixes (CoreAPIPrefixes).
type coreRoute struct {
	method, path string
	handler      func(noyau.Access, noyau.Admin) http.HandlerFunc
}

// coreRoutes est la seule liste des routes du noyau sous /api : NewHandler
// les monte, CoreAPIPrefixes en tire les noms que les briques ne peuvent pas
// prendre.
var coreRoutes = []coreRoute{
	{"GET", "/api/me", func(a noyau.Access, _ noyau.Admin) http.HandlerFunc { return a.Me }},
	{"POST", "/api/logout", func(a noyau.Access, _ noyau.Admin) http.HandlerFunc { return a.Logout }},
	{"GET", "/api/admin/clients", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.ListClients }},
	{"POST", "/api/admin/clients", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.DeclareClient }},
	{"POST", "/api/admin/clients/{id}/retire", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.RetireClient }},
	{"POST", "/api/admin/clients/{id}/reactivate", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.ReactivateClient }},
	{"GET", "/api/admin/modules", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.ListModules }},
	{"POST", "/api/admin/modules/{module}/enable", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.EnableModule }},
	{"POST", "/api/admin/modules/{module}/disable", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.DisableModule }},
	{"GET", "/api/admin/flags", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.ListFlags }},
	{"POST", "/api/admin/flags/{name}/enable", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.EnableFlag }},
	{"POST", "/api/admin/flags/{name}/disable", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.DisableFlag }},
	{"GET", "/api/flags", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.FrontFlags }},
	{"GET", "/api/admin/sources", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.ListSources }},
	{"POST", "/api/admin/sources", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.DeclareSource }},
	{"POST", "/api/admin/sources/{id}/enable", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.EnableSource }},
	{"POST", "/api/admin/sources/{id}/disable", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc { return m.DisableSource }},
	// Lancement et retour de la connexion OAuth d'une source : des GET, car
	// le navigateur y est redirigé. Le retour a une URI fixe (déclarée chez
	// Google) ; un segment de moins que /api/admin/sources/{id}/... : pas de
	// conflit de motif.
	{"GET", "/api/admin/sources/{id}/oauth/start", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc {
		return m.StartSourceOAuth
	}},
	{"GET", "/api/admin/sources/oauth/callback", func(_ noyau.Access, m noyau.Admin) http.HandlerFunc {
		return m.SourceOAuthCallback
	}},
}

// CoreAPIPrefixes renvoie, triés et sans doublon, les premiers segments des
// routes du noyau sous /api (me, logout, admin, flags) : une brique montée
// sous l'un d'eux masquerait une route du noyau.
func CoreAPIPrefixes() []string {
	var out []string
	for _, c := range coreRoutes {
		seg, _, _ := strings.Cut(strings.TrimPrefix(c.path, "/api/"), "/")
		out = append(out, seg)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// SchemaCheckTimeout borne le contrôle du schéma qui précède le parcours de
// connexion (schemaOnly). Il suit httpx.DBTimeout : relever ce délai commun
// allonge aussi la connexion (TestTimeBudgets dans cmd/zoltar-api).
const SchemaCheckTimeout = httpx.DBTimeout

// schemaOnly ne laisse passer vers next que sur un schéma compatible.
func schemaOnly(gate *schemaGate, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), SchemaCheckTimeout)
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
		ctx, cancel := context.WithTimeout(r.Context(), httpx.DBTimeout)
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

// moduleGate ne laisse passer vers next que si la brique name est allumée :
// sinon 503 module_disabled. Lecture illisible : 503 database_unavailable ;
// brique montée mais non déclarée au noyau : 500 internal ; jamais une
// ouverture. Placé après la chaîne /api : seule une session
// authentifiée apprend qu'une brique est éteinte.
func moduleGate(modules noyau.Modules, name string, log *slog.Logger, next http.Handler) http.Handler {
	errDisabled := moduleDisabled(name)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), httpx.DBTimeout)
		on, err := modules.Enabled(ctx, name)
		cancel()
		switch {
		case errors.Is(err, noyau.ErrModuleNotFound):
			httpx.WriteError(w, log, err) // brique non déclarée : 500 internal, détail au journal
		case err != nil:
			log.Error("lecture de l'interrupteur impossible", "module", name, "err", err)
			httpx.WriteError(w, log, errDatabaseUnavailable)
		case !on:
			httpx.WriteError(w, log, errDisabled)
		default:
			next.ServeHTTP(w, r)
		}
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
