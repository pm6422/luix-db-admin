// Command dbadmin runs the Luix DB Admin server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	dbadmin "github.com/pm6422/luix-db-admin"
	"github.com/pm6422/luix-db-admin/internal/api"
	"github.com/pm6422/luix-db-admin/internal/config"
	"github.com/pm6422/luix-db-admin/internal/service"

	"github.com/pm6422/luix-go/banner"
	"github.com/pm6422/luix-go/sqlite"
	"github.com/pm6422/luix-go/web"
)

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
	return web.Serve(ctx, web.Server{ // no write timeout: queries and exports may take long
		Port:    cfg.Port,
		Handler: api.NewRouter(deps),
		Started: func() {
			banner.LogStartup(banner.StartupInfo{AppName: config.AppName, Port: cfg.Port, Profiles: cfg.Profile, AuthMode: strings.ToUpper(cfg.AuthMode), LogLevel: cfg.LogLevel})
		},
	})
}
