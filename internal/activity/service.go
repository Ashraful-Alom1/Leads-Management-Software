package activity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/leadpulse/leadpulse/internal/ai/gateway"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/lead"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// ActivityDTO represents an activity item in a lead timeline.
type ActivityDTO struct {
	ID          uuid.UUID  `json:"id"`
	LeadID      uuid.UUID  `json:"lead_id"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	Type        string     `json:"type"`
	Direction   string     `json:"direction"`
	Subject     string     `json:"subject"`
	Body        string     `json:"body"`
	DurationSec *int32     `json:"duration_sec,omitempty"`
	Outcome     string     `json:"outcome"`
	OccurredAt  time.Time  `json:"occurred_at"`
}

// TaskDTO represents a follow-up task.
type TaskDTO struct {
	ID          uuid.UUID  `json:"id"`
	LeadID      *uuid.UUID `json:"lead_id,omitempty"`
	AssigneeID  *uuid.UUID `json:"assignee_id,omitempty"`
	Title       string     `json:"title"`
	DueAt       *time.Time `json:"due_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// CreateActivityInput defines fields for logging an interaction.
type CreateActivityInput struct {
	LeadID       uuid.UUID  `json:"lead_id"`
	Type         string     `json:"type"`
	Direction    string     `json:"direction"`
	Subject      string     `json:"subject"`
	Body         string     `json:"body"`
	DurationSec  *int32     `json:"duration_sec,omitempty"`
	Outcome      string     `json:"outcome"`
	AIDecisionID *uuid.UUID `json:"ai_decision_id,omitempty"`
}

// CreateTaskInput defines fields for creating a follow-up task.
type CreateTaskInput struct {
	LeadID     *uuid.UUID `json:"lead_id,omitempty"`
	AssigneeID *uuid.UUID `json:"assignee_id,omitempty"`
	Title      string     `json:"title"`
	DueAt      *time.Time `json:"due_at,omitempty"`
}

// Service manages lead activities, timeline reads, and tasks.
type Service struct {
	leads *lead.Service
	aiGW  gateway.Gateway
}

// NewService creates an activity Service.
func NewService(leads *lead.Service, aiGW gateway.Gateway) *Service {
	return &Service{leads: leads, aiGW: aiGW}
}

// CreateActivity logs a call/email/note/meeting/whatsapp item and records first response time.
func (s *Service) CreateActivity(ctx context.Context, p auth.Principal, in CreateActivityInput) (ActivityDTO, error) {
	if _, err := s.leads.Get(ctx, p, in.LeadID); err != nil {
		return ActivityDTO{}, err
	}
	switch in.Type {
	case "call", "email", "note", "meeting", "whatsapp":
	default:
		return ActivityDTO{}, fmt.Errorf("%w: unsupported activity type", lead.ErrBadInput)
	}

	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return ActivityDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	dir := in.Direction
	if dir == "" {
		dir = "outbound"
	}
	var dur pgtype.Int4
	if in.DurationSec != nil {
		dur = pgtype.Int4{Int32: *in.DurationSec, Valid: true}
	}

	actID, err := uuid.NewV7()
	if err != nil {
		actID = uuid.New()
	}
	row, err := q.CreateActivity(ctx, db.CreateActivityParams{
		ID:          actID,
		TenantID:    p.TenantID,
		LeadID:      in.LeadID,
		UserID:      pgtype.UUID{Bytes: p.UserID, Valid: true},
		Type:        in.Type,
		Direction:   dir,
		Subject:     in.Subject,
		Body:        in.Body,
		DurationSec: dur,
		Outcome:     in.Outcome,
		OccurredAt:  time.Now().UTC(),
		Metadata:    []byte("{}"),
	})
	if err != nil {
		return ActivityDTO{}, fmt.Errorf("create activity: %w", err)
	}

	if in.Type != "note" {
		_ = q.MarkLeadFirstResponse(ctx, in.LeadID)
	}
	if in.AIDecisionID != nil && s.aiGW != nil {
		_ = s.aiGW.RecordFeedback(ctx, *in.AIDecisionID, "accepted")
	}
	return toActivityDTO(row), nil
}

// GetTimeline returns activities and tasks for a lead in the caller's scope.
func (s *Service) GetTimeline(ctx context.Context, p auth.Principal, leadID uuid.UUID) ([]ActivityDTO, []TaskDTO, error) {
	if _, err := s.leads.Get(ctx, p, leadID); err != nil {
		return nil, nil, err
	}
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, nil, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	acts, err := q.ListActivitiesByLead(ctx, db.ListActivitiesByLeadParams{
		LeadID: leadID,
		Limit:  100,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list activities: %w", err)
	}
	tasks, err := q.ListTasks(ctx, db.ListTasksParams{
		Limit:  100,
		LeadID: pgtype.UUID{Bytes: leadID, Valid: true},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list tasks: %w", err)
	}

	actDTOs := make([]ActivityDTO, 0, len(acts))
	for _, a := range acts {
		actDTOs = append(actDTOs, toActivityDTO(a))
	}
	taskDTOs := make([]TaskDTO, 0, len(tasks))
	for _, t := range tasks {
		taskDTOs = append(taskDTOs, toTaskDTO(t))
	}
	return actDTOs, taskDTOs, nil
}

// ListTasks returns tasks for the current user (or filtered by lead).
func (s *Service) ListTasks(ctx context.Context, p auth.Principal, leadID *uuid.UUID, onlyOpen bool) ([]TaskDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	var assigneePG pgtype.UUID
	if p.Role == auth.RoleRep {
		assigneePG = pgtype.UUID{Bytes: p.UserID, Valid: true}
	}
	var leadPG pgtype.UUID
	if leadID != nil {
		leadPG = pgtype.UUID{Bytes: *leadID, Valid: true}
	}
	rows, err := db.New(pgtx).ListTasks(ctx, db.ListTasksParams{
		Limit:      100,
		AssigneeID: assigneePG,
		LeadID:     leadPG,
		OnlyOpen:   pgtype.Bool{Bool: onlyOpen, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	out := make([]TaskDTO, 0, len(rows))
	for _, t := range rows {
		out = append(out, toTaskDTO(t))
	}
	return out, nil
}

// CreateTask creates a follow-up task.
func (s *Service) CreateTask(ctx context.Context, p auth.Principal, in CreateTaskInput) (TaskDTO, error) {
	if in.Title == "" {
		return TaskDTO{}, fmt.Errorf("%w: title is required", lead.ErrBadInput)
	}
	if in.LeadID != nil {
		if _, err := s.leads.Get(ctx, p, *in.LeadID); err != nil {
			return TaskDTO{}, err
		}
	}
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return TaskDTO{}, fmt.Errorf("missing tenant tx")
	}

	assignee := p.UserID
	if in.AssigneeID != nil && *in.AssigneeID != uuid.Nil {
		assignee = *in.AssigneeID
	}
	var leadPG pgtype.UUID
	if in.LeadID != nil {
		leadPG = pgtype.UUID{Bytes: *in.LeadID, Valid: true}
	}
	var duePG pgtype.Timestamptz
	if in.DueAt != nil {
		duePG = pgtype.Timestamptz{Time: *in.DueAt, Valid: true}
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	row, err := db.New(pgtx).CreateTask(ctx, db.CreateTaskParams{
		ID:         id,
		TenantID:   p.TenantID,
		LeadID:     leadPG,
		AssigneeID: pgtype.UUID{Bytes: assignee, Valid: true},
		Title:      in.Title,
		DueAt:      duePG,
		CreatedBy:  pgtype.UUID{Bytes: p.UserID, Valid: true},
	})
	if err != nil {
		return TaskDTO{}, fmt.Errorf("create task: %w", err)
	}
	return toTaskDTO(row), nil
}

// CompleteTask marks a task as completed.
func (s *Service) CompleteTask(ctx context.Context, id uuid.UUID) (TaskDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return TaskDTO{}, fmt.Errorf("missing tenant tx")
	}
	row, err := db.New(pgtx).CompleteTask(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TaskDTO{}, lead.ErrNotFound
		}
		return TaskDTO{}, fmt.Errorf("complete task: %w", err)
	}
	return toTaskDTO(row), nil
}

// InboxMessage represents a unified email or WhatsApp message with lead metadata.
type InboxMessage struct {
	ID         uuid.UUID `json:"id"`
	LeadID     uuid.UUID `json:"lead_id"`
	LeadName   string    `json:"lead_name"`
	LeadEmail  string    `json:"lead_email"`
	LeadPhone  string    `json:"lead_phone"`
	Company    string    `json:"company"`
	Type       string    `json:"type"`
	Direction  string    `json:"direction"`
	Subject    string    `json:"subject"`
	Body       string    `json:"body"`
	Outcome    string    `json:"outcome"`
	OccurredAt time.Time `json:"occurred_at"`
}

// ListInbox returns recent email and WhatsApp messages across accessible leads.
func (s *Service) ListInbox(ctx context.Context, p auth.Principal) ([]InboxMessage, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).ListInboxMessages(ctx, 100)
	if err != nil {
		return nil, err
	}
	out := make([]InboxMessage, 0, len(rows))
	for _, r := range rows {
		if p.Role == auth.RoleRep {
			if _, gErr := s.leads.Get(ctx, p, r.LeadID); gErr != nil {
				continue
			}
		}
		out = append(out, InboxMessage{
			ID:         r.ID,
			LeadID:     r.LeadID,
			LeadName:   r.FirstName + " " + r.LastName,
			LeadEmail:  r.LeadEmail,
			LeadPhone:  r.LeadPhone,
			Company:    r.Company,
			Type:       r.Type,
			Direction:  r.Direction,
			Subject:    r.Subject,
			Body:       r.Body,
			Outcome:    r.Outcome,
			OccurredAt: r.OccurredAt,
		})
	}
	return out, nil
}

func toActivityDTO(a db.Activity) ActivityDTO {
	var userID *uuid.UUID
	if a.UserID.Valid {
		v := uuid.UUID(a.UserID.Bytes)
		userID = &v
	}
	var dur *int32
	if a.DurationSec.Valid {
		v := a.DurationSec.Int32
		dur = &v
	}
	return ActivityDTO{
		ID:          a.ID,
		LeadID:      a.LeadID,
		UserID:      userID,
		Type:        a.Type,
		Direction:   a.Direction,
		Subject:     a.Subject,
		Body:        a.Body,
		DurationSec: dur,
		Outcome:     a.Outcome,
		OccurredAt:  a.OccurredAt,
	}
}

func toTaskDTO(t db.Task) TaskDTO {
	var leadID *uuid.UUID
	if t.LeadID.Valid {
		v := uuid.UUID(t.LeadID.Bytes)
		leadID = &v
	}
	var assigneeID *uuid.UUID
	if t.AssigneeID.Valid {
		v := uuid.UUID(t.AssigneeID.Bytes)
		assigneeID = &v
	}
	var dueAt *time.Time
	if t.DueAt.Valid {
		v := t.DueAt.Time
		dueAt = &v
	}
	var completedAt *time.Time
	if t.CompletedAt.Valid {
		v := t.CompletedAt.Time
		completedAt = &v
	}
	return TaskDTO{
		ID:          t.ID,
		LeadID:      leadID,
		AssigneeID:  assigneeID,
		Title:       t.Title,
		DueAt:       dueAt,
		CompletedAt: completedAt,
	}
}
