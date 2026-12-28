// Command api is the composition root: it reads configuration, wires the
// concrete adapters together and starts the HTTP server. It holds no
// business logic; only the server it builds (address and timeouts) is
// tested, in main_test.go, because that is its security boundary.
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
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/password"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/postgres"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/qrcode"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/secretbox"
	// Our package is also named "http"; the alias avoids clashing with net/http.
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/web"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	addr := listenAddr()
	host, _, _ := net.SplitHostPort(addr)
	cfg, err := httpConfig()
	if err != nil {
		return err
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is not set (see .env.example)")
	}

	// Encrypts the second factors. Required, never made up here: a key lost at
	// the next start would lock everyone out.
	box, err := secretbox.New(os.Getenv("SECOND_FACTOR_KEY"))
	if err != nil {
		return fmt.Errorf("SECOND_FACTOR_KEY: %w; `go run ./cmd/accounts new-key` makes one", err)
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
	// Before anything else: a user that ignores row-level security would
	// disable the database's half of the isolation between Owners.
	if err := postgres.CheckRole(ctx, db); err != nil {
		return err
	}
	if err := postgres.Migrate(ctx, db, migrations.FS, os.Getenv("MIGRATE_AFTER_BACKUP")); err != nil {
		if errors.Is(err, postgres.ErrBackupNotConfirmed) {
			return fmt.Errorf("%w; then start once with MIGRATE_AFTER_BACKUP set to the migration's file name", err)
		}
		return err
	}

	// One Claude client serves every port that needs it. It reads
	// ANTHROPIC_API_KEY (or an `ant auth login` profile) by itself.
	model := envOr("ANTHROPIC_MODEL", llm.DefaultModel)
	claude := llm.New(model)
	// A missing key would otherwise show up only on the first job sent.
	go checkClaude(ctx, claude, model)

	srv := newServer(addr, newHandler(db, claude, box, cfg))

	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		slog.Warn("the API is reachable from other machines: put a proxy with HTTPS in front of it, or passwords travel readable and browsers refuse the session cookie", "host", host)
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

// httpConfig reads what publishing changes: the names the API answers to and
// the proxies in front of it.
func httpConfig() (api.Config, error) {
	proxies, err := api.ParseProxies(splitList(os.Getenv("TRUSTED_PROXY")))
	if err != nil {
		return api.Config{}, fmt.Errorf("TRUSTED_PROXY: %w", err)
	}
	return api.Config{
		// Names accepted in the Host header (DNS rebinding protection); add the
		// server name here if you expose the API on purpose.
		AllowedHosts:   append(slices.Clone(api.DefaultAllowedHosts), splitList(os.Getenv("HTTP_ALLOWED_HOSTS"))...),
		TrustedProxies: proxies,
		// The front built into the binary (npm run build:api), same origin.
		Front: web.New(web.Built()),
	}, nil
}

// newHandler wires concrete adapter -> use case -> HTTP. It is separate from
// run so the isolation test exercises the same wiring as the real server.
func newHandler(db *pgxpool.Pool, client *llm.Claude, box *secretbox.Box, cfg api.Config) http.Handler {
	resumeRepo := postgres.NewResumeRepository(db)
	resumes := application.NewResumeService(resumeRepo, time.Now)
	jobRepo := postgres.NewJobRepository(db)
	tailoredRepo := postgres.NewTailoredResumeRepository(db)
	jobFetcher := fetcher.New()
	usageRepo := postgres.NewUsageRepository(db)
	// Every service gets the metered Claude, never the client itself.
	claude := application.NewMeter(client, usageRepo, time.Now)
	tailoringSvc := application.NewTailoringService(
		resumeRepo, jobRepo, jobFetcher,
		claude, tailoredRepo, time.Now,
	)
	letterRepo := postgres.NewCoverLetterRepository(db)
	jobs := application.NewJobService(jobRepo, tailoredRepo, resumeRepo, postgres.NewIgnoredTermsRepository(db), letterRepo)
	letters := application.NewCoverLetterService(jobRepo, tailoredRepo, resumeRepo, claude, letterRepo, time.Now)
	chat := application.NewChatService(jobRepo, tailoredRepo, resumeRepo, letterRepo, claude, usageRepo, time.Now)
	questions := application.NewQuestionService(resumeRepo, jobFetcher, claude, usageRepo, time.Now)
	accountRepo := postgres.NewAccountRepository(db)
	accounts := application.NewAccountService(accountRepo, password.Argon2id{}, time.Now)
	sessionRepo := postgres.NewSessionRepository(db, box)
	profiles := application.NewProfileService(accountRepo, sessionRepo, sessionRepo, password.Argon2id{}, qrcode.Draw, time.Now)
	sessions := application.NewSessionService(accountRepo, sessionRepo, password.Argon2id{}, qrcode.Draw, time.Now)
	// docx.Text is a plain function: it is the dependency itself.
	importer := application.NewImportService(claude, docx.Text, usageRepo, time.Now)

	return api.NewRouter(
		api.Services{Resumes: resumes, Importer: importer, Tailor: tailoringSvc, Jobs: jobs, LLM: claude, Ignored: jobs, Usage: application.NewUsageService(usageRepo, usageRepo, time.Now), Letters: letters, Chat: chat, Questions: questions, Sessions: sessions, Invitations: accounts, Recoveries: accounts, Profiles: profiles},
		cfg,
	)
}

// listenAddr is where the API listens: HTTP_HOST and HTTP_PORT. Only this
// machine by default: the API itself speaks plain HTTP, so on a network the
// passwords and resumes would be readable. Exposing it is a choice.
func listenAddr() string {
	return net.JoinHostPort(envOr("HTTP_HOST", "127.0.0.1"), envOr("HTTP_PORT", "8080"))
}

// newServer builds the HTTP server on addr. It is separate from run (and
// tested) because it holds the listening address and the timeouts.
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		// addr, never ":"+port: an empty host means every network interface,
		// and the Host check alone does not stop another machine on the
		// network (it can send "Host: localhost").
		Addr:    addr,
		Handler: handler,
		// Without a header timeout a slow client could hold a connection forever.
		ReadHeaderTimeout: 5 * time.Second,
		// The whole request (headers + body, an upload included) must arrive
		// within a minute. No WriteTimeout: POST /api/jobs waits for Claude.
		ReadTimeout: time.Minute,
		IdleTimeout: 2 * time.Minute,
	}
}

// checkClaude warns in the log, at startup, when Claude cannot be called:
// no credential, a refused key, an unknown model, no network. It is the free
// GET /v1/models call of /api/llm/status, run in a goroutine so a slow
// network does not delay the server. The API starts either way: the base
// resume and the history work without Claude.
func checkClaude(ctx context.Context, claude *llm.Claude, model string) {
	if !claude.PriceKnown() {
		slog.Warn("this model has no known price, so the monthly limit cannot hold: every call will be refused (choose another ANTHROPIC_MODEL or add its price to llm/pricing.go)", "model", model)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := claude.Check(ctx); err != nil {
		slog.Warn("Claude cannot be called: generating and importing will fail until this is fixed (set ANTHROPIC_API_KEY or run `ant auth login`, check ANTHROPIC_MODEL)",
			"model", model, "error", err)
		return
	}
	slog.Info("Claude is reachable", "model", model)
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
