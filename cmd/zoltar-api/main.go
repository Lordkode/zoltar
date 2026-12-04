// Commande zoltar-api.
//
//	zoltar-api              démarre le serveur HTTP
//	zoltar-api healthcheck  interroge /healthz en local ; code de sortie 0 si sain.
//	                        Utilisé par le HEALTHCHECK du Dockerfile (l'image
//	                        distroless n'a ni shell ni curl).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Lordkode/zoltar/internal/buildinfo"
	"github.com/Lordkode/zoltar/internal/config"
	"github.com/Lordkode/zoltar/internal/httpapi"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("arrêt sur erreur", "err", err)
		os.Exit(1)
	}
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

	srv := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler:           httpapi.NewHandler(cfg.Env, pool, log),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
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
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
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
