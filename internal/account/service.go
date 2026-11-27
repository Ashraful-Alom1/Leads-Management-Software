package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/lead"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// AccountDTO represents an enterprise account with rolled-up pipeline metrics.
type AccountDTO struct {
	ID               uuid.UUID  `json:"id"`
	Name             string     `json:"name"`
	Domain           string     `json:"domain"`
	Industry         string     `json:"industry"`
	SizeBand         string     `json:"size_band"`
	ArrUSD           int64      `json:"arr_usd"`
	Tier             string     `json:"tier"`
	Territory        string     `json:"territory"`
	OwnerID          *uuid.UUID `json:"owner_id,omitempty"`
	HealthScore      int32      `json:"health_score"`
	Notes            string     `json:"notes"`
	LeadCount        int64      `json:"lead_count"`
	PipelineValueUSD int64      `json:"pipeline_value_usd"`
	AvgLeadScore     float64    `json:"avg_lead_score"`
	CreatedAt        time.Time  `json:"created_at"`
}

// CreateInput holds fields for creating an enterprise account.
type CreateInput struct {
	Name        string     `json:"name"`
	Domain      string     `json:"domain"`
	Industry    string     `json:"industry"`
	SizeBand    string     `json:"size_band"`
	ArrUSD      int64      `json:"arr_usd"`
	Tier        string     `json:"tier"`
	Territory   string     `json:"territory"`
	OwnerID     *uuid.UUID `json:"owner_id,omitempty"`
	HealthScore int32      `json:"health_score"`
	Notes       string     `json:"notes"`
}

// Service manages enterprise accounts and buying committees.
type Service struct {
	audit *audit.Service
}

// NewService creates an account Service.
func NewService(auditSvc *audit.Service) *Service {
	return &Service{audit: auditSvc}
}

// List returns tenant accounts ordered by pipeline & ARR value.
func (s *Service) List(ctx context.Context) ([]AccountDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AccountDTO, 0, len(rows))
	for _, r := range rows {
		var ownerID *uuid.UUID
		if r.OwnerID.Valid {
			v := uuid.UUID(r.OwnerID.Bytes)
			ownerID = &v
		}
		out = append(out, AccountDTO{
			ID:               r.ID,
			Name:             r.Name,
			Domain:           r.Domain,
			Industry:         r.Industry,
			SizeBand:         r.SizeBand,
			ArrUSD:           r.ArrUsd,
			Tier:             r.Tier,
			Territory:        r.Territory,
			OwnerID:          ownerID,
			HealthScore:      r.HealthScore,
			Notes:            r.Notes,
			LeadCount:        r.LeadCount,
			PipelineValueUSD: r.PipelineValueUsd,
			AvgLeadScore:     r.AvgLeadScore,
			CreatedAt:        r.CreatedAt,
		})
	}
	return out, nil
}

// Create inserts a new enterprise account and records an audit entry.
func (s *Service) Create(ctx context.Context, p auth.Principal, in CreateInput, ipHash string) (AccountDTO, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return AccountDTO{}, fmt.Errorf("%w: account name is required", lead.ErrBadInput)
	}
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return AccountDTO{}, fmt.Errorf("missing tenant tx")
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	var ownerPG pgtype.UUID
	if in.OwnerID != nil && *in.OwnerID != uuid.Nil {
		ownerPG = pgtype.UUID{Bytes: *in.OwnerID, Valid: true}
	} else {
		ownerPG = pgtype.UUID{Bytes: p.UserID, Valid: true}
	}
	tier := strings.TrimSpace(in.Tier)
	if tier == "" {
		tier = "enterprise"
	}
	territory := strings.TrimSpace(in.Territory)
	if territory == "" {
		territory = "global"
	}
	health := in.HealthScore
	if health <= 0 || health > 100 {
		health = 85
	}

	row, err := db.New(pgtx).CreateAccount(ctx, db.CreateAccountParams{
		ID:          id,
		TenantID:    p.TenantID,
		Name:        name,
		Domain:      strings.ToLower(strings.TrimSpace(in.Domain)),
		Industry:    strings.TrimSpace(in.Industry),
		SizeBand:    strings.TrimSpace(in.SizeBand),
		ArrUsd:      max(int64(0), in.ArrUSD),
		Tier:        tier,
		Territory:   territory,
		OwnerID:     ownerPG,
		HealthScore: health,
		Notes:       strings.TrimSpace(in.Notes),
	})
	if err != nil {
		return AccountDTO{}, err
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "account.created", "account", &row.ID, ipHash, map[string]any{"name": row.Name})
	return fromAccountRow(row), nil
}

// GetWithCommittee returns an account plus its linked leads (buying committee).
func (s *Service) GetWithCommittee(ctx context.Context, id uuid.UUID) (AccountDTO, []db.Lead, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return AccountDTO{}, nil, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	row, err := q.GetAccount(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AccountDTO{}, nil, lead.ErrNotFound
		}
		return AccountDTO{}, nil, err
	}
	leads, err := q.ListAccountLeads(ctx, pgtype.UUID{Bytes: id, Valid: true})
	if err != nil {
		leads = []db.Lead{}
	}
	if leads == nil {
		leads = []db.Lead{}
	}
	dto := fromAccountRow(row)
	dto.LeadCount = int64(len(leads))
	var sumVal int64
	for _, l := range leads {
		sumVal += l.DealValueUsd
	}
	dto.PipelineValueUSD = sumVal
	return dto, leads, nil
}

// Update updates an existing account.
func (s *Service) Update(ctx context.Context, p auth.Principal, id uuid.UUID, in CreateInput, ipHash string) (AccountDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return AccountDTO{}, fmt.Errorf("missing tenant tx")
	}
	var arrArg pgtype.Int8
	if in.ArrUSD > 0 {
		arrArg = pgtype.Int8{Int64: in.ArrUSD, Valid: true}
	}
	var healthArg pgtype.Int4
	if in.HealthScore > 0 && in.HealthScore <= 100 {
		healthArg = pgtype.Int4{Int32: in.HealthScore, Valid: true}
	}
	row, err := db.New(pgtx).UpdateAccount(ctx, db.UpdateAccountParams{
		ID:          id,
		Name:        nullableText(in.Name),
		Domain:      nullableText(strings.ToLower(in.Domain)),
		Industry:    nullableText(in.Industry),
		SizeBand:    nullableText(in.SizeBand),
		ArrUsd:      arrArg,
		Tier:        nullableText(in.Tier),
		Territory:   nullableText(in.Territory),
		HealthScore: healthArg,
		Notes:       nullableText(in.Notes),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AccountDTO{}, lead.ErrNotFound
		}
		return AccountDTO{}, err
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "account.updated", "account", &row.ID, ipHash, nil)
	return fromAccountRow(row), nil
}

func fromAccountRow(r db.Account) AccountDTO {
	var ownerID *uuid.UUID
	if r.OwnerID.Valid {
		v := uuid.UUID(r.OwnerID.Bytes)
		ownerID = &v
	}
	return AccountDTO{
		ID:          r.ID,
		Name:        r.Name,
		Domain:      r.Domain,
		Industry:    r.Industry,
		SizeBand:    r.SizeBand,
		ArrUSD:      r.ArrUsd,
		Tier:        r.Tier,
		Territory:   r.Territory,
		OwnerID:     ownerID,
		HealthScore: r.HealthScore,
		Notes:       r.Notes,
		CreatedAt:   r.CreatedAt,
	}
}

func nullableText(v string) pgtype.Text {
	t := strings.TrimSpace(v)
	if t == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: t, Valid: true}
}

// Handler serves /v1/accounts endpoints.
type Handler struct {
	svc        *Service
	ipHashSalt string
}

// NewHandler creates an account Handler.
func NewHandler(svc *Service, ipHashSalt string) *Handler {
	return &Handler{svc: svc, ipHashSalt: ipHashSalt}
}

// List handles GET /v1/accounts.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.List(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load accounts.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Create handles POST /v1/accounts.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req CreateInput
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid account payload.")
		return
	}
	created, err := h.svc.Create(r.Context(), p, req, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// Get handles GET /v1/accounts/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid account ID.")
		return
	}
	acc, leads, err := h.svc.GetWithCommittee(r.Context(), id)
	if err != nil {
		if errors.Is(err, lead.ErrNotFound) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "Not Found", "Account not found.")
			return
		}
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load account.")
		return
	}
	committee := make([]map[string]any, 0, len(leads))
	for _, l := range leads {
		committee = append(committee, map[string]any{
			"id":             l.ID,
			"first_name":     l.FirstName,
			"last_name":      l.LastName,
			"email":          l.Email,
			"job_title":      l.JobTitle,
			"priority":       l.Priority,
			"deal_value_usd": l.DealValueUsd,
			"stage_id":       l.StageID,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"account":   acc,
		"committee": committee,
	})
}

// Update handles PATCH /v1/accounts/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid account ID.")
		return
	}
	var req CreateInput
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid update payload.")
		return
	}
	updated, err := h.svc.Update(r.Context(), p, id, req, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}
