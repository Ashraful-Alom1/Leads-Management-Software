package lead

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/logger"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// Handler exposes HTTP endpoints for /v1/leads.
type Handler struct {
	svc        *Service
	ipHashSalt string
}

// NewHandler creates a lead Handler.
func NewHandler(svc *Service, ipHashSalt string) *Handler {
	return &Handler{svc: svc, ipHashSalt: ipHashSalt}
}

// List handles GET /v1/leads.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}

	q := r.URL.Query()
	var filter ListFilter
	if v := q.Get("stage"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid stage UUID.")
			return
		}
		filter.StageID = &id
	}
	if v := q.Get("owner"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid owner UUID.")
			return
		}
		filter.OwnerID = &id
	}
	if v := q.Get("score_gt"); v != "" {
		score, err := strconv.ParseFloat(v, 64)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid score_gt number.")
			return
		}
		filter.ScoreGt = &score
	}
	if v := q.Get("limit"); v != "" {
		lim, err := strconv.ParseInt(v, 10, 32)
		if err == nil && lim > 0 {
			filter.Limit = int32(lim)
		}
	}
	filter.Search = q.Get("search")
	filter.Cursor = q.Get("cursor")

	res, err := h.svc.List(r.Context(), p, filter)
	if err != nil {
		if errors.Is(err, ErrBadInput) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
			return
		}
		logger.FromContext(r.Context()).Error("list leads failed", "err", err)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to list leads.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// Create handles POST /v1/leads.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req CreateInput
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid lead payload.")
		return
	}
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	created, err := h.svc.Create(r.Context(), p, req, idemKey, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		if errors.Is(err, ErrBadInput) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create lead.")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// Import handles POST /v1/leads/import.
func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		AssignStrategy string        `json:"assign_strategy"`
		Leads          []CreateInput `json:"leads"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid import payload.")
		return
	}
	if req.AssignStrategy == "" {
		req.AssignStrategy = "round_robin"
	}
	items, dupCount, err := h.svc.Import(r.Context(), p, req.Leads, req.AssignStrategy, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		if errors.Is(err, ErrBadInput) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to import leads.")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"created_count":      len(items),
		"duplicate_warnings": dupCount,
		"items":              items,
	})
}

// Get handles GET /v1/leads/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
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
	dto, err := h.svc.Get(r.Context(), p, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to fetch lead.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

// Update handles PATCH /v1/leads/{id} with optimistic locking via version or If-Match.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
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
	var req UpdateInput
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid update payload.")
		return
	}
	if req.Version == 0 {
		if ifMatch := strings.Trim(r.Header.Get("If-Match"), `"`); ifMatch != "" {
			if v, pErr := strconv.ParseInt(ifMatch, 10, 32); pErr == nil && v > 0 {
				req.Version = int32(v)
			}
		}
	}
	updated, err := h.svc.Update(r.Context(), p, id, req, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
		case errors.Is(err, ErrConflict):
			httpx.WriteProblem(w, r, http.StatusConflict, "Conflict", "Lead was modified concurrently; refresh and retry.")
		case errors.Is(err, ErrBadInput):
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		default:
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to update lead.")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

// Assign handles POST /v1/leads/{id}/assign.
func (h *Handler) Assign(w http.ResponseWriter, r *http.Request) {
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
	var req struct {
		Strategy string     `json:"strategy"`
		OwnerID  *uuid.UUID `json:"owner_id,omitempty"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid assignment payload.")
		return
	}
	updated, err := h.svc.Assign(r.Context(), p, id, req.Strategy, req.OwnerID, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
		case errors.Is(err, ErrBadInput):
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		default:
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to assign lead.")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

// Delete handles DELETE /v1/leads/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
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
	if err := h.svc.Delete(r.Context(), p, id, httpx.HashIP(r, h.ipHashSalt)); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to delete lead.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// BulkAction handles POST /v1/leads/bulk.
func (h *Handler) BulkAction(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		IDs     []uuid.UUID `json:"ids"`
		Action  string      `json:"action"`
		StageID *uuid.UUID  `json:"stage_id,omitempty"`
		OwnerID *uuid.UUID  `json:"owner_id,omitempty"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid bulk action payload.")
		return
	}
	count, err := h.svc.BulkAction(r.Context(), p, req.IDs, req.Action, req.StageID, req.OwnerID, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		if errors.Is(err, ErrBadInput) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Bulk action failed.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"affected": count})
}

// FindDuplicates handles GET /v1/leads/{id}/duplicates.
func (h *Handler) FindDuplicates(w http.ResponseWriter, r *http.Request) {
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
	items, err := h.svc.FindDuplicates(r.Context(), p, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to find duplicates.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Merge handles POST /v1/leads/{id}/merge.
func (h *Handler) Merge(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid target lead ID.")
		return
	}
	var req struct {
		SourceLeadID uuid.UUID `json:"source_lead_id"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || req.SourceLeadID == uuid.Nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "source_lead_id is required.")
		return
	}
	merged, err := h.svc.Merge(r.Context(), p, targetID, req.SourceLeadID, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Lead not found.")
		case errors.Is(err, ErrBadInput):
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		default:
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to merge leads.")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, merged)
}

// CaptureForm handles unauthenticated public lead capture via an API key (POST /v1/capture/forms/{key}).
func (h *Handler) CaptureForm(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawKey := strings.TrimSpace(chi.URLParam(r, "key"))
		if rawKey == "" {
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing capture key.")
			return
		}
		var req struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Email     string `json:"email"`
			Phone     string `json:"phone"`
			Company   string `json:"company"`
			Campaign  string `json:"campaign"`
			Source    string `json:"source"`
		}
		if err := httpx.DecodeJSON(w, r, &req); err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid form payload.")
			return
		}

		sum := sha256.Sum256([]byte(rawKey))
		keyHash := hex.EncodeToString(sum[:])

		lookupTx, err := pool.Begin(r.Context())
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to verify capture key.")
			return
		}
		defer func() { _ = lookupTx.Rollback(r.Context()) }()
		if _, err := lookupTx.Exec(r.Context(), "SELECT set_config('app.api_key_hash', $1, true)", keyHash); err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to scope capture key.")
			return
		}
		keyRow, err := db.New(lookupTx).LookupAPIKeyByHash(r.Context(), keyHash)
		if err != nil || keyRow.RevokedAt.Valid {
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Invalid or revoked capture key.")
			return
		}
		_ = lookupTx.Commit(r.Context())

		var created LeadDTO
		if err := tx.RunInTenantTx(r.Context(), pool, keyRow.TenantID, func(pgtx pgx.Tx) error {
			tctx := tx.WithTx(r.Context(), pgtx)
			q := db.New(pgtx)
			var actorID uuid.UUID
			if users, uErr := q.ListUsers(tctx); uErr == nil {
				for _, u := range users {
					if u.IsActive {
						actorID = u.ID
						break
					}
				}
			}
			p := auth.Principal{
				TenantID: keyRow.TenantID,
				UserID:   actorID,
				Role:     auth.RoleAdmin,
			}
			source := strings.TrimSpace(req.Source)
			if source == "" {
				source = "web_form"
			}
			dto, cErr := h.svc.Create(tctx, p, CreateInput{
				FirstName:      req.FirstName,
				LastName:       req.LastName,
				Email:          req.Email,
				Phone:          req.Phone,
				Company:        req.Company,
				Source:         source,
				Campaign:       req.Campaign,
				AssignStrategy: "round_robin",
			}, r.Header.Get("Idempotency-Key"), httpx.HashIP(r, h.ipHashSalt))
			if cErr != nil {
				return cErr
			}
			created = dto
			return nil
		}); err != nil {
			if errors.Is(err, ErrBadInput) {
				httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
				return
			}
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to capture lead.")
			return
		}

		httpx.WriteJSON(w, http.StatusCreated, created)
	}
}
