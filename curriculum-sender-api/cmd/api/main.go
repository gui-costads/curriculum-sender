// Command api is the composition root: it reads configuration, wires the
// concrete adapters together and starts the HTTP server. It holds no
// business logic, which is why it has no unit tests of its own.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	// Our package is also named "http"; the alias avoids clashing with net/http.
	api "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/interfaces/http"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	port := envOr("HTTP_PORT", "8080")

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: api.NewRouter(),
		// Without a header timeout a slow client could hold a connection forever.
		ReadHeaderTimeout: 5 * time.Second,
	}

	// ctx is cancelled when the process receives Ctrl+C (SIGINT) or SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ListenAndServe blocks, so it runs in its own goroutine and reports
	// back through a channel.
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("server listening", "addr", "http://localhost:"+port)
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

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
