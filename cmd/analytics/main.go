// Command analytics tails caddy's json access log into postgres and
// serves a server-rendered ui (overview, requests) plus the beacon
// ingest endpoint.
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

	"git.orcachill.in/max/analytics/internal/caddytail"
	"git.orcachill.in/max/analytics/internal/config"
	"git.orcachill.in/max/analytics/internal/store"
	"git.orcachill.in/max/analytics/internal/web"
)

const usageText = `analytics — caddy request + pageview analytics (postgres)

usage:
  analytics [serve]            tail the access log and serve the ui (default)
  analytics migrate            apply postgres migrations and exit
  analytics version

configuration is read from the environment (or .env in the working
directory). see README.md and deploy/.env.example for the full list.
`

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "analytics:", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if cfg.IPSalt == "change-me" {
		logger.Warn("ANALYTICS_IP_SALT is the default; ip hashes are predictable. set it")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch {
	case len(os.Args) < 2 || os.Args[1] == "serve":
		if err := cmdServe(ctx, cfg, logger); err != nil {
			logger.Error("serve", "error", err)
			os.Exit(1)
		}
	case os.Args[1] == "migrate":
		if err := cmdMigrate(ctx, cfg, logger); err != nil {
			logger.Error("migrate", "error", err)
			os.Exit(1)
		}
	case os.Args[1] == "version", os.Args[1] == "--version", os.Args[1] == "-v":
		fmt.Println("analytics 0.2.0")
	case os.Args[1] == "help", os.Args[1] == "-h", os.Args[1] == "--help":
		fmt.Print(usageText)
	default:
		fmt.Fprintf(os.Stderr, "analytics: unknown command %q\n\n%s", os.Args[1], usageText)
		os.Exit(2)
	}
}

func cmdMigrate(ctx context.Context, cfg *config.Config, logger *slog.Logger) error {
	if err := cfg.RequireDB(); err != nil {
		return err
	}
	st, err := store.NewStore(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	logger.Info("migrations applied")
	return nil
}

func cmdServe(ctx context.Context, cfg *config.Config, logger *slog.Logger) error {
	if err := cfg.RequireDB(); err != nil {
		return err
	}
	st, err := store.NewStore(ctx, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}

	tailer := &caddytail.Tailer{
		Path:         cfg.LogFile,
		PollInterval: cfg.PollInterval,
		BatchSize:    cfg.BatchSize,
		Salt:         cfg.IPSalt,
		Store:        st,
		Logger:       logger,
	}
	go tailer.Run(ctx)

	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := st.Prune(ctx, cfg.RetentionDays); err != nil {
					logger.Error("prune", "error", err)
				}
			}
		}
	}()

	ui, err := web.New(st, logger)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: cfg.Addr, Handler: ui.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	logger.Info("listening", "addr", cfg.Addr, "log_file", cfg.LogFile)
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
