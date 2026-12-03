// Command specide runs the Spec IDE server.
//
// Usage:
//
//	specide serve
//	specide user add --login anna --name "Анна Петрова" --email anna@example.com --role editor
//
// Configuration comes from SPECIDE_* environment variables, see
// internal/config.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/egor-bondarev/specide/internal/config"
	"github.com/egor-bondarev/specide/internal/gitservice"
	"github.com/egor-bondarev/specide/internal/httpapi"
	"github.com/egor-bondarev/specide/internal/store"
	"github.com/egor-bondarev/specide/internal/webui"
)

const usage = `usage:
  specide serve
  specide user add --login LOGIN --name NAME --email EMAIL --role editor|viewer`

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch {
	case len(os.Args) == 2 && os.Args[1] == "serve":
		err = serve(ctx, log)
	case len(os.Args) >= 3 && os.Args[1] == "user" && os.Args[2] == "add":
		err = userAdd(ctx, os.Args[3:], os.Stdin, os.Stdout, os.Getenv)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "specide:", err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	if cfg.RemoteURL == "" {
		return errors.New("SPECIDE_REMOTE_URL is required")
	}
	db, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()

	git := gitservice.NewRunner(cfg.SSHKeyPath)
	mirror, err := gitservice.OpenMirror(ctx, git, cfg.MirrorDir(), cfg.RemoteURL)
	if err != nil {
		return err
	}
	if err := mirror.Sync(ctx); err != nil {
		return err
	}
	go syncLoop(ctx, log, mirror, cfg.FetchInterval)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           routes(httpapi.NewHandler(mirror, gitservice.NewClones(mirror, cfg.ClonesDir(), cfg.RemoteURL), db, log, cfg.CookieSecure), webui.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", cfg.Listen)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// routes serves the API under /api/ and the frontend everywhere else, from
// one origin: no CORS, and the session cookie is shared by both.
func routes(api, ui http.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", ui)
	return mux
}

// syncLoop fetches the remote into the mirror until ctx is cancelled. A failed
// fetch is logged and retried on the next tick: the API keeps serving the last
// fetched state.
func syncLoop(ctx context.Context, log *slog.Logger, mirror *gitservice.Mirror, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := mirror.Sync(ctx); err != nil && ctx.Err() == nil {
				log.Warn("mirror sync failed", "err", err)
			}
		}
	}
}
