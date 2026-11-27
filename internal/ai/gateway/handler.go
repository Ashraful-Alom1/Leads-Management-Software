package gateway

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
)

// Handler serves /v1/ai/* endpoints through Gateway only.
type Handler struct {
	gw Gateway
}

// NewHandler creates an AI Handler.
func NewHandler(gw Gateway) *Handler {
	return &Handler{gw: gw}
}

// ScoreLead handles POST /v1/ai/score/{leadId}.
func (h *Handler) ScoreLead(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	leadID, err := uuid.Parse(chi.URLParam(r, "leadId"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid leadId.")
		return
	}
	res, err := h.gw.ScoreLead(r.Context(), p, leadID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found or scoring failed.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// SummarizeLead handles POST /v1/ai/summary/{leadId}.
func (h *Handler) SummarizeLead(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	leadID, err := uuid.Parse(chi.URLParam(r, "leadId"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid leadId.")
		return
	}
	res, err := h.gw.Summarize(r.Context(), p, leadID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found or summary failed.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// DraftEmail handles POST /v1/ai/draft-email.
func (h *Handler) DraftEmail(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req DraftInput
	if err := httpx.DecodeJSON(w, r, &req); err != nil || req.LeadID == uuid.Nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Valid lead_id, intent, and tone are required.")
		return
	}
	res, err := h.gw.DraftEmail(r.Context(), p, req)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found or drafting failed.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// RecommendAction handles POST /v1/ai/next-action/{leadId}.
func (h *Handler) RecommendAction(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	leadID, err := uuid.Parse(chi.URLParam(r, "leadId"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid leadId.")
		return
	}
	res, err := h.gw.RecommendAction(r.Context(), p, leadID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found or recommendation failed.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// SubmitFeedback handles POST /v1/ai/suggestions/{id}/feedback.
func (h *Handler) SubmitFeedback(w http.ResponseWriter, r *http.Request) {
	decisionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid decision id.")
		return
	}
	var req struct {
		Action string `json:"action"`
		Rating *int   `json:"rating,omitempty"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid feedback body.")
		return
	}
	switch req.Action {
	case "accepted", "edited", "dismissed":
	default:
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "action must be accepted, edited, or dismissed.")
		return
	}
	if err := h.gw.RecordFeedback(r.Context(), decisionID, req.Action); err != nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "AI decision not found.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"decision_id": decisionID,
		"response":    req.Action,
	})
}
