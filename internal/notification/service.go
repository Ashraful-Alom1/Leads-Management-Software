package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// Item represents an in-app notification.
type Item struct {
	ID         uuid.UUID  `json:"id"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	EntityType string     `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id,omitempty"`
	ReadAt     *time.Time `json:"read_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Service manages notifications and lightweight in-memory SSE fan-out.
type Service struct {
	mu   sync.RWMutex
	subs map[uuid.UUID]map[chan Item]struct{}
}

// NewService creates a notification Service.
func NewService() *Service {
	return &Service{
		subs: make(map[uuid.UUID]map[chan Item]struct{}),
	}
}

// Notify persists a notification inside the active tenant tx and pushes it to SSE listeners.
func (s *Service) Notify(ctx context.Context, tenantID, userID uuid.UUID, title, body, entityType string, entityID *uuid.UUID) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	var entPG pgtype.UUID
	if entityID != nil {
		entPG = pgtype.UUID{Bytes: *entityID, Valid: true}
	}
	row, err := db.New(pgtx).CreateNotification(ctx, db.CreateNotificationParams{
		ID:         id,
		TenantID:   tenantID,
		UserID:     userID,
		Title:      title,
		Body:       body,
		EntityType: entityType,
		EntityID:   entPG,
	})
	if err != nil {
		return
	}
	item := toItem(row)

	s.mu.RLock()
	chans := s.subs[userID]
	for ch := range chans {
		select {
		case ch <- item:
		default:
		}
	}
	s.mu.RUnlock()
}

// List returns recent notifications for the current user.
func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Item, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).ListNotifications(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		out = append(out, toItem(r))
	}
	return out, nil
}

// MarkRead marks a notification as read.
func (s *Service) MarkRead(ctx context.Context, id uuid.UUID) error {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return fmt.Errorf("missing tenant tx")
	}
	return db.New(pgtx).MarkNotificationRead(ctx, id)
}

func (s *Service) subscribe(userID uuid.UUID) (chan Item, func()) {
	ch := make(chan Item, 16)
	s.mu.Lock()
	if s.subs[userID] == nil {
		s.subs[userID] = make(map[chan Item]struct{})
	}
	s.subs[userID][ch] = struct{}{}
	s.mu.Unlock()

	return ch, func() {
		s.mu.Lock()
		delete(s.subs[userID], ch)
		if len(s.subs[userID]) == 0 {
			delete(s.subs, userID)
		}
		s.mu.Unlock()
		close(ch)
	}
}

func toItem(r db.Notification) Item {
	var entID *uuid.UUID
	if r.EntityID.Valid {
		v := uuid.UUID(r.EntityID.Bytes)
		entID = &v
	}
	var readAt *time.Time
	if r.ReadAt.Valid {
		t := r.ReadAt.Time
		readAt = &t
	}
	return Item{
		ID:         r.ID,
		Title:      r.Title,
		Body:       r.Body,
		EntityType: r.EntityType,
		EntityID:   entID,
		ReadAt:     readAt,
		CreatedAt:  r.CreatedAt,
	}
}

// Handler serves /v1/notifications* endpoints.
type Handler struct {
	svc *Service
}

// NewHandler creates a notification Handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List handles GET /v1/notifications.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	items, err := h.svc.List(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load notifications.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// MarkRead handles POST /v1/notifications/{id}/read.
func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid notification id.")
		return
	}
	if err := h.svc.MarkRead(r.Context(), id); err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to mark read.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Stream handles GET /v1/notifications/stream over SSE.
func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Streaming unsupported.")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "event: connected\ndata: {\"ok\":true}\n\n")
	flusher.Flush()

	ch, unsub := h.svc.subscribe(p.UserID)
	defer unsub()

	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			_, _ = fmt.Fprintf(w, ": keepalive\n\n")
			flusher.Flush()
		case item, open := <-ch:
			if !open {
				return
			}
			raw, _ := json.Marshal(item)
			_, _ = fmt.Fprintf(w, "event: notification\ndata: %s\n\n", raw)
			flusher.Flush()
		}
	}
}
