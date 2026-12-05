// Package admin est l'adaptateur HTTP de l'administration du noyau :
//   - les clients (story 1.5) : GET /api/admin/clients, POST /api/admin/clients,
//     POST /api/admin/clients/{id}/retire et POST /api/admin/clients/{id}/reactivate ;
//   - les briques et les flags (story 1.6, switches.go) : GET /api/admin/modules,
//     POST /api/admin/modules/{module}/enable|disable, GET /api/admin/flags,
//     POST /api/admin/flags/{name}/enable|disable et GET /api/flags.
//
// Les handlers sont montés par httpapi derrière la chaîne /api (schéma →
// session → anti-CSRF) : ils ne contrôlent ni session ni en-tête. Ils
// décodent la requête, appellent le domaine et traduisent ses erreurs en
// erreurs typées de httpx, seul à écrire les réponses d'erreur.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/Lordkode/zoltar/internal/noyau/internal/clients"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// MaxBody est la taille maximale du corps d'une déclaration : 4 Kio.
const MaxBody = 4 << 10

// dbTimeout borne les requêtes en base d'un appel.
const dbTimeout = 2 * time.Second

// Service est ce que les handlers demandent au domaine : *clients.Service
// convient.
type Service interface {
	List(ctx context.Context) ([]clients.Client, error)
	Declare(ctx context.Context, name string) (clients.Client, error)
	Retire(ctx context.Context, id uuid.UUID) (clients.Client, error)
	Reactivate(ctx context.Context, id uuid.UUID) (clients.Client, error)
}

// Erreurs renvoyées au client HTTP.
var (
	errInvalidBody = httpx.BadRequest("invalid_body",
		`corps illisible : un objet JSON {"name":"…"} de 4 Kio au plus est attendu`)
	errNameInvalid = httpx.BadRequest("client_name_invalid",
		"nom de client invalide : de 1 à 100 caractères, sans caractère de contrôle ni invisible")
	errNameTaken = httpx.Conflict("client_name_taken",
		"ce nom est déjà pris par un client, actif ou retiré : réactiver le client retiré plutôt que le redéclarer")
	errPersonalImmutable = httpx.Conflict("personal_context_immutable",
		"le contexte perso ne se retire ni ne se réactive")
	errNotFound = httpx.NotFound("client_not_found", "client introuvable")
	errDatabase = httpx.Unavailable("database_unavailable", "base de données indisponible")
)

// Handler porte les handlers de l'administration des clients.
type Handler struct {
	svc Service
	log *slog.Logger
}

// New construit les handlers.
func New(svc Service, log *slog.Logger) *Handler { return &Handler{svc: svc, log: log} }

// ClientJSON est la forme JSON d'un client : dates RFC 3339 en UTC,
// retired_at à null pour un client actif.
type ClientJSON struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"created_at"`
	RetiredAt *time.Time `json:"retired_at"`
}

func toJSON(c clients.Client) ClientJSON {
	out := ClientJSON{ID: c.ID, Kind: string(c.Kind), Name: c.Name, CreatedAt: c.CreatedAt.UTC()}
	if c.RetiredAt != nil {
		r := c.RetiredAt.UTC()
		out.RetiredAt = &r
	}
	return out
}

// List répond {"clients":[…]}, retirés compris, le contexte perso d'abord.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	list, err := h.svc.List(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]ClientJSON, 0, len(list))
	for _, c := range list {
		out = append(out, toJSON(c))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]ClientJSON{"clients": out})
}

// Declare crée un client à partir de {"name":"…"} et répond 201 avec le client.
func (h *Handler) Declare(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		httpx.WriteError(w, h.log, errInvalidBody)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	c, err := h.svc.Declare(ctx, in.Name)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toJSON(c))
}

// Retire retire le client {id} et répond 200 avec le client.
func (h *Handler) Retire(w http.ResponseWriter, r *http.Request) { h.change(w, r, h.svc.Retire) }

// Reactivate réactive le client {id} et répond 200 avec le client.
func (h *Handler) Reactivate(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, h.svc.Reactivate)
}

func (h *Handler) change(w http.ResponseWriter, r *http.Request,
	op func(context.Context, uuid.UUID) (clients.Client, error)) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, h.log, errNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	c, err := op(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toJSON(c))
}

// decode lit un unique objet JSON du corps, sans champ inconnu, dans la
// limite de MaxBody.
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("données après l'objet JSON")
	}
	return nil
}

// fail traduit une erreur du domaine ; toute autre est une panne de la base,
// journalisée, dont le détail ne sort pas.
func (h *Handler) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, clients.ErrNameInvalid):
		err = errNameInvalid
	case errors.Is(err, clients.ErrNameTaken):
		err = errNameTaken
	case errors.Is(err, clients.ErrPersonalImmutable):
		err = errPersonalImmutable
	case errors.Is(err, clients.ErrNotFound):
		err = errNotFound
	default:
		h.log.Error("clients : base indisponible", "err", err)
		err = errDatabase
	}
	httpx.WriteError(w, h.log, err)
}
