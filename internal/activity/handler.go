package activity

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/lead"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
)

// Handler serves /v1/activities, /v1/tasks, and /v1/leads/{id}/timeline.
type Handler struct {
	svc *Service
}

// NewHandler creates an activity Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// CreateActivity handles POST /v1/activities.
func (h *Handler) CreateActivity(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req CreateActivityInput
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid activity payload.")
		return
	}
	dto, err := h.svc.CreateActivity(r.Context(), p, req)
	if err != nil {
		switch {
		case errors.Is(err, lead.ErrNotFound):
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
		case errors.Is(err, lead.ErrBadInput):
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		default:
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create activity.")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

// GetTimeline handles GET /v1/leads/{id}/timeline.
func (h *Handler) GetTimeline(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid lead ID.")
		return
	}
	acts, tasks, err := h.svc.GetTimeline(r.Context(), p, id)
	if err != nil {
		if errors.Is(err, lead.ErrNotFound) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load timeline.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"activities": acts,
		"tasks":      tasks,
	})
}

// ListTasks handles GET /v1/tasks.
func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	onlyOpen := r.URL.Query().Get("only_open") != "false"
	var leadID *uuid.UUID
	if v := r.URL.Query().Get("lead_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid lead_id.")
			return
		}
		leadID = &id
	}
	items, err := h.svc.ListTasks(r.Context(), p, leadID, onlyOpen)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to list tasks.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CreateTask handles POST /v1/tasks.
func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req CreateTaskInput
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid task payload.")
		return
	}
	dto, err := h.svc.CreateTask(r.Context(), p, req)
	if err != nil {
		switch {
		case errors.Is(err, lead.ErrNotFound):
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
		case errors.Is(err, lead.ErrBadInput):
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		default:
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create task.")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

// CompleteTask handles PATCH /v1/tasks/{id}.
func (h *Handler) CompleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid task ID.")
		return
	}
	dto, err := h.svc.CompleteTask(r.Context(), id)
	if err != nil {
		if errors.Is(err, lead.ErrNotFound) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Task not found.")
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to update task.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

// ListInbox handles GET /v1/inbox.
func (h *Handler) ListInbox(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	items, err := h.svc.ListInbox(r.Context(), p)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load inbox.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
