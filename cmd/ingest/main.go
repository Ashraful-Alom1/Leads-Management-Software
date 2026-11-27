package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/config"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/logger"
	"github.com/leadpulse/leadpulse/internal/tracking"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg := config.Load()
	log := logger.New(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
		})
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Warn("redis unavailable, ingest running in degraded fallback mode", "err", err)
			_ = rdb.Close()
			rdb = nil
		} else {
			defer func() { _ = rdb.Close() }()
		}
	}

	fbVerifier, err := auth.NewFirebaseVerifier(ctx, cfg.FirebaseProjectID)
	if err != nil {
		log.Error("failed to initialize firebase verifier", "err", err)
		os.Exit(1)
	}

	authMW := auth.NewMiddleware(fbVerifier, auth.NewPGUserLoader(pool), pool)
	rateLimiter := auth.NewRateLimiter(rdb, 1200, time.Minute)
	ingestH := tracking.NewIngestHandler(rdb, cfg.IPHashSalt, "1.0.0")
	pixelH := tracking.NewPixelHandler(pool)

	r := chi.NewRouter()
	r.Use(auth.RequestIDMiddleware)
	r.Use(auth.SecurityHeadersMiddleware)
	r.Use(auth.LoggerMiddleware(log))
	r.Use(corsMiddleware(cfg.CORSAllowedOrigins))
	r.Use(auth.RecoverMiddleware)
	r.Use(rateLimiter.Middleware)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "ingest"})
	})

	// Public email open pixel & click redirect
	r.Get("/v1/t/o/{token}", pixelH.OpenPixel)
	r.Get("/v1/t/c/{token}", pixelH.ClickRedirect)

	// Authenticated tracking event batch ingest -> Redis Stream -> 202 Accepted
	r.With(authMW.Authenticate(false)).Post("/v1/events", ingestH.IngestBatch)

	srv := &http.Server{
		Addr:              cfg.IngestAddr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("ingest server starting", "addr", cfg.IngestAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("ingest server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func corsMiddleware(allowed []string) func(http.Handler) http.Handler {
	allowMap := make(map[string]bool, len(allowed))
	for _, o := range allowed {
		allowMap[strings.TrimSpace(o)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && (allowMap[origin] || isLocalDevOrigin(origin)) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isLocalDevOrigin(origin string) bool {
	return strings.HasPrefix(origin, "http://localhost:") ||
		strings.HasPrefix(origin, "http://127.0.0.1:") ||
		strings.HasPrefix(origin, "http://10.") ||
		strings.HasPrefix(origin, "http://192.168.") ||
		origin == "http://localhost" ||
		origin == "http://127.0.0.1"
}
