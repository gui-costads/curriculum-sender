// Command api is the composition root: it reads configuration, wires the
// concrete adapters together and starts the HTTP server. It holds no
// business logic, which is why it has no unit tests of its own.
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
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/docx"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/fetcher"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/llm"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/postgres"
	// Our package is also named "http"; the alias avoids clashing with net/http.
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	port := envOr("HTTP_PORT", "8080")
	// Only this machine by default: there is no login (ADR 0001), so whoever
	// reaches the port is treated as the Owner. Exposing it is a choice.
	host := envOr("HTTP_HOST", "127.0.0.1")
	addr := net.JoinHostPort(host, port)
	// Names accepted in the Host header (DNS rebinding protection); add the
	// server name here if you expose the API on purpose.
	allowedHosts := append(slices.Clone(api.DefaultAllowedHosts), splitList(os.Getenv("HTTP_ALLOWED_HOSTS"))...)
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set (see .env.example)")
	}

	// ctx is cancelled when the process receives Ctrl+C (SIGINT) or SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// A pool keeps a few connections open and shares them between requests.
	db, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("invalid DATABASE_URL: %w", err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		return fmt.Errorf("connecting to Postgres: %w", err)
	}
	if err := postgres.Migrate(ctx, db, migrations.FS); err != nil {
		return err
	}

	// Wiring: concrete adapter -> use case -> HTTP. Only main knows all three.
	resumeRepo := postgres.NewResumeRepository(db)
	resumes := application.NewResumeService(resumeRepo, time.Now)
	jobRepo := postgres.NewJobRepository(db)
	tailoredRepo := postgres.NewTailoredResumeRepository(db)
	// One Claude client serves both ports (tailoring and import). It reads
	// ANTHROPIC_API_KEY (or an `ant auth login` profile) by itself; a missing
	// credential shows up on the first request that calls Claude.
	claude := llm.New(envOr("ANTHROPIC_MODEL", llm.DefaultModel))
	tailoringSvc := application.NewTailoringService(
		resumeRepo, jobRepo, fetcher.New(),
		claude, tailoredRepo, time.Now,
	)
	jobs := application.NewJobService(jobRepo, tailoredRepo, resumeRepo)
	// docx.Text is a plain function: it is the dependency itself.
	importer := application.NewImportService(claude, docx.Text)

	srv := &http.Server{
		// addr, never ":"+port: an empty host means every network interface,
		// and the Host check alone does not stop another machine on the
		// network (it can send "Host: localhost").
		Addr: addr,
		Handler: api.NewRouter(
			api.Services{Resumes: resumes, Importer: importer, Tailor: tailoringSvc, Jobs: jobs, LLM: claude},
			api.Config{AllowedHosts: allowedHosts},
		),
		// Without a header timeout a slow client could hold a connection forever.
		ReadHeaderTimeout: 5 * time.Second,
		// The whole request (headers + body, an upload included) must arrive
		// within a minute. No WriteTimeout: POST /api/jobs waits for Claude.
		ReadTimeout: time.Minute,
		IdleTimeout: 2 * time.Minute,
	}

	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		slog.Warn("the API is reachable from other machines and has no login: anyone who reaches it acts as the Owner", "host", host)
	}

	// ListenAndServe blocks, so it runs in its own goroutine and reports
	// back through a channel.
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("server listening", "addr", "http://"+addr)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err // e.g. port already in use
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	// Graceful shutdown: stop accepting connections and give in-flight
	// requests up to 10s to finish.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// splitList reads a comma-separated list, ignoring empty items.
func splitList(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		if item = strings.ToLower(strings.TrimSpace(item)); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
