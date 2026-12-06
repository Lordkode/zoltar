package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/Lordkode/zoltar/internal/noyau/internal/switches"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// SwitchesService est ce que les handlers des interrupteurs et des flags
// demandent au domaine : *switches.Service convient.
type SwitchesService interface {
	Modules(ctx context.Context) ([]switches.Status, error)
	SetModule(ctx context.Context, name string, enabled bool) (switches.Status, error)
	Flags(ctx context.Context) ([]switches.Status, error)
	CachedFlags(ctx context.Context) ([]switches.Status, error)
	SetFlag(ctx context.Context, name string, enabled bool) (switches.Status, error)
}

// Erreurs des interrupteurs et des flags.
var (
	errModuleNotFound = httpx.NotFound("module_not_found", "brique inconnue")
	errFlagNotFound   = httpx.NotFound("flag_not_found", "flag inconnu : seuls les flags déclarés dans le code existent")
)

// Switches porte les handlers de l'administration des briques et des flags
// (story 1.6) : GET /api/admin/modules, POST /api/admin/modules/{module}/enable
// et …/disable, GET /api/admin/flags, POST /api/admin/flags/{name}/enable et
// …/disable, et GET /api/flags pour la navigation du front.
type Switches struct {
	svc SwitchesService
	log *slog.Logger
}

// NewSwitches construit les handlers.
func NewSwitches(svc SwitchesService, log *slog.Logger) *Switches {
	return &Switches{svc: svc, log: log}
}

// ModuleJSON est la forme JSON d'une brique ; updated_at à null si la base
// n'a pas de ligne pour elle (elle compte alors comme éteinte).
type ModuleJSON struct {
	Name      string     `json:"name"`
	Enabled   bool       `json:"enabled"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// FlagJSON est la forme JSON d'un flag ; owner est le module qui le possède.
type FlagJSON struct {
	Name      string     `json:"name"`
	Owner     string     `json:"owner"`
	Enabled   bool       `json:"enabled"`
	UpdatedAt *time.Time `json:"updated_at"`
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func moduleJSON(s switches.Status) ModuleJSON {
	return ModuleJSON{Name: s.Name, Enabled: s.Enabled, UpdatedAt: utc(s.UpdatedAt)}
}

func flagJSON(s switches.Status) FlagJSON {
	return FlagJSON{Name: s.Name, Owner: s.Owner, Enabled: s.Enabled, UpdatedAt: utc(s.UpdatedAt)}
}

// ListModules répond {"modules":[…]}, les briques déclarées dans l'ordre de
// déclaration.
func (h *Switches) ListModules(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	list, err := h.svc.Modules(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]ModuleJSON, 0, len(list))
	for _, s := range list {
		out = append(out, moduleJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]ModuleJSON{"modules": out})
}

// EnableModule allume la brique {module} et répond 200 avec la brique.
func (h *Switches) EnableModule(w http.ResponseWriter, r *http.Request) { h.setModule(w, r, true) }

// DisableModule éteint la brique {module} et répond 200 avec la brique.
func (h *Switches) DisableModule(w http.ResponseWriter, r *http.Request) { h.setModule(w, r, false) }

func (h *Switches) setModule(w http.ResponseWriter, r *http.Request, enabled bool) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	s, err := h.svc.SetModule(ctx, r.PathValue("module"), enabled)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.log.Info("brique basculée", "module", s.Name, "enabled", s.Enabled)
	httpx.WriteJSON(w, http.StatusOK, moduleJSON(s))
}

// ListFlags répond {"flags":[…]}, les flags déclarés dans l'ordre de
// déclaration.
func (h *Switches) ListFlags(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	list, err := h.svc.Flags(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]FlagJSON, 0, len(list))
	for _, s := range list {
		out = append(out, flagJSON(s))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string][]FlagJSON{"flags": out})
}

// EnableFlag active le flag {name} et répond 200 avec le flag.
func (h *Switches) EnableFlag(w http.ResponseWriter, r *http.Request) { h.setFlag(w, r, true) }

// DisableFlag désactive le flag {name} et répond 200 avec le flag.
func (h *Switches) DisableFlag(w http.ResponseWriter, r *http.Request) { h.setFlag(w, r, false) }

func (h *Switches) setFlag(w http.ResponseWriter, r *http.Request, enabled bool) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	s, err := h.svc.SetFlag(ctx, r.PathValue("name"), enabled)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.log.Info("flag basculé", "flag", s.Name, "enabled", s.Enabled)
	httpx.WriteJSON(w, http.StatusOK, flagJSON(s))
}

// FrontFlags répond {"flags":{"<nom>":true|false}} pour chaque flag déclaré,
// depuis le cache : il ne sert qu'à la navigation du front, l'api restant
// seule juge sur chaque route.
func (h *Switches) FrontFlags(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	list, err := h.svc.CachedFlags(ctx)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make(map[string]bool, len(list))
	for _, s := range list {
		out[s.Name] = s.Enabled
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]map[string]bool{"flags": out})
}

// fail traduit une erreur du domaine ; toute autre est une panne de la base,
// journalisée, dont le détail ne sort pas.
func (h *Switches) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, switches.ErrModuleNotFound):
		err = errModuleNotFound
	case errors.Is(err, switches.ErrFlagNotFound):
		err = errFlagNotFound
	default:
		h.log.Error("interrupteurs : base indisponible", "err", err)
		err = errDatabase
	}
	httpx.WriteError(w, h.log, err)
}
