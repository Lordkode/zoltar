package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/Lordkode/zoltar/internal/noyau/internal/sources"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// SourcesService est ce que les handlers des sources demandent au domaine :
// *sources.Service convient.
type SourcesService interface {
	List(ctx context.Context) ([]sources.Source, error)
	Get(ctx context.Context, id uuid.UUID) (sources.Source, error)
	Declare(ctx context.Context, clientID uuid.UUID, kind sources.Kind, label string) (sources.Source, error)
	SetEnabled(ctx context.Context, id uuid.UUID, enabled bool) (sources.Source, error)
}

// SourceAuth est la connexion OAuth d'une source : *sourceauth.Service
// convient. Ses erreurs typées (*httpx.Error) sont répondues telles quelles.
type SourceAuth interface {
	// Start renvoie l'URL du fournisseur pour la source id.
	Start(r *http.Request, id uuid.UUID) (string, error)
	// Callback traite le retour et renvoie l'id de la source connectée.
	Callback(r *http.Request) (uuid.UUID, error)
}

// Erreurs des sources.
var (
	errSourceBody = httpx.BadRequest("invalid_body",
		`corps illisible : un objet JSON {"client_id":"…","kind":"…","label":"…"} de 4 Kio au plus est attendu`)
	errSourceInvalid = httpx.BadRequest("source_invalid",
		"source invalide : kind google_calendar, label de 1 à 100 caractères, sans caractère de contrôle ni invisible")
	errSourceNotFound = httpx.NotFound("source_not_found", "source introuvable")
	errClientRetired  = httpx.Conflict("client_retired",
		"ce client est retiré : le réactiver avant de lui rattacher une source")
)

// Sources porte les handlers de l'administration des sources (story 2.1) :
// GET et POST /api/admin/sources, POST /api/admin/sources/{id}/enable et
// …/disable, GET /api/admin/sources/{id}/oauth/start et
// GET /api/admin/sources/oauth/callback.
type Sources struct {
	svc    SourcesService
	auth   SourceAuth
	budget time.Duration
	log    *slog.Logger
}

// NewSources construit les handlers. budget borne tout le retour OAuth.
func NewSources(svc SourcesService, auth SourceAuth, budget time.Duration, log *slog.Logger) *Sources {
	return &Sources{svc: svc, auth: auth, budget: budget, log: log}
}

// SourceJSON est la forme JSON d'une source : jamais de jeton. connected_at à
// null pour une source jamais connectée ; dates RFC 3339 en UTC.
type SourceJSON struct {
	ID          uuid.UUID  `json:"id"`
	ClientID    uuid.UUID  `json:"client_id"`
	Kind        string     `json:"kind"`
	Label       string     `json:"label"`
	Enabled     bool       `json:"enabled"`
	Connected   bool       `json:"connected"`
	ConnectedAt *time.Time `json:"connected_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func sourceJSON(s sources.Source) SourceJSON {
	return SourceJSON{
		ID: s.ID, ClientID: s.ClientID, Kind: string(s.Kind), Label: s.Label, Enabled: s.Enabled,
		Connected: s.Connected(), ConnectedAt: utc(s.ConnectedAt), CreatedAt: s.CreatedAt.UTC(),
	}
}

// List répond {"sources":[…]}, par date de création.
func (h *Sources) List(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	list, err := h.svc.List(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]SourceJSON, 0, len(list))
	for _, s := range list {
		out = append(out, sourceJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]SourceJSON{"sources": out})
}

// Declare crée une source à partir de {"client_id","kind","label"} et répond
// 201 avec la source, active et non connectée.
func (h *Sources) Declare(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ClientID uuid.UUID `json:"client_id"`
		Kind     string    `json:"kind"`
		Label    string    `json:"label"`
	}
	if err := decode(w, r, &in); err != nil {
		httpx.WriteError(w, h.log, errSourceBody)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	s, err := h.svc.Declare(ctx, in.ClientID, sources.Kind(in.Kind), in.Label)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.log.Info("source déclarée", "source_id", s.ID.String(), "kind", string(s.Kind))
	httpx.WriteJSON(w, http.StatusCreated, sourceJSON(s))
}

// Enable réactive la source {id} et répond 200 avec la source.
func (h *Sources) Enable(w http.ResponseWriter, r *http.Request) { h.setEnabled(w, r, true) }

// Disable désactive la source {id} et répond 200 avec la source ; son jeton
// est gardé.
func (h *Sources) Disable(w http.ResponseWriter, r *http.Request) { h.setEnabled(w, r, false) }

func (h *Sources) setEnabled(w http.ResponseWriter, r *http.Request, enabled bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, h.log, errSourceNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	s, err := h.svc.SetEnabled(ctx, id, enabled)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.log.Info("source basculée", "source_id", s.ID.String(), "enabled", s.Enabled)
	httpx.WriteJSON(w, http.StatusOK, sourceJSON(s))
}

// StartOAuth lance la connexion de la source {id} : 302 vers le fournisseur.
func (h *Sources) StartOAuth(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, h.log, errSourceNotFound)
		return
	}
	location, err := h.auth.Start(r, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	// location est construite par la configuration OAuth (URL du fournisseur,
	// constante), jamais à partir de la requête.
	http.Redirect(w, r, location, http.StatusFound) //nolint:gosec // G710 : URL du fournisseur, pas de la requête
}

// OAuthCallback traite le retour du fournisseur : 200 et la source connectée.
func (h *Sources) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	// L'URL porte code et state : aucune réponse, réussie ou non, en cache.
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), h.budget)
	defer cancel()
	r = r.WithContext(ctx)
	id, err := h.auth.Callback(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	dbCtx, dbCancel := context.WithTimeout(ctx, dbTimeout)
	defer dbCancel()
	s, err := h.svc.Get(dbCtx, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sourceJSON(s))
}

// fail traduit une erreur : erreur typée de la connexion répondue telle
// quelle, erreur du domaine traduite ; toute autre est une panne de la base,
// journalisée, dont le détail ne sort pas.
func (h *Sources) fail(w http.ResponseWriter, err error) {
	var typed *httpx.Error
	switch {
	case errors.As(err, &typed):
		err = typed
	case errors.Is(err, sources.ErrInvalid):
		err = errSourceInvalid
	case errors.Is(err, sources.ErrNotFound):
		err = errSourceNotFound
	case errors.Is(err, sources.ErrClientNotFound):
		err = errNotFound
	case errors.Is(err, sources.ErrClientRetired):
		err = errClientRetired
	default:
		h.log.Error("sources : base indisponible", "err", err)
		err = errDatabase
	}
	httpx.WriteError(w, h.log, err)
}
