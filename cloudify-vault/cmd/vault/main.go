package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/ol1n/cloudify-vault/internal/config"
	vdb "github.com/ol1n/cloudify-vault/internal/db"
	"github.com/ol1n/cloudify-vault/internal/handler"
	"github.com/ol1n/cloudify-vault/internal/jobs"
	"github.com/ol1n/cloudify-vault/internal/nntp"
	"github.com/ol1n/cloudify-vault/internal/sse"
	"github.com/ol1n/cloudify-vault/internal/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}

	for _, dir := range []string{cfg.Vault.NZBDir, cfg.Vault.FilesDir, cfg.Vault.TmpDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			slog.Error("mkdir", "dir", dir, "err", err)
			os.Exit(1)
		}
	}

	db, err := vdb.Open(cfg.Vault.DBPath)
	if err != nil {
		slog.Error("db open", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	queries := vdb.New(db)

	nntpClient := nntp.NewClient(nntp.Config{
		Host:        cfg.NNTP.Host,
		Port:        cfg.NNTP.Port,
		TLS:         cfg.NNTP.TLS,
		User:        cfg.NNTP.User,
		Pass:        cfg.NNTP.Pass,
		Connections: cfg.NNTP.Connections,
		Newsgroup:   cfg.NNTP.Newsgroup,
	})
	defer nntpClient.Close()

	broker := sse.NewBroker()
	worker := jobs.NewWorker(queries, broker, cfg.NNTP.Connections/2+1)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cleaner := &storage.Cleaner{
		Queries:  queries,
		FilesDir: cfg.Vault.FilesDir,
		Interval: time.Hour,
	}
	cleaner.Start(ctx)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Minute))

	r.Get("/health", handler.Health)

	// Public routes: share info, file serving, job status for downloaders.
	sh := handler.NewShareHandler(handler.ShareDeps{
		Queries:    queries,
		Broker:     broker,
		Worker:     worker,
		NNTP:       nntpClient,
		NZBDir:     cfg.Vault.NZBDir,
		FilesDir:   cfg.Vault.FilesDir,
		PublicBase: cfg.Vault.PublicBaseURL,
	})
	sh.Mount(r)

	// Protected routes: upload (require API key).
	gate := handler.SkipPrefixes(
		handler.APIKey(cfg.Vault.APIKey),
		"/share/", "/job/", "/files/", "/health",
	)
	r.Group(func(pr chi.Router) {
		pr.Use(gate)

		uh := handler.NewUploadHandler(handler.UploadDeps{
			Queries:    queries,
			Broker:     broker,
			Worker:     worker,
			NNTP:       nntpClient,
			TmpDir:     cfg.Vault.TmpDir,
			NZBDir:     cfg.Vault.NZBDir,
			Poster:     cfg.NNTP.User,
			ShareTTL:   cfg.Vault.ShareTTL,
			PublicBase: cfg.Vault.PublicBaseURL,
		})
		uh.Mount(pr)
	})

	addr := fmt.Sprintf(":%d", cfg.Vault.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 30 * time.Second,
	}

	go func() {
		slog.Info("cloudify-vault listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http serve", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	worker.Wait()
}
