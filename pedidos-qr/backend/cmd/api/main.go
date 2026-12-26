// Command api es el servidor HTTP de la plataforma.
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
	"syscall"
	"time"

	"pedidos-qr/backend/internal/media"
	"pedidos-qr/backend/internal/order"
	"pedidos-qr/backend/internal/platform/config"
	"pedidos-qr/backend/internal/platform/db"
	"pedidos-qr/backend/internal/platform/httpx"
	"pedidos-qr/backend/internal/realtime"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)

	pool, err := db.NewPool(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Regla 1 de CLAUDE.md: la API nunca corre con un rol que salte RLS.
	if err := db.CheckAppRole(ctx, pool); err != nil {
		return err
	}

	if cfg.PanelDevMode {
		log.Warn("panel sin login (PANEL_DEV_MODE): solo para desarrollo local")
	}

	mediaStore, err := media.NewStore(cfg.MediaDir)
	if err != nil {
		return err
	}

	// Tiempo real: una conexión LISTEN para toda la API.
	hub := realtime.NewHub(cfg.DatabaseURL, log)
	go hub.Run(ctx)

	// Vence los pedidos de pago en caja que nadie pagó a tiempo.
	order.StartExpiryWorker(ctx, pool, log, mediaStore)

	d := deps{cfg: cfg, pool: pool, log: log, hub: hub, media: mediaStore}
	handler := httpx.NewRouter(log, pool, routes(d))
	if cfg.LoadTest {
		log.Warn("prueba de carga (LOAD_TEST): X-Load-Test-IP decide la IP del cliente; solo para desarrollo local")
		handler = httpx.LoadTestIP(handler)
	}
	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		// RealIP primero: los límites por IP ven al cliente, no al proxy.
		Handler:           httpx.RealIP(cfg.TrustedProxies)(handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		// Sin WriteTimeout: cortaría las conexiones SSE.
		// Al apagar, ctx se cancela y las conexiones SSE abiertas terminan
		// solas; si no, Shutdown esperaría hasta su límite.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("api listening", "config", cfg)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
