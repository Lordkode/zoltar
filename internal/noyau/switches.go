package noyau

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Lordkode/zoltar/internal/noyau/internal/admin"
	"github.com/Lordkode/zoltar/internal/noyau/internal/switches"
	"github.com/Lordkode/zoltar/internal/noyau/internal/switchesdb"
	"github.com/Lordkode/zoltar/internal/platform/httpx"
)

// Name est le nom du noyau, propriétaire de ses propres flags (flags de
// source, epic 2). Le noyau n'a pas d'interrupteur : il ne s'éteint pas.
const Name = "noyau"

// Erreurs des ports Flags et Modules pour un nom non déclaré au registre :
// un défaut de câblage, à distinguer d'une panne (errors.Is).
var (
	ErrModuleNotFound = switches.ErrModuleNotFound
	ErrFlagNotFound   = switches.ErrFlagNotFound
)

// Flag est le nom d'un flag de livraison (story 1.6, FR-26) : un interrupteur
// temporaire qui cache une fonctionnalité inachevée, sans redéploiement. Un
// flag est une constante du paquet public du module qui le possède,
// enregistrée par cmd (NewSwitches) ; il est retiré du code, et sa ligne par
// une migration contract, quand la fonctionnalité est stable.
type Flag string

// Flags est la lecture des flags offerte aux modules.
type Flags interface {
	// Enabled dit si le flag est activé (cache de 5 s au plus). Flag déclaré
	// mais absent de la base : désactivé. Une erreur signale une panne, ou un
	// flag non déclaré (ErrFlagNotFound, défaut de câblage) : jamais une
	// ouverture.
	Enabled(ctx context.Context, f Flag) (bool, error)
}

// Modules est la lecture des interrupteurs de brique (story 1.6, FR-25) :
// httpapi en dépend pour répondre 503 module_disabled sous /api/<brique>/.
type Modules interface {
	// Enabled dit si la brique name est allumée (cache de 5 s au plus).
	// Brique déclarée mais absente de la base : éteinte. Une erreur signale
	// une panne, ou une brique non déclarée (ErrModuleNotFound).
	Enabled(ctx context.Context, name string) (bool, error)
}

// Brick est une brique déclarée par cmd : son nom (préfixe /api/<nom>/ et
// ligne de noyau.modules) et les flags qu'elle possède.
type Brick struct {
	Name  string
	Flags []Flag
}

// SwitchesDB est l'accès à la base des interrupteurs : *pgxpool.Pool convient.
type SwitchesDB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SwitchesService tient le registre des briques et des flags déclarés, leurs
// lectures (cache de 5 s) et leur administration.
type SwitchesService struct {
	svc  *switches.Service
	http *admin.Switches
}

// ReservedBrickNames renvoie, triés, les noms qu'aucune brique ne peut prendre
// parce que /api/<nom> appartient ou appartiendra au noyau (sync et noyau
// n'ont pas encore de route). NewSwitches refuse une brique qui en porte un.
func ReservedBrickNames() []string {
	return switches.Reserved()
}

// NewSwitches construit les interrupteurs et les flags à partir du registre :
// les briques déclarées par cmd, avec leurs flags, et les flags du noyau.
// Seuls ces noms existent pour l'api ; un nom invalide ou en double est une
// erreur. now est l'horloge injectée (cache et updated_at).
func NewSwitches(db SwitchesDB, bricks []Brick, coreFlags []Flag, now func() time.Time, log *slog.Logger) (*SwitchesService, error) {
	var (
		modules []string
		flags   []switches.Flag
	)
	for _, f := range coreFlags {
		flags = append(flags, switches.Flag{Name: string(f), Owner: Name})
	}
	for _, b := range bricks {
		modules = append(modules, b.Name)
		for _, f := range b.Flags {
			flags = append(flags, switches.Flag{Name: string(f), Owner: b.Name})
		}
	}
	svc, err := switches.New(switchesdb.New(db), modules, flags, now)
	if err != nil {
		return nil, err
	}
	return &SwitchesService{svc: svc, http: admin.NewSwitches(svc, log)}, nil
}

// flagsPort et modulesPort adaptent le service aux deux ports, dont les
// méthodes portent le même nom.
type (
	flagsPort   struct{ svc *switches.Service }
	modulesPort struct{ svc *switches.Service }
)

func (p flagsPort) Enabled(ctx context.Context, f Flag) (bool, error) {
	return p.svc.FlagEnabled(ctx, string(f))
}

func (p modulesPort) Enabled(ctx context.Context, name string) (bool, error) {
	return p.svc.ModuleEnabled(ctx, name)
}

// Flags renvoie le port de lecture des flags.
func (s *SwitchesService) Flags() Flags { return flagsPort{s.svc} }

// Modules renvoie le port de lecture des interrupteurs de brique.
func (s *SwitchesService) Modules() Modules { return modulesPort{s.svc} }

// ListModules : GET /api/admin/modules.
func (s *SwitchesService) ListModules(w http.ResponseWriter, r *http.Request) {
	s.http.ListModules(w, r)
}

// EnableModule : POST /api/admin/modules/{module}/enable.
func (s *SwitchesService) EnableModule(w http.ResponseWriter, r *http.Request) {
	s.http.EnableModule(w, r)
}

// DisableModule : POST /api/admin/modules/{module}/disable.
func (s *SwitchesService) DisableModule(w http.ResponseWriter, r *http.Request) {
	s.http.DisableModule(w, r)
}

// ListFlags : GET /api/admin/flags.
func (s *SwitchesService) ListFlags(w http.ResponseWriter, r *http.Request) { s.http.ListFlags(w, r) }

// EnableFlag : POST /api/admin/flags/{name}/enable.
func (s *SwitchesService) EnableFlag(w http.ResponseWriter, r *http.Request) { s.http.EnableFlag(w, r) }

// DisableFlag : POST /api/admin/flags/{name}/disable.
func (s *SwitchesService) DisableFlag(w http.ResponseWriter, r *http.Request) {
	s.http.DisableFlag(w, r)
}

// FrontFlags : GET /api/flags.
func (s *SwitchesService) FrontFlags(w http.ResponseWriter, r *http.Request) { s.http.FrontFlags(w, r) }

// Erreurs du contrôle de flag.
var (
	errFeatureDisabled  = httpx.NotFound("feature_disabled", "fonctionnalité désactivée")
	errSwitchesDatabase = httpx.Unavailable("database_unavailable", "base de données indisponible")
)

// checkTimeout borne la lecture d'un flag.
const checkTimeout = 2 * time.Second

// RequireFlag ne laisse passer vers next que si le flag f est activé : sinon
// 404 feature_disabled, comme si la route n'existait pas. Une panne donne 503
// database_unavailable ; un flag non déclaré (défaut de câblage) donne 500
// internal : jamais une ouverture. L'api fait autorité : chaque route
// derrière un flag passe par ici, quoi que le front affiche.
func RequireFlag(flags Flags, f Flag, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), checkTimeout)
		on, err := flags.Enabled(ctx, f)
		cancel()
		switch {
		case errors.Is(err, ErrFlagNotFound):
			httpx.WriteError(w, log, err) // 500 internal, détail au journal
		case err != nil:
			log.Error("lecture du flag impossible", "flag", string(f), "err", err)
			httpx.WriteError(w, log, errSwitchesDatabase)
		case !on:
			httpx.WriteError(w, log, errFeatureDisabled)
		default:
			next.ServeHTTP(w, r)
		}
	})
}
