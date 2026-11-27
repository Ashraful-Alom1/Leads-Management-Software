package tracking

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// 1x1 transparent GIF returned by GET /v1/t/o/{token}.gif.
var transparentGIF = func() []byte {
	b, _ := base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
	return b
}()

// PixelHandler serves public email open pixels and click redirects.
type PixelHandler struct {
	pool *pgxpool.Pool
}

// NewPixelHandler creates a PixelHandler.
func NewPixelHandler(pool *pgxpool.Pool) *PixelHandler {
	return &PixelHandler{pool: pool}
}

// OpenPixel handles GET /v1/t/o/{token}.gif.
func (h *PixelHandler) OpenPixel(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSuffix(chi.URLParam(r, "token"), ".gif")
	if token != "" {
		h.recordTokenHit(r, token, "open")
	}
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(transparentGIF)
}

// ClickRedirect handles GET /v1/t/c/{token}.
func (h *PixelHandler) ClickRedirect(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	target := h.recordTokenHit(r, token, "click")
	if target == "" {
		httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Tracking link not found.")
		return
	}
	parsed, err := url.Parse(target)
	if err != nil || !parsed.IsAbs() || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid redirect target.")
		return
	}
	w.Header().Set("Location", parsed.Scheme+"://"+parsed.Host+parsed.RequestURI())
	w.WriteHeader(http.StatusFound)
}

func (h *PixelHandler) recordTokenHit(r *http.Request, token, kind string) string {
	ctx := r.Context()
	pgtx, err := h.pool.Begin(ctx)
	if err != nil {
		return ""
	}
	defer func() { _ = pgtx.Rollback(ctx) }()

	if _, err := pgtx.Exec(ctx, "SELECT set_config('app.tracking_token', $1, true)", token); err != nil {
		return ""
	}
	q := db.New(pgtx)
	tok, err := q.GetTrackingToken(ctx, token)
	if err != nil {
		return ""
	}
	if _, err := pgtx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tok.TenantID.String()); err != nil {
		return ""
	}

	now := time.Now().UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var opens, clicks int32
	if kind == "open" {
		opens = 1
	} else {
		clicks = 1
	}
	_ = q.UpsertLeadEngagementDaily(ctx, db.UpsertLeadEngagementDailyParams{
		TenantID:   tok.TenantID,
		LeadID:     tok.LeadID,
		Day:        pgtype.Date{Time: day, Valid: true},
		EmailOpens: opens,
		LinkClicks: clicks,
	})
	_ = pgtx.Commit(ctx)
	return tok.TargetUrl
}

// PrivacyHandler serves /v1/privacy/* endpoints per App Flow.md §8 & PRD §7.
type PrivacyHandler struct {
	audit      *audit.Service
	ipHashSalt string
}

// NewPrivacyHandler creates a PrivacyHandler.
func NewPrivacyHandler(auditSvc *audit.Service, ipHashSalt string) *PrivacyHandler {
	return &PrivacyHandler{audit: auditSvc, ipHashSalt: ipHashSalt}
}

// MyTrackingData handles GET /v1/privacy/my-tracking-data.
func (h *PrivacyHandler) MyTrackingData(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	q := db.New(pgtx)
	daily, err := q.GetRepActivityDaily(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load activity summary.")
		return
	}
	if daily == nil {
		daily = []db.RepActivityDaily{}
	}
	recent, err := q.ListMyRecentEvents(r.Context(), pgtype.UUID{Bytes: p.UserID, Valid: true})
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load recent events.")
		return
	}
	if recent == nil {
		recent = []db.ListMyRecentEventsRow{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id":               p.UserID,
		"tracking_acknowledged": p.TrackingAcknowledgedAt != nil,
		"retention": map[string]string{
			"raw_events": "13 months",
			"aggregates": "36 months",
			"audit_logs": "7 years",
		},
		"never_recorded": []string{"keystrokes", "screenshots", "webcam_or_mic", "off_app_activity"},
		"daily_summary":  daily,
		"recent_events":  recent,
	})
}

// EraseLead handles POST /v1/privacy/leads/{id}/erase per App Flow.md §8.
func (h *PrivacyHandler) EraseLead(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	leadID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid lead id.")
		return
	}
	var req struct {
		LegalHold bool `json:"legal_hold"`
	}
	if r.ContentLength > 0 {
		_ = httpx.DecodeJSON(w, r, &req)
	}

	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	q := db.New(pgtx)
	if _, err := q.GetLead(r.Context(), leadID); err != nil {
		if err == pgx.ErrNoRows {
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to check lead.")
		return
	}

	status := "completed"
	if req.LegalHold {
		status = "restricted_legal_hold"
	} else {
		if err := q.AnonymizeLeadForErasure(r.Context(), leadID); err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to anonymize lead.")
			return
		}
		_ = q.DeleteEventsForLead(r.Context(), pgtype.UUID{Bytes: leadID, Valid: true})
		_ = q.DeleteLeadEngagement(r.Context(), leadID)
		_ = q.PseudonymizeAIDecisionsForLead(r.Context(), pgtype.UUID{Bytes: leadID, Valid: true})
	}

	reqID, _ := uuid.NewV7()
	if reqID == uuid.Nil {
		reqID = uuid.New()
	}
	pr, err := q.CreatePrivacyRequest(r.Context(), db.CreatePrivacyRequestParams{
		ID:          reqID,
		TenantID:    p.TenantID,
		LeadID:      pgtype.UUID{Bytes: leadID, Valid: true},
		RequestType: "erasure",
		Status:      status,
		LegalHold:   req.LegalHold,
		RequestedBy: pgtype.UUID{Bytes: p.UserID, Valid: true},
		CompletedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to record privacy request.")
		return
	}
	_ = h.audit.Log(r.Context(), p.TenantID, &p.UserID, "privacy.lead_erased", "lead", &leadID, httpx.HashIP(r, h.ipHashSalt), map[string]any{
		"legal_hold": req.LegalHold,
		"status":     status,
	})
	httpx.WriteJSON(w, http.StatusOK, pr)
}

// CreateTrackingLink issues an open/click token for outbound emails.
func CreateTrackingTokenValue() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
