// Command dbadmin runs the Luix DB Admin server.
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
	"strings"
	"syscall"
	"time"

	dbadmin "github.com/pm6422/luix-db-admin"
	"github.com/pm6422/luix-db-admin/internal/api"
	"github.com/pm6422/luix-db-admin/internal/config"
	"github.com/pm6422/luix-db-admin/internal/service"

	"github.com/pm6422/luix-go/banner"
	"github.com/pm6422/luix-go/sqlite"
)

const shutdownGrace = 5 * time.Second

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Configuration error:", err)
		os.Exit(1)
	}
	banner.InitLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		slog.Error("Failed to run the server.", "err", err)
		os.Exit(1)
	}
	slog.Info("Stopped the server.")
}

func run(ctx context.Context, cfg config.Config) error {
	conn, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := sqlite.Migrate(ctx, conn, dbadmin.Migrations); err != nil {
		return err
	}
	deps, stopCleanup, err := api.NewAuth(ctx, cfg, conn)
	if err != nil {
		return err
	}
	defer stopCleanup()
	if deps.Service, err = service.New(cfg, conn); err != nil {
		return err
	}
	defer deps.Service.Close()
	return serve(ctx, cfg, api.NewRouter(deps))
}

// serve answers requests until ctx ends.
func serve(ctx context.Context, cfg config.Config, handler http.Handler) error {
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		return err
	}
	server := &http.Server{ // no write timeout: queries and exports may take long
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	banner.LogStartup(banner.StartupInfo{
		AppName: config.AppName, Port: cfg.Port, Profiles: cfg.Profile, AuthMode: strings.ToUpper(cfg.AuthMode), LogLevel: cfg.LogLevel,
	})

	select {
	case err := <-failed:
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}
	slog.Info("Stopping the server...")
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGrace)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}
