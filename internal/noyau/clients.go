package noyau

import (
	"context"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Lordkode/zoltar/internal/noyau/internal/admin"
	"github.com/Lordkode/zoltar/internal/noyau/internal/clients"
	"github.com/Lordkode/zoltar/internal/noyau/internal/clientsdb"
)

// personalClientID est l'identifiant fixe du contexte perso (migration 0003).
var personalClientID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

// PersonalClientID renvoie l'identifiant fixe du contexte perso, le même dans
// tous les environnements (posé par la migration 0003). Un uuid.UUID est un
// tableau : Go n'en fait pas une constante, et une fonction empêche qu'un
// autre paquet ne le réassigne.
func PersonalClientID() uuid.UUID { return personalClientID }

// ClientKind est la nature d'un client.
type ClientKind string

// Natures d'un client.
const (
	ClientKindPersonal ClientKind = "personal" // le contexte perso, unique
	ClientKindClient   ClientKind = "client"
)

// Client est un client déclaré, ou le contexte perso. Tout ce qui se
// rattache à un client porte son ID, jamais nul : le contexte perso en est un.
type Client struct {
	ID        uuid.UUID
	Kind      ClientKind
	Name      string
	CreatedAt time.Time  // UTC
	RetiredAt *time.Time // UTC ; nil : actif
}

// Retired dit si le client est retiré.
func (c Client) Retired() bool { return c.RetiredAt != nil }

// Clients est la lecture des clients offerte aux briques.
type Clients interface {
	// List renvoie tous les clients, retirés compris : le contexte perso
	// d'abord, puis par nom sans tenir compte de la casse.
	List(ctx context.Context) ([]Client, error)
}

// Admin est ce que httpapi monte de l'administration du noyau, derrière la
// chaîne /api (schéma → session → anti-CSRF) : clients (story 1.5), briques
// et flags (story 1.6), sources (story 2.1). Toujours servie, brique éteinte ou non : l'écran qui
// rallume ne doit jamais être verrouillé.
type Admin interface {
	// ListClients : GET /api/admin/clients.
	ListClients(w http.ResponseWriter, r *http.Request)
	// DeclareClient : POST /api/admin/clients.
	DeclareClient(w http.ResponseWriter, r *http.Request)
	// RetireClient : POST /api/admin/clients/{id}/retire.
	RetireClient(w http.ResponseWriter, r *http.Request)
	// ReactivateClient : POST /api/admin/clients/{id}/reactivate.
	ReactivateClient(w http.ResponseWriter, r *http.Request)
	// ListModules : GET /api/admin/modules.
	ListModules(w http.ResponseWriter, r *http.Request)
	// EnableModule : POST /api/admin/modules/{module}/enable.
	EnableModule(w http.ResponseWriter, r *http.Request)
	// DisableModule : POST /api/admin/modules/{module}/disable.
	DisableModule(w http.ResponseWriter, r *http.Request)
	// ListFlags : GET /api/admin/flags.
	ListFlags(w http.ResponseWriter, r *http.Request)
	// EnableFlag : POST /api/admin/flags/{name}/enable.
	EnableFlag(w http.ResponseWriter, r *http.Request)
	// DisableFlag : POST /api/admin/flags/{name}/disable.
	DisableFlag(w http.ResponseWriter, r *http.Request)
	// FrontFlags : GET /api/flags, l'état des flags pour la navigation du
	// front (hors /api/admin, mais servi au même titre).
	FrontFlags(w http.ResponseWriter, r *http.Request)
	// ListSources : GET /api/admin/sources.
	ListSources(w http.ResponseWriter, r *http.Request)
	// DeclareSource : POST /api/admin/sources.
	DeclareSource(w http.ResponseWriter, r *http.Request)
	// EnableSource : POST /api/admin/sources/{id}/enable.
	EnableSource(w http.ResponseWriter, r *http.Request)
	// DisableSource : POST /api/admin/sources/{id}/disable.
	DisableSource(w http.ResponseWriter, r *http.Request)
	// StartSourceOAuth : GET /api/admin/sources/{id}/oauth/start, derrière
	// le flag SourceGoogleCalendar.
	StartSourceOAuth(w http.ResponseWriter, r *http.Request)
	// SourceOAuthCallback : GET /api/admin/sources/oauth/callback, retour du
	// fournisseur, derrière le flag SourceGoogleCalendar.
	SourceOAuthCallback(w http.ResponseWriter, r *http.Request)
}

// AdminService implémente Admin en réunissant les clients, les
// interrupteurs et les sources.
type AdminService struct {
	*ClientsService
	*SwitchesService
	*SourcesService
}

var _ Admin = AdminService{}

// NewAdmin réunit l'administration des clients, des interrupteurs et des
// sources.
func NewAdmin(c *ClientsService, s *SwitchesService, src *SourcesService) AdminService {
	return AdminService{ClientsService: c, SwitchesService: s, SourcesService: src}
}

// ClientsDB est l'accès à la base des clients : *pgxpool.Pool convient.
type ClientsDB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ClientsService implémente Clients, et les handlers clients d'Admin, sur
// noyau.clients.
type ClientsService struct {
	svc  *clients.Service
	http *admin.Handler
}

var _ Clients = (*ClientsService)(nil)

// NewClients construit les clients du noyau. now est l'horloge et newID le
// générateur d'UUIDv7 (uuid.NewV7 en production) : tous deux injectés.
func NewClients(db ClientsDB, now func() time.Time, newID func() uuid.UUID, log *slog.Logger) *ClientsService {
	svc := clients.New(clientsdb.New(db), now, newID)
	return &ClientsService{svc: svc, http: admin.New(svc, log)}
}

// List implémente Clients.
func (s *ClientsService) List(ctx context.Context) ([]Client, error) {
	list, err := s.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Client, len(list))
	for i, c := range list {
		out[i] = Client{ID: c.ID, Kind: ClientKind(c.Kind), Name: c.Name, CreatedAt: c.CreatedAt, RetiredAt: c.RetiredAt}
	}
	return out, nil
}

// ListClients implémente Admin.
func (s *ClientsService) ListClients(w http.ResponseWriter, r *http.Request) { s.http.List(w, r) }

// DeclareClient implémente Admin.
func (s *ClientsService) DeclareClient(w http.ResponseWriter, r *http.Request) { s.http.Declare(w, r) }

// RetireClient implémente Admin.
func (s *ClientsService) RetireClient(w http.ResponseWriter, r *http.Request) { s.http.Retire(w, r) }

// ReactivateClient implémente Admin.
func (s *ClientsService) ReactivateClient(w http.ResponseWriter, r *http.Request) {
	s.http.Reactivate(w, r)
}
