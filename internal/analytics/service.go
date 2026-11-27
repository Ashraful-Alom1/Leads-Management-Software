package analytics

import (
	"context"
	"fmt"
	"net/http"
	"sort"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// FunnelStage summarizes lead count per pipeline stage.
type FunnelStage struct {
	StageID   uuid.UUID `json:"stage_id"`
	StageName string    `json:"stage_name"`
	Position  int32     `json:"position"`
	IsWon     bool      `json:"is_won"`
	IsLost    bool      `json:"is_lost"`
	LeadCount int64     `json:"lead_count"`
}

// SpeedToLeadStats summarizes first-response latency and SLA compliance.
type SpeedToLeadStats struct {
	SampleSize        int     `json:"sample_size"`
	RespondedCount    int     `json:"responded_count"`
	MedianResponseMin float64 `json:"median_response_min"`
	AvgResponseMin    float64 `json:"avg_response_min"`
	SLACompliancePct  float64 `json:"sla_compliance_pct"`
}

// Service computes funnel, speed-to-lead, lead engagement, and audited rep activity.
type Service struct {
	audit *audit.Service
}

// NewService creates an analytics Service.
func NewService(auditSvc *audit.Service) *Service {
	return &Service{audit: auditSvc}
}

// Funnel returns pipeline stage counts for the tenant.
func (s *Service) Funnel(ctx context.Context) ([]FunnelStage, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).GetFunnelCounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("funnel counts: %w", err)
	}
	out := make([]FunnelStage, 0, len(rows))
	for _, r := range rows {
		out = append(out, FunnelStage{
			StageID:   r.StageID,
			StageName: r.StageName,
			Position:  r.Position,
			IsWon:     r.IsWon,
			IsLost:    r.IsLost,
			LeadCount: r.LeadCount,
		})
	}
	return out, nil
}

// SpeedToLead calculates median/average response minutes and SLA compliance.
func (s *Service) SpeedToLead(ctx context.Context) (SpeedToLeadStats, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return SpeedToLeadStats{}, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).GetSpeedToLeadRows(ctx)
	if err != nil {
		return SpeedToLeadStats{}, fmt.Errorf("speed to lead rows: %w", err)
	}

	var durations []float64
	var sum float64
	slaMet := 0
	for _, r := range rows {
		if !r.FirstResponseAt.Valid {
			continue
		}
		mins := r.FirstResponseAt.Time.Sub(r.CreatedAt).Minutes()
		if mins < 0 {
			mins = 0
		}
		durations = append(durations, mins)
		sum += mins
		if !r.SlaDueAt.Valid || !r.FirstResponseAt.Time.After(r.SlaDueAt.Time) {
			slaMet++
		}
	}

	stats := SpeedToLeadStats{
		SampleSize:     len(rows),
		RespondedCount: len(durations),
	}
	if len(durations) > 0 {
		sort.Float64s(durations)
		mid := len(durations) / 2
		if len(durations)%2 == 0 {
			stats.MedianResponseMin = (durations[mid-1] + durations[mid]) / 2
		} else {
			stats.MedianResponseMin = durations[mid]
		}
		stats.AvgResponseMin = sum / float64(len(durations))
		stats.SLACompliancePct = float64(slaMet) * 100 / float64(len(durations))
	}
	return stats, nil
}

// RepActivity returns daily active/idle metrics for targetUserID, enforcing RBAC scoping
// and writing an immutable audit log entry on every view per PRD §7 & App Flow §6.
func (s *Service) RepActivity(ctx context.Context, p auth.Principal, targetUserID uuid.UUID, ipHash string) ([]db.RepActivityDaily, bool, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, false, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	allowed := false
	switch p.Role {
	case auth.RoleAdmin:
		allowed = true
	case auth.RoleRep, auth.RoleExec:
		allowed = targetUserID == p.UserID
	case auth.RoleManager:
		if targetUserID == p.UserID {
			allowed = true
		} else if members, err := q.ListTeamMemberIDs(ctx, p.UserID); err == nil {
			for _, m := range members {
				if m == targetUserID {
					allowed = true
					break
				}
			}
			// Allow manager to inspect reps in tenant when teams aren't partitioned yet.
			if !allowed && len(members) == 0 {
				allowed = true
			}
		}
	}
	if !allowed {
		return nil, false, nil
	}

	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "tracking.rep_activity_viewed", "user", &targetUserID, ipHash, map[string]any{
		"viewer_role": string(p.Role),
	})

	rows, err := q.GetRepActivityDaily(ctx, targetUserID)
	if err != nil {
		return nil, true, fmt.Errorf("get rep activity: %w", err)
	}
	if rows == nil {
		rows = []db.RepActivityDaily{}
	}
	return rows, true, nil
}

// LeadEngagement returns daily engagement metrics for a lead.
func (s *Service) LeadEngagement(ctx context.Context, leadID uuid.UUID) ([]db.LeadEngagementDaily, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).GetLeadEngagement(ctx, leadID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []db.LeadEngagementDaily{}
	}
	return rows, nil
}

// StuckLeads returns open leads awaiting first response for coaching and SLA triage.
func (s *Service) StuckLeads(ctx context.Context) ([]db.ListStuckLeadsRow, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).ListStuckLeads(ctx)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []db.ListStuckLeadsRow{}
	}
	return rows, nil
}

// RepSummary returns 7-day rep activity rollups (audited for manager/admin access).
func (s *Service) RepSummary(ctx context.Context, p auth.Principal, ipHash string) ([]db.ListRepActivitySummaryRow, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "tracking.rep_summary_viewed", "tenant", &p.TenantID, ipHash, map[string]any{
		"viewer_role": string(p.Role),
	})
	rows, err := db.New(pgtx).ListRepActivitySummary(ctx)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []db.ListRepActivitySummaryRow{}
	}
	return rows, nil
}

// Handler serves /v1/analytics/* and /v1/leads/{id}/engagement.
type Handler struct {
	svc        *Service
	ipHashSalt string
}

// NewHandler creates an analytics Handler.
func NewHandler(svc *Service, ipHashSalt string) *Handler {
	return &Handler{svc: svc, ipHashSalt: ipHashSalt}
}

// Funnel handles GET /v1/analytics/funnel.
func (h *Handler) Funnel(w http.ResponseWriter, r *http.Request) {
	stages, err := h.svc.Funnel(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to compute funnel.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"stages": stages})
}

// SpeedToLead handles GET /v1/analytics/speed-to-lead.
func (h *Handler) SpeedToLead(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.SpeedToLead(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to compute speed-to-lead.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, stats)
}

// RepActivity handles GET /v1/analytics/reps/{id}/activity.
func (h *Handler) RepActivity(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid rep id.")
		return
	}
	rows, allowed, err := h.svc.RepActivity(r.Context(), p, targetID, httpx.HashIP(r, h.ipHashSalt))
	if !allowed {
		httpx.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "Not permitted to view this rep's tracking data.")
		return
	}
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load rep activity.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": rows, "audited": true})
}

// LeadEngagement handles GET /v1/leads/{id}/engagement.
func (h *Handler) LeadEngagement(w http.ResponseWriter, r *http.Request) {
	leadID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid lead id.")
		return
	}
	items, err := h.svc.LeadEngagement(r.Context(), leadID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load lead engagement.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// StuckLeads handles GET /v1/analytics/stuck-leads.
func (h *Handler) StuckLeads(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.StuckLeads(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load stuck leads.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// RepSummary handles GET /v1/analytics/rep-summary.
func (h *Handler) RepSummary(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	items, err := h.svc.RepSummary(r.Context(), p, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load rep summary.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "audited": true})
}
