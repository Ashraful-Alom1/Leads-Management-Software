package lead

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

var (
	// ErrNotFound is returned when a lead does not exist or is out of the caller's RBAC scope.
	ErrNotFound = errors.New("lead not found")
	// ErrConflict is returned when optimistic locking version mismatches.
	ErrConflict = errors.New("version conflict")
	// ErrBadInput is returned for validation errors.
	ErrBadInput = errors.New("invalid lead input")
)

// LeadDTO is the API representation of a lead.
type LeadDTO struct {
	ID              uuid.UUID   `json:"id"`
	TenantID        uuid.UUID   `json:"tenant_id"`
	AccountID       *uuid.UUID  `json:"account_id,omitempty"`
	OwnerID         *uuid.UUID  `json:"owner_id,omitempty"`
	PipelineID      uuid.UUID   `json:"pipeline_id"`
	StageID         uuid.UUID   `json:"stage_id"`
	FirstName       string      `json:"first_name"`
	LastName        string      `json:"last_name"`
	Email           string      `json:"email"`
	Phone           string      `json:"phone"`
	Company         string      `json:"company"`
	JobTitle        string      `json:"job_title"`
	DealValueUSD    int64       `json:"deal_value_usd"`
	Priority        string      `json:"priority"`
	Territory       string      `json:"territory"`
	Source          string      `json:"source"`
	Campaign        string      `json:"campaign"`
	Status          string      `json:"status"`
	Score           *float64    `json:"score,omitempty"`
	ScoreVersion    string      `json:"score_version"`
	ScoreReasons    []string    `json:"score_reasons"`
	StageEnteredAt  time.Time   `json:"stage_entered_at"`
	FirstResponseAt *time.Time  `json:"first_response_at,omitempty"`
	SlaDueAt        *time.Time  `json:"sla_due_at,omitempty"`
	Version         int32       `json:"version"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	DuplicateIDs    []uuid.UUID `json:"duplicate_ids,omitempty"`
}

// ListFilter configures cursor-paginated lead listing.
type ListFilter struct {
	StageID *uuid.UUID
	OwnerID *uuid.UUID
	ScoreGt *float64
	Search  string
	Cursor  string
	Limit   int32
}

// ListResult holds leads and the next cursor token.
type ListResult struct {
	Items      []LeadDTO `json:"items"`
	NextCursor *string   `json:"next_cursor,omitempty"`
}

// CreateInput holds fields for creating a lead.
type CreateInput struct {
	FirstName      string     `json:"first_name"`
	LastName       string     `json:"last_name"`
	Email          string     `json:"email"`
	Phone          string     `json:"phone"`
	Company        string     `json:"company"`
	JobTitle       string     `json:"job_title"`
	DealValueUSD   int64      `json:"deal_value_usd"`
	Priority       string     `json:"priority"`
	Territory      string     `json:"territory"`
	AccountID      *uuid.UUID `json:"account_id,omitempty"`
	Source         string     `json:"source"`
	Campaign       string     `json:"campaign"`
	PipelineID     *uuid.UUID `json:"pipeline_id,omitempty"`
	StageID        *uuid.UUID `json:"stage_id,omitempty"`
	OwnerID        *uuid.UUID `json:"owner_id,omitempty"`
	AssignStrategy string     `json:"assign_strategy,omitempty"`
}

// UpdateInput holds fields for updating a lead with optimistic locking.
type UpdateInput struct {
	Version      int32      `json:"version"`
	FirstName    *string    `json:"first_name,omitempty"`
	LastName     *string    `json:"last_name,omitempty"`
	Email        *string    `json:"email,omitempty"`
	Phone        *string    `json:"phone,omitempty"`
	Company      *string    `json:"company,omitempty"`
	JobTitle     *string    `json:"job_title,omitempty"`
	DealValueUSD *int64     `json:"deal_value_usd,omitempty"`
	Priority     *string    `json:"priority,omitempty"`
	Territory    *string    `json:"territory,omitempty"`
	StageID      *uuid.UUID `json:"stage_id,omitempty"`
	Status       *string    `json:"status,omitempty"`
}

// Service implements lead domain logic, RBAC scoping, normalization, and round-robin assignment.
type Service struct {
	audit *audit.Service
}

// NewService creates a lead Service.
func NewService(auditSvc *audit.Service) *Service {
	return &Service{audit: auditSvc}
}

var nonDigitPlusRegex = regexp.MustCompile(`[^\d+]`)

// NormalizeEmail trims and lowercases an email address, validating syntax if non-empty.
func NormalizeEmail(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return "", nil
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: invalid email", ErrBadInput)
	}
	return strings.ToLower(addr.Address), nil
}

// NormalizePhone strips formatting characters while keeping an optional leading '+'.
func NormalizePhone(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	cleaned := nonDigitPlusRegex.ReplaceAllString(trimmed, "")
	if strings.Count(cleaned, "+") > 1 || (strings.Contains(cleaned, "+") && !strings.HasPrefix(cleaned, "+")) {
		cleaned = strings.ReplaceAll(cleaned, "+", "")
	}
	return cleaned
}

// Create validates, normalizes, checks duplicates, assigns an owner, and persists a lead.
func (s *Service) Create(ctx context.Context, p auth.Principal, in CreateInput, idempotencyKey, ipHash string) (LeadDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return LeadDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	if idempotencyKey != "" {
		existing, err := q.GetIdempotencyKey(ctx, idempotencyKey)
		if err == nil && len(existing.Response) > 0 {
			var cached LeadDTO
			if jsonErr := json.Unmarshal(existing.Response, &cached); jsonErr == nil {
				return cached, nil
			}
		}
	}

	firstName := strings.TrimSpace(in.FirstName)
	lastName := strings.TrimSpace(in.LastName)
	if firstName == "" || lastName == "" {
		return LeadDTO{}, fmt.Errorf("%w: first_name and last_name are required", ErrBadInput)
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return LeadDTO{}, err
	}
	phone := NormalizePhone(in.Phone)

	pipelineID, stageID, err := resolvePipelineAndStage(ctx, q, in.PipelineID, in.StageID)
	if err != nil {
		return LeadDTO{}, err
	}

	dups, err := q.FindDuplicateLeads(ctx, db.FindDuplicateLeadsParams{
		Email: email,
		Phone: phone,
	})
	if err != nil {
		return LeadDTO{}, fmt.Errorf("check duplicates: %w", err)
	}
	dupIDs := make([]uuid.UUID, 0, len(dups))
	for _, d := range dups {
		dupIDs = append(dupIDs, d.ID)
	}

	priority := normalizePriority(in.Priority, in.DealValueUSD)
	territory := defaultStr(in.Territory, "global")
	slaMinutes := 15
	if priority == "critical" {
		slaMinutes = 5
	}

	// Evaluate enterprise routing rules on inbound leads.
	if rules, rErr := q.ListRoutingRules(ctx); rErr == nil {
		for _, rule := range rules {
			if !rule.IsActive {
				continue
			}
			if ruleMatchesLead(rule, in, priority, territory) {
				if rule.SlaMinutes > 0 {
					slaMinutes = int(rule.SlaMinutes)
				}
				if in.OwnerID == nil && rule.TargetStrategy == "named" && rule.TargetUserID.Valid {
					u := uuid.UUID(rule.TargetUserID.Bytes)
					in.OwnerID = &u
				} else if in.AssignStrategy == "" && rule.TargetStrategy == "round_robin" {
					in.AssignStrategy = "round_robin"
				}
				break
			}
		}
	}

	var accountPG pgtype.UUID
	if in.AccountID != nil && *in.AccountID != uuid.Nil {
		accountPG = pgtype.UUID{Bytes: *in.AccountID, Valid: true}
	} else {
		domain := extractCorporateDomain(email)
		if strings.TrimSpace(in.Company) != "" || domain != "" {
			if acc, aErr := q.FindAccountByNameOrDomain(ctx, db.FindAccountByNameOrDomainParams{
				Lower:   strings.TrimSpace(in.Company),
				Column2: domain,
			}); aErr == nil {
				accountPG = pgtype.UUID{Bytes: acc.ID, Valid: true}
			}
		}
	}

	ownerPG, err := s.resolveInitialOwner(ctx, q, p, in)
	if err != nil {
		return LeadDTO{}, err
	}

	leadID := newUUIDv7()
	slaDue := time.Now().UTC().Add(time.Duration(slaMinutes) * time.Minute)
	row, err := q.CreateLead(ctx, db.CreateLeadParams{
		ID:           leadID,
		TenantID:     p.TenantID,
		AccountID:    accountPG,
		OwnerID:      ownerPG,
		PipelineID:   pipelineID,
		StageID:      stageID,
		FirstName:    firstName,
		LastName:     lastName,
		Email:        email,
		Phone:        phone,
		Company:      strings.TrimSpace(in.Company),
		Source:       defaultStr(in.Source, "manual"),
		Campaign:     strings.TrimSpace(in.Campaign),
		Status:       "open",
		ScoreReasons: []byte("[]"),
		SlaDueAt:     pgtype.Timestamptz{Time: slaDue, Valid: true},
		Custom:       []byte("{}"),
		DealValueUsd: max(int64(0), in.DealValueUSD),
		Priority:     priority,
		Territory:    territory,
		JobTitle:     strings.TrimSpace(in.JobTitle),
	})
	if err != nil {
		return LeadDTO{}, fmt.Errorf("create lead: %w", err)
	}

	dto := toLeadDTO(row, dupIDs)
	if idempotencyKey != "" {
		if raw, mErr := json.Marshal(dto); mErr == nil {
			_ = q.InsertIdempotencyKey(ctx, db.InsertIdempotencyKeyParams{
				TenantID: p.TenantID,
				Key:      idempotencyKey,
				Response: raw,
			})
		}
	}

	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "lead.created", "lead", &row.ID, ipHash, map[string]any{
		"source":     row.Source,
		"duplicates": len(dupIDs),
	})
	return dto, nil
}

// Import creates up to 500 leads in bulk (e.g. from CSV import).
func (s *Service) Import(ctx context.Context, p auth.Principal, inputs []CreateInput, strategy, ipHash string) ([]LeadDTO, int, error) {
	if len(inputs) == 0 || len(inputs) > 500 {
		return nil, 0, fmt.Errorf("%w: import accepts 1 to 500 leads", ErrBadInput)
	}
	created := make([]LeadDTO, 0, len(inputs))
	dupWarnings := 0
	for _, in := range inputs {
		if in.AssignStrategy == "" {
			in.AssignStrategy = strategy
		}
		dto, err := s.Create(ctx, p, in, "", ipHash)
		if err != nil {
			return nil, 0, err
		}
		if len(dto.DuplicateIDs) > 0 {
			dupWarnings++
		}
		created = append(created, dto)
	}
	return created, dupWarnings, nil
}

// List returns cursor-paginated leads constrained by the caller's RBAC scope.
func (s *Service) List(ctx context.Context, p auth.Principal, f ListFilter) (ListResult, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return ListResult{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	var ownerFilter pgtype.UUID
	if p.Role == auth.RoleRep {
		ownerFilter = pgtype.UUID{Bytes: p.UserID, Valid: true}
	} else if f.OwnerID != nil {
		ownerFilter = pgtype.UUID{Bytes: *f.OwnerID, Valid: true}
	}

	var stageFilter pgtype.UUID
	if f.StageID != nil {
		stageFilter = pgtype.UUID{Bytes: *f.StageID, Valid: true}
	}

	var scoreFilter pgtype.Numeric
	if f.ScoreGt != nil {
		scoreFilter = pgtype.Numeric{}
		_ = scoreFilter.Scan(fmt.Sprintf("%.3f", *f.ScoreGt))
	}

	var searchFilter pgtype.Text
	if trimmed := strings.TrimSpace(f.Search); trimmed != "" {
		searchFilter = pgtype.Text{String: trimmed, Valid: true}
	}

	var cursorTS pgtype.Timestamptz
	var cursorID pgtype.UUID
	if f.Cursor != "" {
		ts, id, err := decodeCursor(f.Cursor)
		if err != nil {
			return ListResult{}, fmt.Errorf("%w: invalid cursor", ErrBadInput)
		}
		cursorTS = pgtype.Timestamptz{Time: ts, Valid: true}
		cursorID = pgtype.UUID{Bytes: id, Valid: true}
	}

	rows, err := q.ListLeads(ctx, db.ListLeadsParams{
		Limit:           limit + 1,
		OwnerID:         ownerFilter,
		StageID:         stageFilter,
		ScoreGt:         scoreFilter,
		Search:          searchFilter,
		CursorCreatedAt: cursorTS,
		CursorID:        cursorID,
	})
	if err != nil {
		return ListResult{}, fmt.Errorf("list leads: %w", err)
	}

	// Enforce manager team scoping if needed.
	var allowedOwners map[uuid.UUID]bool
	if p.Role == auth.RoleManager {
		allowedOwners = map[uuid.UUID]bool{p.UserID: true}
		if members, err := q.ListTeamMemberIDs(ctx, p.UserID); err == nil {
			for _, m := range members {
				allowedOwners[m] = true
			}
		}
	}

	hasMore := len(rows) > int(limit)
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]LeadDTO, 0, len(rows))
	for _, r := range rows {
		if allowedOwners != nil && r.OwnerID.Valid && !allowedOwners[uuid.UUID(r.OwnerID.Bytes)] {
			continue
		}
		items = append(items, toLeadDTO(r, nil))
	}

	var nextCursor *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		c := encodeCursor(last.CreatedAt, last.ID)
		nextCursor = &c
	}
	return ListResult{Items: items, NextCursor: nextCursor}, nil
}

// Get fetches a single lead after verifying RBAC scope (returning ErrNotFound on scope denial).
func (s *Service) Get(ctx context.Context, p auth.Principal, id uuid.UUID) (LeadDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return LeadDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	row, err := q.GetLead(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LeadDTO{}, ErrNotFound
		}
		return LeadDTO{}, fmt.Errorf("get lead: %w", err)
	}
	if !s.canAccessLead(ctx, q, p, row) {
		return LeadDTO{}, ErrNotFound
	}
	return toLeadDTO(row, nil), nil
}

// Update updates lead fields or stage using optimistic locking via version.
func (s *Service) Update(ctx context.Context, p auth.Principal, id uuid.UUID, in UpdateInput, ipHash string) (LeadDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return LeadDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	current, err := q.GetLead(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LeadDTO{}, ErrNotFound
		}
		return LeadDTO{}, fmt.Errorf("get lead: %w", err)
	}
	if !s.canAccessLead(ctx, q, p, current) {
		return LeadDTO{}, ErrNotFound
	}
	if in.Version <= 0 || in.Version != current.Version {
		return LeadDTO{}, ErrConflict
	}

	updated := current
	if in.StageID != nil && *in.StageID != current.StageID {
		if _, stErr := q.GetStageByID(ctx, *in.StageID); stErr != nil {
			return LeadDTO{}, fmt.Errorf("%w: stage not found", ErrBadInput)
		}
		updated, err = q.UpdateLeadStage(ctx, db.UpdateLeadStageParams{
			ID:      id,
			StageID: *in.StageID,
			Version: in.Version,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return LeadDTO{}, ErrConflict
			}
			return LeadDTO{}, fmt.Errorf("update stage: %w", err)
		}
		in.Version = updated.Version
		_, _ = q.CreateActivity(ctx, db.CreateActivityParams{
			ID:         newUUIDv7(),
			TenantID:   p.TenantID,
			LeadID:     id,
			UserID:     pgtype.UUID{Bytes: p.UserID, Valid: true},
			Type:       "stage_change",
			Direction:  "internal",
			Subject:    "Pipeline stage updated",
			OccurredAt: time.Now().UTC(),
			Metadata:   []byte("{}"),
		})
	}

	if in.FirstName != nil || in.LastName != nil || in.Email != nil || in.Phone != nil || in.Company != nil || in.Status != nil || in.DealValueUSD != nil || in.Priority != nil || in.Territory != nil || in.JobTitle != nil {
		var emailArg pgtype.Text
		if in.Email != nil {
			norm, nErr := NormalizeEmail(*in.Email)
			if nErr != nil {
				return LeadDTO{}, nErr
			}
			emailArg = pgtype.Text{String: norm, Valid: true}
		}
		var phoneArg pgtype.Text
		if in.Phone != nil {
			phoneArg = pgtype.Text{String: NormalizePhone(*in.Phone), Valid: true}
		}
		var dealValArg pgtype.Int8
		if in.DealValueUSD != nil {
			dealValArg = pgtype.Int8{Int64: max(int64(0), *in.DealValueUSD), Valid: true}
		}
		var prioArg pgtype.Text
		if in.Priority != nil {
			prioArg = pgtype.Text{String: normalizePriority(*in.Priority, 0), Valid: true}
		}
		updated, err = q.UpdateLead(ctx, db.UpdateLeadParams{
			ID:           id,
			Version:      in.Version,
			FirstName:    textPtr(in.FirstName),
			LastName:     textPtr(in.LastName),
			Email:        emailArg,
			Phone:        phoneArg,
			Company:      textPtr(in.Company),
			Status:       textPtr(in.Status),
			DealValueUsd: dealValArg,
			Priority:     prioArg,
			Territory:    textPtr(in.Territory),
			JobTitle:     textPtr(in.JobTitle),
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return LeadDTO{}, ErrConflict
			}
			return LeadDTO{}, fmt.Errorf("update lead: %w", err)
		}
	}

	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "lead.updated", "lead", &id, ipHash, map[string]any{
		"version": updated.Version,
	})
	return toLeadDTO(updated, nil), nil
}

// Assign assigns a lead manually or via round-robin across active reps.
func (s *Service) Assign(ctx context.Context, p auth.Principal, id uuid.UUID, strategy string, ownerID *uuid.UUID, ipHash string) (LeadDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return LeadDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	if _, err := q.GetLead(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LeadDTO{}, ErrNotFound
		}
		return LeadDTO{}, fmt.Errorf("get lead: %w", err)
	}

	var targetOwner uuid.UUID
	switch strategy {
	case "manual":
		if ownerID == nil || *ownerID == uuid.Nil {
			return LeadDTO{}, fmt.Errorf("%w: owner_id is required for manual assignment", ErrBadInput)
		}
		if _, err := q.GetUserByID(ctx, *ownerID); err != nil {
			return LeadDTO{}, fmt.Errorf("%w: target owner not found", ErrBadInput)
		}
		targetOwner = *ownerID
	case "round_robin":
		picked, err := pickNextRoundRobinOwner(ctx, q, p.TenantID)
		if err != nil {
			return LeadDTO{}, err
		}
		targetOwner = picked
	default:
		return LeadDTO{}, fmt.Errorf("%w: strategy must be manual or round_robin", ErrBadInput)
	}

	row, err := q.AssignLead(ctx, db.AssignLeadParams{
		ID:      id,
		OwnerID: pgtype.UUID{Bytes: targetOwner, Valid: true},
	})
	if err != nil {
		return LeadDTO{}, fmt.Errorf("assign lead: %w", err)
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "lead.assigned", "lead", &id, ipHash, map[string]any{
		"owner_id": targetOwner.String(),
		"strategy": strategy,
	})
	return toLeadDTO(row, nil), nil
}

// Delete soft-deletes a lead in the caller's scope.
func (s *Service) Delete(ctx context.Context, p auth.Principal, id uuid.UUID, ipHash string) error {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	row, err := q.GetLead(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if !s.canAccessLead(ctx, q, p, row) {
		return ErrNotFound
	}
	if _, err := q.SoftDeleteLead(ctx, id); err != nil {
		return err
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "lead.deleted", "lead", &id, ipHash, nil)
	return nil
}

// BulkAction performs bulk assign, stage transition, or soft delete on multiple leads.
func (s *Service) BulkAction(ctx context.Context, p auth.Principal, ids []uuid.UUID, action string, stageID, ownerID *uuid.UUID, ipHash string) (int, error) {
	if len(ids) == 0 || len(ids) > 200 {
		return 0, fmt.Errorf("%w: select between 1 and 200 leads", ErrBadInput)
	}
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return 0, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	affected := 0
	for _, id := range ids {
		row, err := q.GetLead(ctx, id)
		if err != nil || !s.canAccessLead(ctx, q, p, row) {
			continue
		}
		switch action {
		case "delete":
			if _, err := q.SoftDeleteLead(ctx, id); err == nil {
				affected++
			}
		case "stage":
			if stageID == nil {
				return 0, fmt.Errorf("%w: stage_id required", ErrBadInput)
			}
			if _, err := q.UpdateLeadStage(ctx, db.UpdateLeadStageParams{ID: id, StageID: *stageID, Version: row.Version}); err == nil {
				affected++
			}
		case "assign":
			if !auth.Allows(p.Role, auth.PermReassignLeads) {
				return 0, fmt.Errorf("%w: reassign permission required", ErrBadInput)
			}
			if ownerID == nil {
				return 0, fmt.Errorf("%w: owner_id required", ErrBadInput)
			}
			if _, err := q.AssignLead(ctx, db.AssignLeadParams{ID: id, OwnerID: pgtype.UUID{Bytes: *ownerID, Valid: true}}); err == nil {
				affected++
			}
		default:
			return 0, fmt.Errorf("%w: unsupported bulk action", ErrBadInput)
		}
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "lead.bulk_"+action, "lead", nil, ipHash, map[string]any{"count": affected})
	return affected, nil
}

// FindDuplicates returns potential duplicate leads matching email or phone.
func (s *Service) FindDuplicates(ctx context.Context, p auth.Principal, id uuid.UUID) ([]LeadDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	current, err := q.GetLead(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if !s.canAccessLead(ctx, q, p, current) {
		return nil, ErrNotFound
	}
	dups, err := q.FindDuplicateLeads(ctx, db.FindDuplicateLeadsParams{Email: current.Email, Phone: current.Phone})
	if err != nil {
		return nil, err
	}
	out := make([]LeadDTO, 0)
	for _, d := range dups {
		if d.ID != current.ID {
			out = append(out, toLeadDTO(d, nil))
		}
	}
	return out, nil
}

// Merge merges sourceID's activities and tasks into targetID and soft-deletes sourceID.
func (s *Service) Merge(ctx context.Context, p auth.Principal, targetID, sourceID uuid.UUID, ipHash string) (LeadDTO, error) {
	if targetID == sourceID {
		return LeadDTO{}, fmt.Errorf("%w: cannot merge a lead into itself", ErrBadInput)
	}
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return LeadDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	target, err := q.GetLead(ctx, targetID)
	if err != nil || !s.canAccessLead(ctx, q, p, target) {
		return LeadDTO{}, ErrNotFound
	}
	source, err := q.GetLead(ctx, sourceID)
	if err != nil || !s.canAccessLead(ctx, q, p, source) {
		return LeadDTO{}, ErrNotFound
	}
	_ = q.MergeActivitiesToLead(ctx, db.MergeActivitiesToLeadParams{LeadID: sourceID, LeadID_2: targetID})
	_ = q.MergeTasksToLead(ctx, db.MergeTasksToLeadParams{
		LeadID:   pgtype.UUID{Bytes: sourceID, Valid: true},
		LeadID_2: pgtype.UUID{Bytes: targetID, Valid: true},
	})
	_, _ = q.SoftDeleteLead(ctx, sourceID)

	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "lead.merged", "lead", &targetID, ipHash, map[string]any{
		"merged_source_id": sourceID.String(),
	})
	return toLeadDTO(target, nil), nil
}

func (s *Service) resolveInitialOwner(ctx context.Context, q *db.Queries, p auth.Principal, in CreateInput) (pgtype.UUID, error) {
	if in.OwnerID != nil && *in.OwnerID != uuid.Nil {
		return pgtype.UUID{Bytes: *in.OwnerID, Valid: true}, nil
	}
	if in.AssignStrategy == "round_robin" {
		if picked, err := pickNextRoundRobinOwner(ctx, q, p.TenantID); err == nil {
			return pgtype.UUID{Bytes: picked, Valid: true}, nil
		}
	}
	return pgtype.UUID{Bytes: p.UserID, Valid: true}, nil
}

func pickNextRoundRobinOwner(ctx context.Context, q *db.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	reps, err := q.ListActiveRepsForRouting(ctx)
	if err != nil || len(reps) == 0 {
		return uuid.Nil, fmt.Errorf("%w: no active reps available for routing", ErrBadInput)
	}
	state, stateErr := q.GetRoutingStateForUpdate(ctx, tenantID)
	nextIdx := 0
	if stateErr == nil && state.LastAssignedUserID.Valid {
		lastID := uuid.UUID(state.LastAssignedUserID.Bytes)
		for i, r := range reps {
			if r.ID == lastID {
				nextIdx = (i + 1) % len(reps)
				break
			}
		}
	}
	chosen := reps[nextIdx].ID
	if err := q.UpsertRoutingState(ctx, db.UpsertRoutingStateParams{
		TenantID:           tenantID,
		LastAssignedUserID: pgtype.UUID{Bytes: chosen, Valid: true},
	}); err != nil {
		return uuid.Nil, fmt.Errorf("update routing state: %w", err)
	}
	return chosen, nil
}

func resolvePipelineAndStage(ctx context.Context, q *db.Queries, pID, sID *uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	var pipelineID uuid.UUID
	if pID != nil && *pID != uuid.Nil {
		pipelineID = *pID
	} else {
		def, err := q.GetDefaultPipeline(ctx)
		if err != nil {
			pipes, listErr := q.ListPipelines(ctx)
			if listErr != nil || len(pipes) == 0 {
				return uuid.Nil, uuid.Nil, fmt.Errorf("%w: no pipeline configured", ErrBadInput)
			}
			pipelineID = pipes[0].ID
		} else {
			pipelineID = def.ID
		}
	}

	if sID != nil && *sID != uuid.Nil {
		st, err := q.GetStageByID(ctx, *sID)
		if err != nil {
			return uuid.Nil, uuid.Nil, fmt.Errorf("%w: stage not found", ErrBadInput)
		}
		return st.PipelineID, st.ID, nil
	}

	stages, err := q.ListStagesByPipeline(ctx, pipelineID)
	if err != nil || len(stages) == 0 {
		return uuid.Nil, uuid.Nil, fmt.Errorf("%w: pipeline has no stages", ErrBadInput)
	}
	return pipelineID, stages[0].ID, nil
}

func (s *Service) canAccessLead(ctx context.Context, q *db.Queries, p auth.Principal, l db.Lead) bool {
	switch p.Role {
	case auth.RoleAdmin, auth.RoleExec:
		return true
	case auth.RoleRep:
		return l.OwnerID.Valid && uuid.UUID(l.OwnerID.Bytes) == p.UserID
	case auth.RoleManager:
		if !l.OwnerID.Valid {
			return true
		}
		owner := uuid.UUID(l.OwnerID.Bytes)
		if owner == p.UserID {
			return true
		}
		members, err := q.ListTeamMemberIDs(ctx, p.UserID)
		if err != nil {
			return false
		}
		for _, m := range members {
			if m == owner {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func toLeadDTO(r db.Lead, dupIDs []uuid.UUID) LeadDTO {
	var ownerID *uuid.UUID
	if r.OwnerID.Valid {
		v := uuid.UUID(r.OwnerID.Bytes)
		ownerID = &v
	}
	var score *float64
	if r.Score.Valid {
		if f, err := r.Score.Float64Value(); err == nil && !math.IsNaN(f.Float64) {
			v := f.Float64
			score = &v
		}
	}
	var reasons []string
	if len(r.ScoreReasons) > 0 {
		_ = json.Unmarshal(r.ScoreReasons, &reasons)
	}
	if reasons == nil {
		reasons = []string{}
	}
	var firstResp *time.Time
	if r.FirstResponseAt.Valid {
		t := r.FirstResponseAt.Time
		firstResp = &t
	}
	var slaDue *time.Time
	if r.SlaDueAt.Valid {
		t := r.SlaDueAt.Time
		slaDue = &t
	}
	var accountID *uuid.UUID
	if r.AccountID.Valid {
		v := uuid.UUID(r.AccountID.Bytes)
		accountID = &v
	}
	return LeadDTO{
		ID:              r.ID,
		TenantID:        r.TenantID,
		AccountID:       accountID,
		OwnerID:         ownerID,
		PipelineID:      r.PipelineID,
		StageID:         r.StageID,
		FirstName:       r.FirstName,
		LastName:        r.LastName,
		Email:           r.Email,
		Phone:           r.Phone,
		Company:         r.Company,
		JobTitle:        r.JobTitle,
		DealValueUSD:    r.DealValueUsd,
		Priority:        r.Priority,
		Territory:       r.Territory,
		Source:          r.Source,
		Campaign:        r.Campaign,
		Status:          r.Status,
		Score:           score,
		ScoreVersion:    r.ScoreVersion,
		ScoreReasons:    reasons,
		StageEnteredAt:  r.StageEnteredAt,
		FirstResponseAt: firstResp,
		SlaDueAt:        slaDue,
		Version:         r.Version,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
		DuplicateIDs:    dupIDs,
	}
}

func normalizePriority(raw string, dealValue int64) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical", "high", "medium", "low":
		return strings.ToLower(strings.TrimSpace(raw))
	}
	if dealValue >= 250000 {
		return "critical"
	}
	if dealValue >= 50000 {
		return "high"
	}
	return "medium"
}

func extractCorporateDomain(email string) string {
	parts := strings.SplitN(strings.ToLower(strings.TrimSpace(email)), "@", 2)
	if len(parts) != 2 {
		return ""
	}
	d := parts[1]
	switch d {
	case "gmail.com", "yahoo.com", "outlook.com", "hotmail.com", "icloud.com", "":
		return ""
	}
	return d
}

func ruleMatchesLead(rule db.RoutingRule, in CreateInput, priority, territory string) bool {
	val := strings.ToLower(strings.TrimSpace(rule.ConditionValue))
	switch strings.ToLower(rule.ConditionField) {
	case "deal_value_usd":
		var threshold int64
		_, _ = fmt.Sscanf(val, "%d", &threshold)
		if rule.ConditionOp == "gte" {
			return in.DealValueUSD >= threshold
		}
		return in.DealValueUSD > threshold
	case "company":
		return strings.Contains(strings.ToLower(in.Company), val)
	case "source":
		return strings.EqualFold(in.Source, val)
	case "priority":
		return strings.EqualFold(priority, val)
	case "territory":
		return strings.EqualFold(territory, val)
	default:
		return false
	}
}

func encodeCursor(ts time.Time, id uuid.UUID) string {
	payload := fmt.Sprintf("%d|%s", ts.UTC().UnixNano(), id.String())
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func decodeCursor(raw string) (time.Time, uuid.UUID, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, uuid.Nil, errors.New("bad cursor format")
	}
	var nanos int64
	if _, err := fmt.Sscanf(parts[0], "%d", &nanos); err != nil {
		return time.Time{}, uuid.Nil, err
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	return time.Unix(0, nanos).UTC(), id, nil
}

func newUUIDv7() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func defaultStr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return strings.TrimSpace(s)
}

func textPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}
