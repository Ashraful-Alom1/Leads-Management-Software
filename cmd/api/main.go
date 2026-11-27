package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/account"
	"github.com/leadpulse/leadpulse/internal/activity"
	"github.com/leadpulse/leadpulse/internal/agent"
	"github.com/leadpulse/leadpulse/internal/ai/gateway"
	"github.com/leadpulse/leadpulse/internal/analytics"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/integration"
	"github.com/leadpulse/leadpulse/internal/lead"
	"github.com/leadpulse/leadpulse/internal/notification"
	"github.com/leadpulse/leadpulse/internal/pipeline"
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
		if pingErr := rdb.Ping(ctx).Err(); pingErr != nil {
			log.Warn("redis unavailable, using in-memory rate limit fallback", "err", pingErr)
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

	auditSvc := audit.NewService()
	auditH := audit.NewHandler(auditSvc)
	authSvc := auth.NewService(auditSvc)
	authH := auth.NewHandler(authSvc, cfg.IPHashSalt)
	pipeSvc := pipeline.NewService()
	pipeH := pipeline.NewHandler(pipeSvc)
	leadSvc := lead.NewService(auditSvc)
	leadH := lead.NewHandler(leadSvc, cfg.IPHashSalt)
	aiGW := gateway.NewService(cfg.AnthropicAPIKey, cfg.AIDefaultModel)
	aiH := gateway.NewHandler(aiGW)
	actSvc := activity.NewService(leadSvc, aiGW)
	actH := activity.NewHandler(actSvc)
	anaSvc := analytics.NewService(auditSvc)
	anaH := analytics.NewHandler(anaSvc, cfg.IPHashSalt)
	privH := tracking.NewPrivacyHandler(auditSvc, cfg.IPHashSalt)
	intH := integration.NewHandler(auditSvc, cfg.IPHashSalt)
	ntfSvc := notification.NewService()
	ntfH := notification.NewHandler(ntfSvc)
	accSvc := account.NewService(auditSvc)
	accH := account.NewHandler(accSvc, cfg.IPHashSalt)
	agentSvc := agent.NewService(pool, rdb, aiGW, leadSvc, auditSvc, ntfSvc)
	agentH := agent.NewHandler(agentSvc, cfg.IPHashSalt)

	authMW := auth.NewMiddleware(fbVerifier, auth.NewPGUserLoader(pool), pool)
	rateLimiter := auth.NewRateLimiter(rdb, 300, time.Minute)

	checkSchemaReady(ctx, pool, log)

	r := buildRouter(cfg, log, pool, rateLimiter, authMW, authH, pipeH, leadH, actH, aiH, auditH, anaH, privH, intH, ntfH, accH, agentH)

	srv := &http.Server{
		Addr:              cfg.APIAddr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("api server starting", "addr", cfg.APIAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("api server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("api server shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("api server shutdown error", "err", err)
	}
}

func buildRouter(
	cfg config.Config,
	log *slog.Logger,
	pool *pgxpool.Pool,
	rl *auth.RateLimiter,
	authMW *auth.Middleware,
	authH *auth.Handler,
	pipeH *pipeline.Handler,
	leadH *lead.Handler,
	actH *activity.Handler,
	aiH *gateway.Handler,
	auditH *audit.Handler,
	anaH *analytics.Handler,
	privH *tracking.PrivacyHandler,
	intH *integration.Handler,
	ntfH *notification.Handler,
	accH *account.Handler,
	agentH *agent.Handler,
) http.Handler {
	r := chi.NewRouter()
	r.Use(auth.RequestIDMiddleware)
	r.Use(auth.SecurityHeadersMiddleware)
	r.Use(auth.LoggerMiddleware(log))
	r.Use(corsMiddleware(cfg.CORSAllowedOrigins))
	r.Use(auth.RecoverMiddleware)
	r.Use(rl.Middleware)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Post("/v1/capture/forms/{key}", leadH.CaptureForm(pool))

	r.Route("/v1", func(r chi.Router) {
		r.Use(authMW.Authenticate(false))
		r.Use(authMW.TenantTx)

		r.Post("/auth/session", authH.CreateSession)
		r.Get("/me", authH.GetMe)
		r.Patch("/me", authH.UpdateMe)
		r.Post("/me/acknowledge-tracking", authH.AcknowledgeTracking)

		r.Get("/users", authH.ListUsers)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/users", authH.InviteUser)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Patch("/users/{id}", authH.UpdateUserAdmin)
		r.Get("/teams", authH.ListTeams)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/teams", authH.CreateTeam)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/teams/{id}/members", authH.AddTeamMember)
		r.Get("/tenant/settings", authH.GetTenantSettings)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Patch("/tenant/settings", authH.UpdateTenantSettings)

		r.Get("/pipelines", pipeH.List)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/pipelines", pipeH.Create)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/pipelines/{id}/stages", pipeH.CreateStage)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Delete("/stages/{id}", pipeH.DeleteStage)

		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/leads", leadH.List)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/leads", leadH.Create)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/leads/import", leadH.Import)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/leads/bulk", leadH.BulkAction)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/leads/{id}", leadH.Get)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Patch("/leads/{id}", leadH.Update)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Delete("/leads/{id}", leadH.Delete)
		r.With(auth.RequirePermission(auth.PermReassignLeads)).Post("/leads/{id}/assign", leadH.Assign)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/leads/{id}/duplicates", leadH.FindDuplicates)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/leads/{id}/merge", leadH.Merge)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/leads/{id}/timeline", actH.GetTimeline)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/leads/{id}/engagement", anaH.LeadEngagement)

		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/inbox", actH.ListInbox)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/activities", actH.CreateActivity)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/tasks", actH.ListTasks)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/tasks", actH.CreateTask)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Patch("/tasks/{id}", actH.CompleteTask)

		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/analytics/funnel", anaH.Funnel)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/analytics/speed-to-lead", anaH.SpeedToLead)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/analytics/stuck-leads", anaH.StuckLeads)
		r.With(auth.RequirePermission(auth.PermViewTeamTracking)).Get("/analytics/rep-summary", anaH.RepSummary)
		r.With(auth.RequirePermission(auth.PermViewOwnTracking)).Get("/analytics/reps/{id}/activity", anaH.RepActivity)

		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Post("/ai/score/{leadId}", aiH.ScoreLead)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Post("/ai/summary/{leadId}", aiH.SummarizeLead)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/ai/draft-email", aiH.DraftEmail)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Post("/ai/next-action/{leadId}", aiH.RecommendAction)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Post("/ai/suggestions/{id}/feedback", aiH.SubmitFeedback)

		r.Get("/notifications", ntfH.List)
		r.Get("/notifications/stream", ntfH.Stream)
		r.Post("/notifications/{id}/read", ntfH.MarkRead)

		r.Get("/privacy/my-tracking-data", privH.MyTrackingData)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/privacy/leads/{id}/erase", privH.EraseLead)

		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Get("/webhooks", intH.ListWebhooks)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/webhooks", intH.CreateWebhook)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Delete("/webhooks/{id}", intH.DeleteWebhook)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Get("/api-keys", intH.ListAPIKeys)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/api-keys", intH.CreateAPIKey)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Delete("/api-keys/{id}", intH.RevokeAPIKey)

		r.With(auth.RequirePermission(auth.PermViewAudit)).Get("/audit", auditH.List)

		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/accounts", accH.List)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/accounts", accH.Create)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/accounts/{id}", accH.Get)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Patch("/accounts/{id}", accH.Update)

		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/agent/diagnostics", agentH.Diagnostics)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Get("/agent/runs", agentH.ListRuns)
		r.With(auth.RequirePermission(auth.PermEditLeads)).Post("/agent/execute", agentH.ExecutePlaybook)
		r.With(auth.RequirePermission(auth.PermViewOwnLeads)).Post("/agent/chat", agentH.Chat)

		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Get("/routing-rules", agentH.ListRoutingRules)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Post("/routing-rules", agentH.CreateRoutingRule)
		r.With(auth.RequirePermission(auth.PermConfigurePipelines)).Delete("/routing-rules/{id}", agentH.DeleteRoutingRule)
	})

	return r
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
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, If-Match, X-Request-ID")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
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

func checkSchemaReady(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) {
	var hasAgentRuns bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.agent_runs') IS NOT NULL`).Scan(&hasAgentRuns); err != nil {
		log.Warn("schema readiness probe failed — ensure Postgres is running and migrations are applied", "err", err)
		return
	}
	if !hasAgentRuns {
		log.Warn("database schema is missing latest migrations (00006/00007). Run: goose -dir db/migrations postgres ... up")
	}
}
