// Command server runs the learning platform's backend: the browser-facing
// API and the Agent-facing MCP endpoint, in one process, over one database.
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

	"github.com/gin-gonic/gin"

	"github.com/thekogo/learning-platform/backend/internal/config"
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/mcpsrv"
	"github.com/thekogo/learning-platform/backend/internal/service"
	"github.com/thekogo/learning-platform/backend/internal/store"
	"github.com/thekogo/learning-platform/backend/internal/web"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	if err := run(log); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// A missing DATABASE_URL is a warning, not a failure: the frontend team
	// needs something to point at before the database exists, and every data
	// route answers 503 until it does.
	var st *store.Store
	databaseReady := false
	if cfg.DatabaseURL != "" {
		connectCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		pool, err := store.Connect(connectCtx, cfg.DatabaseURL)
		cancel()
		if err != nil {
			return err
		}
		defer pool.Close()
		st = store.New(pool)
		databaseReady = true
	} else {
		log.Warn("no DATABASE_URL: data endpoints will answer 503")
		st = store.New(nil)
	}

	svc := service.New(st, cfg.DuplicateGuardWindow, log)
	provider := identity.NewSupabaseAuth(cfg.SupabaseURL, cfg.SupabaseAnonKey, nil)
	verifier := identity.NewJWTVerifier(identity.NewKeySet(cfg.JWKSURL, nil), cfg.JWTIssuer)
	auth := identity.NewAuthenticator(verifier, provider, st, st, identity.Options{
		MCPAudience:   cfg.MCPAudience,
		SessionTTL:    cfg.SessionTTL,
		RefreshLeeway: cfg.SessionRefreshLeeway,
	})

	router := gin.New()
	router.Use(gin.Recovery())
	if len(cfg.CORSAllowedOrigins) > 0 {
		router.Use(web.CORS(cfg.CORSAllowedOrigins))
	}
	// `/health`, not `/healthz`. Google's frontend swallows `/healthz` before it
	// reaches Cloud Run — measured on the deployed service, where `/healthz`
	// answered a Google 404 page with no `Server` header while `/health`,
	// `/livez`, `/readyz` and every other path reached this router. A health
	// check that works locally and 404s in production is worse than none.
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": databaseReady})
	})

	api := web.NewAPI(svc, auth, web.CookieOptions{
		Name:     cfg.SessionCookieName,
		Domain:   cfg.SessionCookieDomain,
		Secure:   cfg.SessionCookieSecure,
		SameSite: cfg.SessionCookieSameSite,
		MaxAge:   cfg.SessionTTL,
	})
	apiGroup := router.Group("")
	apiGroup.Use(web.RequireDatabase(databaseReady))
	api.Mount(apiGroup)

	mcpServer := mcpsrv.New(svc, auth, mcpsrv.Options{
		ResourceURL:         cfg.MCPResourceURL(),
		AuthorizationServer: cfg.OAuthAuthorizationServer,
		MetadataURL:         cfg.PublicBaseURL + "/.well-known/oauth-protected-resource",
		DatabaseReady:       databaseReady,
	}, log)
	mcpServer.Mount(router)

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		log.Info("listening", "port", cfg.Port, "database", databaseReady)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
