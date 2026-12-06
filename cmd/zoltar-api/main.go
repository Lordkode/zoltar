// Commande zoltar-api, seul binaire de l'image (ADR-0006).
//
//	zoltar-api              démarre le serveur HTTP (équivaut à serve)
//	zoltar-api serve        démarre le serveur HTTP
//	zoltar-api healthcheck  interroge /healthz en local ; code de sortie 0 si sain.
//	                        Utilisé par le HEALTHCHECK du Dockerfile (l'image
//	                        distroless n'a ni shell ni curl).
//	zoltar-api migrate      applique les migrations du schéma (PG* seules) ;
//	                        lancée par le déploiement, jamais par serve.
//	zoltar-api help         affiche l'usage sur la sortie standard, code 0
//	                        (aussi -h et --help)
//
// Toute autre sous-commande, ou un argument en trop, est rejetée avec le
// code 2, avant toute lecture de configuration : une ancienne image lancée
// avec une sous-commande qu'elle ne connaît pas échoue au lieu de démarrer
// un serveur.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/buildinfo"
	"github.com/Lordkode/zoltar/internal/cockpit"
	"github.com/Lordkode/zoltar/internal/config"
	"github.com/Lordkode/zoltar/internal/httpapi"
	"github.com/Lordkode/zoltar/internal/noyau"
	"github.com/Lordkode/zoltar/internal/platform/crypto"
	"github.com/Lordkode/zoltar/migrations"
)

// Sous-commandes reconnues par parseCommand.
const (
	cmdServe       = "serve"
	cmdHealthcheck = "healthcheck"
	cmdMigrate     = "migrate"
	cmdHelp        = "help"
)

const usage = `usage : zoltar-api [sous-commande]

Sous-commandes :
  serve        démarre le serveur HTTP (par défaut, sans argument)
  healthcheck  interroge /healthz en local ; code 0 si sain, 1 sinon
  migrate      applique les migrations du schéma ; code 0 si la base est à jour
  help         affiche cette aide (aussi -h, --help)
`

// Délais du serveur. Une connexion (contrôle du schéma puis LoginBudget) doit
// finir avant shutdownBudget, lui-même sous le délai de grâce de docker stop
// (SIGKILL après 10 s), et avant writeTimeout (vérifié par test).
const (
	writeTimeout    = 15 * time.Second
	shutdownBudget  = 8 * time.Second
	dockerStopGrace = 10 * time.Second
)

// errUsage signale un appel invalide : sous-commande inconnue ou argument en trop.
var errUsage = errors.New("appel invalide")

// parseCommand renvoie la sous-commande demandée par args (os.Args sans le nom
// du programme). Fonction pure : elle ne lit ni l'environnement ni la
// configuration, pour que le rejet ait lieu avant tout effet.
func parseCommand(args []string) (string, error) {
	if len(args) == 0 {
		return cmdServe, nil
	}
	var cmd string
	switch args[0] {
	case cmdServe, cmdHealthcheck, cmdMigrate:
		cmd = args[0]
	case cmdHelp, "-h", "--help":
		cmd = cmdHelp
	default:
		return "", fmt.Errorf("%w : sous-commande inconnue %q", errUsage, args[0])
	}
	if len(args) > 1 {
		return "", fmt.Errorf("%w : argument en trop %q après %s", errUsage, args[1], args[0])
	}
	return cmd, nil
}

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr, serve, healthcheck, migrate))
}

// realMain aiguille vers la sous-commande et renvoie le code de sortie.
// serve, health et migrate sont injectées pour que les tests prouvent qu'aucune n'est
// appelée sur un rejet. Chaque sous-commande a son cas explicite : une
// sous-commande acceptée par parseCommand mais oubliée ici est rejetée
// (code 2) au lieu de démarrer le serveur.
func realMain(args []string, stdout, stderr io.Writer, serve, health, migrate func() int) int {
	cmd, err := parseCommand(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "zoltar-api : %v\n\n%s", err, usage)
		return 2
	}
	switch cmd {
	case cmdServe:
		return serve()
	case cmdHealthcheck:
		return health()
	case cmdMigrate:
		return migrate()
	case cmdHelp:
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "zoltar-api : sous-commande %q non aiguillée\n\n%s", cmd, usage)
		return 2
	}
}

// serve démarre le serveur avec le logger JSON ; code 1 sur erreur.
func serve() int {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("arrêt sur erreur", "err", err)
		return 1
	}
	return 0
}

func run(log *slog.Logger) error {
	cfg, err := config.FromOS()
	if err != nil {
		return fmt.Errorf("configuration : %w", err)
	}
	log = log.With("env", cfg.Env)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Chaîne vide : pgx lit les variables libpq (PGHOST, PGUSER…). Le pool se
	// connecte à la demande : une base indisponible n'empêche pas le démarrage,
	// elle fait échouer /readyz.
	pool, err := pgxpool.New(ctx, "")
	if err != nil {
		return fmt.Errorf("pool postgres : %w", err)
	}
	defer pool.Close()

	// Connexion Google et sessions en base (story 1.4). Aucun appel réseau
	// ici : les points de terminaison de Google sont des constantes.
	access := noyau.NewAccess(noyau.AccessConfig{
		PublicURL:    cfg.PublicURL,
		AllowedEmail: cfg.AllowedEmail,
		ClientID:     cfg.LoginClientID,
		ClientSecret: cfg.LoginClientSecret,
		Provider:     googleProvider,
	}, pool, time.Now, log)

	// Clients du noyau (story 1.5) : horloge et générateur d'UUIDv7 injectés.
	clients := noyau.NewClients(pool, time.Now, uuid.NewV7, log)

	// Interrupteurs et flags (story 1.6) : seuls les briques et les flags
	// déclarés ici existent pour l'api. Aucune lecture en base ici.
	switches, err := noyau.NewSwitches(pool, declaredBricks(), coreFlags(), time.Now, log)
	if err != nil {
		return fmt.Errorf("registre des briques et des flags : %w", err)
	}

	// Sources et leur connexion OAuth (story 2.1) : client OAuth des sources,
	// jetons chiffrés par ZOLTAR_TOKEN_KEY, qui ne sert qu'à eux. Aucun appel
	// réseau ici.
	cipher, err := crypto.NewTokenCipher(cfg.TokenKey)
	if err != nil {
		return fmt.Errorf("chiffreur des jetons : %w", err)
	}
	sources := noyau.NewSources(pool, switches.Flags(), cipher, noyau.SourcesConfig{
		PublicURL:    cfg.PublicURL,
		ClientID:     cfg.GoogleSourceClientID,
		ClientSecret: cfg.GoogleSourceClientSecret,
		AuthURL:      googleProvider.AuthURL,
		TokenURL:     googleProvider.TokenURL,
	}, time.Now, uuid.NewV7, log)

	srv := &http.Server{
		Addr: net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler: httpapi.NewHandler(cfg.Env, pool, schemaReader{pool}, migrations.MinSchemaVersion, access,
			noyau.NewAdmin(clients, switches, sources), switches.Modules(), mountedBricks(switches.Flags(), log), log),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       60 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("démarrage", "addr", srv.Addr, "tree", buildinfo.Tree, "commit", buildinfo.Commit)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	// docker stop envoie SIGTERM puis SIGKILL après 10 s : on finit les requêtes en cours.
	log.Info("arrêt demandé, fin des requêtes en cours")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownBudget)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("arrêt : %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("arrêté proprement")
	return nil
}

// declaredBricks renvoie les briques enregistrées auprès du noyau, avec
// leurs flags. Une brique ajoutée ici l'est aussi dans mountedBricks (vérifié
// par test) et a sa ligne dans noyau.modules (migration).
func declaredBricks() []noyau.Brick {
	return []noyau.Brick{{Name: cockpit.Name, Flags: cockpit.Flags()}}
}

// coreFlags renvoie les flags du noyau : un par sorte de source (epic 2). Un
// flag ajouté ici a sa ligne, désactivée, dans noyau.flags (migration).
func coreFlags() []noyau.Flag { return []noyau.Flag{noyau.SourceGoogleCalendar} }

// mountedBricks renvoie les routes de chaque brique, que httpapi monte sous
// /api/<nom>/ derrière son interrupteur.
func mountedBricks(flags noyau.Flags, log *slog.Logger) []httpapi.Brick {
	return []httpapi.Brick{{Name: cockpit.Name, Routes: cockpit.Routes(flags, log)}}
}

// googleProvider décrit Google comme fournisseur OIDC, sans découverte
// (https://accounts.google.com/.well-known/openid-configuration). go-oidc
// accepte aussi l'émetteur « accounts.google.com » que Google emploie parfois.
var googleProvider = noyau.Provider{ //nolint:gosec // G101 : URL publiques, aucun secret
	Issuer:   "https://accounts.google.com",
	AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
	TokenURL: "https://oauth2.googleapis.com/token",
	JWKSURL:  "https://www.googleapis.com/oauth2/v3/certs",
}

// schemaReader branche la lecture de version du paquet migrations sur le pool
// de serve (lecture seule).
type schemaReader struct{ pool *pgxpool.Pool }

func (s schemaReader) SchemaVersion(ctx context.Context) (int, error) {
	return migrations.Version(ctx, s.pool)
}

// migrate applique les migrations embarquées ; code 1 sur erreur. Journal JSON
// sans env : migrate ne lit que PG* (ADR-0006).
func migrate() int {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := runMigrate(log); err != nil {
		log.Error("migration en échec", "err", err)
		return 1
	}
	return 0
}

func runMigrate(log *slog.Logger) error {
	if err := config.DBFrom(os.Getenv); err != nil {
		return fmt.Errorf("configuration : %w", err)
	}

	// SIGTERM annule la migration en cours : pgx interrompt la requête et sa
	// transaction est annulée.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(connectCtx, "") // variables libpq, comme serve
	if err != nil {
		return fmt.Errorf("connexion postgres : %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()

	binary := migrations.Latest()
	log.Info("migration", "tree", buildinfo.Tree, "commit", buildinfo.Commit, "binary_version", binary)
	from, to, err := migrations.Apply(ctx, conn)
	if err != nil {
		// Les migrations validées avant l'échec restent : on dit jusqu'où on est allé.
		return fmt.Errorf("base passée de la version %d à %d avant l'échec : %w", from, to, err)
	}
	switch {
	case from > binary:
		// Cas normal après un rollback d'image : rien à faire, et surtout pas
		// d'échec qui bloquerait le déploiement de N-1.
		log.Warn("base plus récente que le binaire : rien appliqué", "db_version", from, "binary_version", binary)
	case from == to:
		log.Info("déjà à jour", "version", to)
	default:
		log.Info("migrations appliquées", "from", from, "to", to)
	}
	return nil
}

func healthcheck() int {
	port, err := config.PortFrom(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	url := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthz : HTTP %d\n", resp.StatusCode)
		return 1
	}
	return 0
}
