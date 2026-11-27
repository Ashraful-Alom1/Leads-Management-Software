package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// Entry represents a sensitivity-audited action inside a tenant.
type Entry struct {
	ID         uuid.UUID  `json:"id"`
	ActorID    *uuid.UUID `json:"actor_id,omitempty"`
	Action     string     `json:"action"`
	EntityType string     `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id,omitempty"`
	At         time.Time  `json:"at"`
}

// Service writes and reads immutable tenant audit logs.
type Service struct{}

// NewService creates an audit Service.
func NewService() *Service {
	return &Service{}
}

// Log records an audit entry in the current tenant transaction.
func (s *Service) Log(ctx context.Context, tenantID uuid.UUID, actorID *uuid.UUID, action, entityType string, entityID *uuid.UUID, ipHash string, details map[string]any) error {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return fmt.Errorf("audit log requires tenant transaction")
	}
	q := db.New(pgtx)

	rawDetails, err := json.Marshal(details)
	if err != nil {
		rawDetails = []byte("{}")
	}

	var actorPG pgtype.UUID
	if actorID != nil {
		actorPG = pgtype.UUID{Bytes: *actorID, Valid: true}
	}
	var entityPG pgtype.UUID
	if entityID != nil {
		entityPG = pgtype.UUID{Bytes: *entityID, Valid: true}
	}

	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}

	return q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		ID:         id,
		TenantID:   tenantID,
		ActorID:    actorPG,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityPG,
		IpHash:     ipHash,
		Details:    rawDetails,
	})
}

// List returns recent audit log entries for the tenant.
func (s *Service) List(ctx context.Context, limit int32) ([]Entry, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("audit list requires tenant transaction")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := db.New(pgtx)
	rows, err := q.ListAuditLogs(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		var actorID *uuid.UUID
		if r.ActorID.Valid {
			v := uuid.UUID(r.ActorID.Bytes)
			actorID = &v
		}
		var entityID *uuid.UUID
		if r.EntityID.Valid {
			v := uuid.UUID(r.EntityID.Bytes)
			entityID = &v
		}
		out = append(out, Entry{
			ID:         r.ID,
			ActorID:    actorID,
			Action:     r.Action,
			EntityType: r.EntityType,
			EntityID:   entityID,
			At:         r.At,
		})
	}
	return out, nil
}

// Handler serves /v1/audit endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates an audit Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List handles GET /v1/audit.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context(), 100)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load audit logs.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}
