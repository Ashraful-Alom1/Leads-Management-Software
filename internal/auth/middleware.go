package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/logger"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
	"github.com/redis/go-redis/v9"
)

// UserLoader resolves a verified Firebase UID to a DB user inside a scoped lookup transaction.
type UserLoader interface {
	LoadByFirebaseUID(ctx context.Context, tok VerifiedToken) (Principal, bool, error)
}

// PGUserLoader loads user and team memberships from PostgreSQL.
type PGUserLoader struct {
	pool *pgxpool.Pool
}

// NewPGUserLoader creates a PGUserLoader backed by pool.
func NewPGUserLoader(pool *pgxpool.Pool) *PGUserLoader {
	return &PGUserLoader{pool: pool}
}

var errUserInactive = errors.New("user account is inactive")

// LoadByFirebaseUID resolves the user and team IDs inside a firebase_uid-scoped RLS transaction.
// If no UID matches and the Firebase token email is verified, it binds a pre-invited user row.
func (l *PGUserLoader) LoadByFirebaseUID(ctx context.Context, tok VerifiedToken) (Principal, bool, error) {
	var principal Principal
	var active bool
	err := tx.RunInFirebaseLookupTx(ctx, l.pool, tok.UID, func(pgtx pgx.Tx) error {
		q := db.New(pgtx)
		u, err := q.GetUserByFirebaseUID(ctx, tok.UID)
		if err != nil && tok.EmailVerified && strings.TrimSpace(tok.Email) != "" {
			invitedKey := "invited:" + strings.ToLower(strings.TrimSpace(tok.Email))
			if _, cfgErr := pgtx.Exec(ctx, "SELECT set_config('app.invited_key', $1, true)", invitedKey); cfgErr == nil {
				if bound, bErr := q.BindInvitedUser(ctx, db.BindInvitedUserParams{
					Lower:       strings.ToLower(strings.TrimSpace(tok.Email)),
					FirebaseUid: tok.UID,
				}); bErr == nil {
					u = bound
					err = nil
				}
			}
		}
		if err != nil {
			return err
		}
		active = u.IsActive
		var ackAt *time.Time
		if u.TrackingAcknowledgedAt.Valid {
			t := u.TrackingAcknowledgedAt.Time
			ackAt = &t
		}
		principal = Principal{
			UserID:                 u.ID,
			TenantID:               u.TenantID,
			Role:                   Role(u.Role),
			FirebaseUID:            u.FirebaseUid,
			Email:                  u.Email,
			FullName:               u.FullName,
			TrackingAcknowledgedAt: ackAt,
		}
		return nil
	})
	if err != nil {
		return Principal{}, false, err
	}
	if !active {
		return Principal{}, false, errUserInactive
	}

	// Load team IDs inside a tenant-scoped transaction so RLS holds on team_members.
	_ = tx.RunInTenantTx(ctx, l.pool, principal.TenantID, func(pgtx pgx.Tx) error {
		q := db.New(pgtx)
		teamIDs, err := q.ListUserTeamIDs(ctx, principal.UserID)
		if err == nil {
			principal.TeamIDs = teamIDs
		}
		return nil
	})
	return principal, true, nil
}

// RequestIDMiddleware ensures every request has a unique X-Request-ID.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if reqID == "" {
			reqID = httpx.NewRequestID()
		}
		w.Header().Set("X-Request-ID", reqID)
		next.ServeHTTP(w, r.WithContext(httpx.WithRequestID(r.Context(), reqID)))
	})
}

// SecurityHeadersMiddleware sets defensive HTTP security headers per security.md.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// LoggerMiddleware logs structured request metadata without PII or tokens.
func LoggerMiddleware(base *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			reqID := httpx.RequestIDFromContext(r.Context())
			reqLog := base.With("request_id", reqID, "method", r.Method, "path", r.URL.Path)
			ctx := logger.WithLogger(r.Context(), reqLog)

			next.ServeHTTP(sw, r.WithContext(ctx))

			fields := []any{"status", sw.status, "duration_ms", time.Since(start).Milliseconds()}
			if p, ok := PrincipalFromContext(r.Context()); ok {
				fields = append(fields, "tenant_id", p.TenantID.String(), "user_id", p.UserID.String())
			}
			reqLog.Info("http request", fields...)
		})
	}
}

// RecoverMiddleware catches panics and returns RFC 7807 500 without stack traces.
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.FromContext(r.Context()).Error("panic recovered", "panic", rec)
				httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "An unexpected error occurred.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// RateLimiter enforces per-key request limits using Redis with an in-memory fallback.
type RateLimiter struct {
	rdb    *redis.Client
	limit  int64
	window time.Duration
	mu     sync.Mutex
	counts map[string]*memBucket
}

type memBucket struct {
	count   int64
	resetAt time.Time
}

// NewRateLimiter creates a fixed-window rate limiter.
func NewRateLimiter(rdb *redis.Client, limit int64, window time.Duration) *RateLimiter {
	return &RateLimiter{
		rdb:    rdb,
		limit:  limit,
		window: window,
		counts: make(map[string]*memBucket),
	}
}

// Middleware applies rate limiting keyed by authenticated user or client IP.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := "rl:ip:" + httpx.HashIP(r, "rl")
		if p, ok := PrincipalFromContext(r.Context()); ok {
			key = "rl:user:" + p.TenantID.String() + ":" + p.UserID.String()
		}
		if !rl.allow(r.Context(), key) {
			httpx.WriteProblem(w, r, http.StatusTooManyRequests, "Too Many Requests", "Rate limit exceeded.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) allow(ctx context.Context, key string) bool {
	if rl.rdb != nil {
		cnt, err := rl.rdb.Incr(ctx, key).Result()
		if err == nil {
			if cnt == 1 {
				_ = rl.rdb.Expire(ctx, key, rl.window).Err()
			}
			return cnt <= rl.limit
		}
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.counts[key]
	if !ok || now.After(b.resetAt) {
		rl.counts[key] = &memBucket{count: 1, resetAt: now.Add(rl.window)}
		return true
	}
	b.count++
	return b.count <= rl.limit
}

// Middleware verifies the Firebase Bearer token and loads the DB user into context.
type Middleware struct {
	verifier TokenVerifier
	loader   UserLoader
	pool     *pgxpool.Pool
}

// NewMiddleware constructs the auth and tenant-transaction middleware chain.
func NewMiddleware(verifier TokenVerifier, loader UserLoader, pool *pgxpool.Pool) *Middleware {
	return &Middleware{verifier: verifier, loader: loader, pool: pool}
}

// Authenticate verifies the Bearer token and loads the DB user.
// When checkRevoked is true, Firebase revocation status is checked.
func (m *Middleware) Authenticate(checkRevoked bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tokenStr := bearerToken(r)
			if tokenStr == "" {
				httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing Bearer token.")
				return
			}

			var verified VerifiedToken
			var err error
			if checkRevoked {
				verified, err = m.verifier.VerifyIDTokenAndCheckRevoked(r.Context(), tokenStr)
			} else {
				verified, err = m.verifier.VerifyIDToken(r.Context(), tokenStr)
			}
			if err != nil {
				logger.FromContext(r.Context()).Warn("firebase token verification failed", "err", err)
				httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Invalid or expired token.")
				return
			}

			principal, active, err := m.loader.LoadByFirebaseUID(r.Context(), verified)
			if err != nil || !active {
				logger.FromContext(r.Context()).Warn("user lookup failed or inactive", "email_verified", verified.EmailVerified, "active", active, "err", err)
				detail := fmt.Sprintf("Email %s is not provisioned in PostgreSQL yet.", verified.Email)
				switch {
				case errors.Is(err, errUserInactive):
					detail = "Your LeadPulse user account has been deactivated by an administrator."
				case !verified.EmailVerified:
					detail = fmt.Sprintf("Please verify your email (%s) via the verification link in your inbox, then sign in again.", verified.Email)
				}
				httpx.WriteProblem(w, r, http.StatusForbidden, "Forbidden", detail)
				return
			}
			principal.MFASatisfied = verified.MFASatisfied
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), principal)))
		})
	}
}

// TenantTx begins a Postgres transaction with app.tenant_id set locally for RLS,
// commits on 2xx/3xx responses, and rolls back otherwise.
func (m *Middleware) TenantTx(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFromContext(r.Context())
		if !ok || p.TenantID == uuid.Nil {
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing tenant context.")
			return
		}
		pgtx, err := m.pool.Begin(r.Context())
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to start tenant transaction.")
			return
		}
		committed := false
		defer func() {
			if !committed {
				_ = pgtx.Rollback(r.Context())
			}
		}()

		if _, err := pgtx.Exec(r.Context(), "SELECT set_config('app.tenant_id', $1, true)", p.TenantID.String()); err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to set tenant isolation.")
			return
		}

		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		ctx := tx.WithTx(r.Context(), pgtx)
		next.ServeHTTP(sw, r.WithContext(ctx))

		if sw.status < 400 {
			if err := pgtx.Commit(r.Context()); err != nil {
				logger.FromContext(r.Context()).Error("commit tenant tx failed", "err", err)
				return
			}
			committed = true
		}
	})
}

// RequirePermission enforces RBAC permission at the HTTP route/handler boundary.
func RequirePermission(perm Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
				return
			}
			if !Allows(p.Role, perm) {
				httpx.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "Insufficient role permissions.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func bearerToken(r *http.Request) string {
	hdr := r.Header.Get("Authorization")
	if len(hdr) > 7 && strings.EqualFold(hdr[:7], "Bearer ") {
		return strings.TrimSpace(hdr[7:])
	}
	return ""
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
