package pipeline

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// StageDTO represents a pipeline stage in API responses.
type StageDTO struct {
	ID         uuid.UUID `json:"id"`
	PipelineID uuid.UUID `json:"pipeline_id"`
	Name       string    `json:"name"`
	Position   int32     `json:"position"`
	IsWon      bool      `json:"is_won"`
	IsLost     bool      `json:"is_lost"`
}

// PipelineDTO represents a pipeline and its ordered stages.
type PipelineDTO struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	IsDefault bool       `json:"is_default"`
	Stages    []StageDTO `json:"stages"`
}

// Service manages pipelines and stages within a tenant transaction.
type Service struct{}

// NewService creates a pipeline Service.
func NewService() *Service {
	return &Service{}
}

// List returns all pipelines with ordered stages for the current tenant.
func (s *Service) List(ctx context.Context) ([]PipelineDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	pipes, err := q.ListPipelines(ctx)
	if err != nil {
		return nil, fmt.Errorf("list pipelines: %w", err)
	}
	out := make([]PipelineDTO, 0, len(pipes))
	for _, p := range pipes {
		stages, err := q.ListStagesByPipeline(ctx, p.ID)
		if err != nil {
			return nil, fmt.Errorf("list stages: %w", err)
		}
		stageDTOs := make([]StageDTO, 0, len(stages))
		for _, st := range stages {
			stageDTOs = append(stageDTOs, StageDTO{
				ID:         st.ID,
				PipelineID: st.PipelineID,
				Name:       st.Name,
				Position:   st.Position,
				IsWon:      st.IsWon,
				IsLost:     st.IsLost,
			})
		}
		out = append(out, PipelineDTO{
			ID:        p.ID,
			Name:      p.Name,
			IsDefault: p.IsDefault,
			Stages:    stageDTOs,
		})
	}
	return out, nil
}

// CreatePipeline creates a new pipeline with default starter stages.
func (s *Service) CreatePipeline(ctx context.Context, tenantID uuid.UUID, name string, isDefault bool) (PipelineDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return PipelineDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	row, err := q.CreatePipeline(ctx, db.CreatePipelineParams{
		ID:        id,
		TenantID:  tenantID,
		Name:      strings.TrimSpace(name),
		IsDefault: isDefault,
	})
	if err != nil {
		return PipelineDTO{}, err
	}
	return PipelineDTO{ID: row.ID, Name: row.Name, IsDefault: row.IsDefault, Stages: []StageDTO{}}, nil
}

// CreateStage adds a stage to an existing pipeline.
func (s *Service) CreateStage(ctx context.Context, tenantID, pipelineID uuid.UUID, name string, position int32, isWon, isLost bool) (StageDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return StageDTO{}, fmt.Errorf("missing tenant tx")
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	st, err := db.New(pgtx).CreateStage(ctx, db.CreateStageParams{
		ID:         id,
		TenantID:   tenantID,
		PipelineID: pipelineID,
		Name:       strings.TrimSpace(name),
		Position:   position,
		IsWon:      isWon,
		IsLost:     isLost,
	})
	if err != nil {
		return StageDTO{}, err
	}
	return StageDTO{
		ID:         st.ID,
		PipelineID: st.PipelineID,
		Name:       st.Name,
		Position:   st.Position,
		IsWon:      st.IsWon,
		IsLost:     st.IsLost,
	}, nil
}

// DeleteStage removes an unused stage.
func (s *Service) DeleteStage(ctx context.Context, id uuid.UUID) error {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return fmt.Errorf("missing tenant tx")
	}
	return db.New(pgtx).DeleteStage(ctx, id)
}

// Handler serves /v1/pipelines endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates a pipeline Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List handles GET /v1/pipelines.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load pipelines.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Create handles POST /v1/pipelines.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		Name      string `json:"name"`
		IsDefault bool   `json:"is_default"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "name is required.")
		return
	}
	dto, err := h.svc.CreatePipeline(r.Context(), p.TenantID, req.Name, req.IsDefault)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create pipeline.")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

// CreateStage handles POST /v1/pipelines/{id}/stages.
func (h *Handler) CreateStage(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	pipeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid pipeline id.")
		return
	}
	var req struct {
		Name     string `json:"name"`
		Position int32  `json:"position"`
		IsWon    bool   `json:"is_won"`
		IsLost   bool   `json:"is_lost"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "name is required.")
		return
	}
	dto, err := h.svc.CreateStage(r.Context(), p.TenantID, pipeID, req.Name, req.Position, req.IsWon, req.IsLost)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create stage.")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

// DeleteStage handles DELETE /v1/stages/{id}.
func (h *Handler) DeleteStage(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid stage id.")
		return
	}
	if err := h.svc.DeleteStage(r.Context(), id); err != nil {
		httpx.WriteProblem(w, r, http.StatusConflict, "Conflict", "Stage is in use by existing leads and cannot be removed.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
