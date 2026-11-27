package auth

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
)

// Handler serves /v1/auth/*, /v1/me*, and /v1/users endpoints.
type Handler struct {
	svc        *Service
	ipHashSalt string
}

// NewHandler creates an auth Handler.
func NewHandler(svc *Service, ipHashSalt string) *Handler {
	return &Handler{svc: svc, ipHashSalt: ipHashSalt}
}

// CreateSession handles POST /v1/auth/session.
func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	res, err := h.svc.CreateSession(r.Context(), p, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create session.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// GetMe handles GET /v1/me.
func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	prof, err := h.svc.GetMe(r.Context(), p)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load profile.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, prof)
}

// UpdateMe handles PATCH /v1/me.
func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		FullName string `json:"full_name"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid request body.")
		return
	}
	req.FullName = strings.TrimSpace(req.FullName)
	if len(req.FullName) == 0 || len(req.FullName) > 120 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "full_name must be between 1 and 120 characters.")
		return
	}
	prof, err := h.svc.UpdateProfile(r.Context(), p, req.FullName)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to update profile.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, prof)
}

// AcknowledgeTracking handles POST /v1/me/acknowledge-tracking.
func (h *Handler) AcknowledgeTracking(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	prof, err := h.svc.AcknowledgeTracking(r.Context(), p, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to acknowledge tracking notice.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, prof)
}

// ListUsers handles GET /v1/users.
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListUsers(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to list users.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// InviteUser handles POST /v1/users.
func (h *Handler) InviteUser(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		Email    string `json:"email"`
		FullName string `json:"full_name"`
		Role     Role   `json:"role"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid invite payload.")
		return
	}
	created, err := h.svc.InviteUser(r.Context(), p, req.Email, req.FullName, req.Role, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// UpdateUserAdmin handles PATCH /v1/users/{id}.
func (h *Handler) UpdateUserAdmin(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid user id.")
		return
	}
	var req struct {
		Role     Role `json:"role"`
		IsActive bool `json:"is_active"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid update payload.")
		return
	}
	updated, err := h.svc.UpdateUserAdmin(r.Context(), p, targetID, req.Role, req.IsActive, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

// ListTeams handles GET /v1/teams.
func (h *Handler) ListTeams(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListTeams(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load teams.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CreateTeam handles POST /v1/teams.
func (h *Handler) CreateTeam(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		Name      string     `json:"name"`
		ManagerID *uuid.UUID `json:"manager_id,omitempty"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "name is required.")
		return
	}
	team, err := h.svc.CreateTeam(r.Context(), p, req.Name, req.ManagerID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create team.")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, team)
}

// AddTeamMember handles POST /v1/teams/{id}/members.
func (h *Handler) AddTeamMember(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	teamID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid team id.")
		return
	}
	var req struct {
		UserID uuid.UUID `json:"user_id"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || req.UserID == uuid.Nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "user_id is required.")
		return
	}
	if err := h.svc.AddTeamMember(r.Context(), p.TenantID, teamID, req.UserID); err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to add team member.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GetTenantSettings handles GET /v1/tenant/settings.
func (h *Handler) GetTenantSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	cfg, err := h.svc.GetTenantSettings(r.Context(), p.TenantID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load tenant settings.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cfg)
}

// UpdateTenantSettings handles PATCH /v1/tenant/settings.
func (h *Handler) UpdateTenantSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req TenantSettings
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid settings payload.")
		return
	}
	updated, err := h.svc.UpdateTenantSettings(r.Context(), p, req, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to save tenant settings.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}
