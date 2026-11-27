package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// UserProfile is the API representation of the authenticated user.
type UserProfile struct {
	ID                     uuid.UUID  `json:"id"`
	TenantID               uuid.UUID  `json:"tenant_id"`
	Email                  string     `json:"email"`
	FullName               string     `json:"full_name"`
	Role                   Role       `json:"role"`
	IsActive               bool       `json:"is_active"`
	TrackingAcknowledged   bool       `json:"tracking_acknowledged"`
	TrackingAcknowledgedAt *time.Time `json:"tracking_acknowledged_at,omitempty"`
}

// UserSummary is the API representation of a tenant user for assignment/lists.
type UserSummary struct {
	ID       uuid.UUID `json:"id"`
	Email    string    `json:"email"`
	FullName string    `json:"full_name"`
	Role     Role      `json:"role"`
	IsActive bool      `json:"is_active"`
}

// SessionResponse matches POST /v1/auth/session.
type SessionResponse struct {
	User        UserProfile `json:"user"`
	FirstLogin  bool        `json:"first_login"`
	MFARequired bool        `json:"mfa_required"`
}

// Service handles auth session, profile, and user directory operations.
type Service struct {
	audit *audit.Service
}

// NewService constructs an auth Service.
func NewService(auditSvc *audit.Service) *Service {
	return &Service{audit: auditSvc}
}

// CreateSession records login activity and returns onboarding/MFA requirements.
func (s *Service) CreateSession(ctx context.Context, p Principal, ipHash string) (SessionResponse, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return SessionResponse{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	if err := q.TouchUserLastSeen(ctx, p.UserID); err != nil {
		return SessionResponse{}, fmt.Errorf("touch last seen: %w", err)
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "auth.session_created", "user", &p.UserID, ipHash, map[string]any{
		"role": string(p.Role),
	})

	u, err := q.GetUserByID(ctx, p.UserID)
	if err != nil {
		return SessionResponse{}, fmt.Errorf("get user: %w", err)
	}
	prof := toUserProfile(u)
	mfaRequired := (p.Role == RoleAdmin || p.Role == RoleManager) && !p.MFASatisfied
	return SessionResponse{
		User:        prof,
		FirstLogin:  !prof.TrackingAcknowledged,
		MFARequired: mfaRequired,
	}, nil
}

// GetMe returns the current user's profile.
func (s *Service) GetMe(ctx context.Context, p Principal) (UserProfile, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return UserProfile{}, fmt.Errorf("missing tenant tx")
	}
	u, err := db.New(pgtx).GetUserByID(ctx, p.UserID)
	if err != nil {
		return UserProfile{}, fmt.Errorf("get me: %w", err)
	}
	return toUserProfile(u), nil
}

// UpdateProfile updates the current user's full name.
func (s *Service) UpdateProfile(ctx context.Context, p Principal, fullName string) (UserProfile, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return UserProfile{}, fmt.Errorf("missing tenant tx")
	}
	u, err := db.New(pgtx).UpdateUserProfile(ctx, db.UpdateUserProfileParams{
		ID:       p.UserID,
		FullName: fullName,
	})
	if err != nil {
		return UserProfile{}, fmt.Errorf("update profile: %w", err)
	}
	return toUserProfile(u), nil
}

// AcknowledgeTracking records the rep's acknowledgment of the tracking notice.
func (s *Service) AcknowledgeTracking(ctx context.Context, p Principal, ipHash string) (UserProfile, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return UserProfile{}, fmt.Errorf("missing tenant tx")
	}
	u, err := db.New(pgtx).AcknowledgeTracking(ctx, p.UserID)
	if err != nil {
		return UserProfile{}, fmt.Errorf("acknowledge tracking: %w", err)
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "user.tracking_acknowledged", "user", &p.UserID, ipHash, nil)
	return toUserProfile(u), nil
}

// ListUsers returns all users in the current tenant.
func (s *Service) ListUsers(ctx context.Context) ([]UserSummary, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).ListUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	out := make([]UserSummary, 0, len(rows))
	for _, u := range rows {
		out = append(out, UserSummary{
			ID:       u.ID,
			Email:    u.Email,
			FullName: u.FullName,
			Role:     Role(u.Role),
			IsActive: u.IsActive,
		})
	}
	return out, nil
}

// InviteUser creates an invited user row that binds automatically on first verified Firebase login.
func (s *Service) InviteUser(ctx context.Context, p Principal, email, fullName string, role Role, ipHash string) (UserSummary, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return UserSummary{}, fmt.Errorf("missing tenant tx")
	}
	normEmail := strings.ToLower(strings.TrimSpace(email))
	if normEmail == "" {
		return UserSummary{}, fmt.Errorf("email is required")
	}
	switch role {
	case RoleRep, RoleManager, RoleAdmin, RoleExec:
	default:
		return UserSummary{}, fmt.Errorf("invalid role")
	}
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	u, err := db.New(pgtx).CreateUser(ctx, db.CreateUserParams{
		ID:          id,
		TenantID:    p.TenantID,
		FirebaseUid: "invited:" + normEmail,
		Email:       normEmail,
		FullName:    strings.TrimSpace(fullName),
		Role:        string(role),
		IsActive:    true,
	})
	if err != nil {
		return UserSummary{}, fmt.Errorf("invite user: %w", err)
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "user.invited", "user", &u.ID, ipHash, map[string]any{
		"role": string(role),
	})
	return UserSummary{
		ID:       u.ID,
		Email:    u.Email,
		FullName: u.FullName,
		Role:     Role(u.Role),
		IsActive: u.IsActive,
	}, nil
}

// UpdateUserAdmin updates a user's role and active status (admin only).
func (s *Service) UpdateUserAdmin(ctx context.Context, p Principal, targetID uuid.UUID, role Role, isActive bool, ipHash string) (UserSummary, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return UserSummary{}, fmt.Errorf("missing tenant tx")
	}
	switch role {
	case RoleRep, RoleManager, RoleAdmin, RoleExec:
	default:
		return UserSummary{}, fmt.Errorf("invalid role")
	}
	u, err := db.New(pgtx).UpdateUserAdmin(ctx, db.UpdateUserAdminParams{
		ID:       targetID,
		Role:     string(role),
		IsActive: isActive,
	})
	if err != nil {
		return UserSummary{}, fmt.Errorf("update user: %w", err)
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "user.updated_admin", "user", &targetID, ipHash, map[string]any{
		"role":      string(role),
		"is_active": isActive,
	})
	return UserSummary{
		ID:       u.ID,
		Email:    u.Email,
		FullName: u.FullName,
		Role:     Role(u.Role),
		IsActive: u.IsActive,
	}, nil
}

// TeamDTO represents a sales team and its member IDs.
type TeamDTO struct {
	ID        uuid.UUID   `json:"id"`
	Name      string      `json:"name"`
	ManagerID *uuid.UUID  `json:"manager_id,omitempty"`
	MemberIDs []uuid.UUID `json:"member_ids"`
}

// ListTeams returns teams and member mappings in the tenant.
func (s *Service) ListTeams(ctx context.Context) ([]TeamDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)
	teams, err := q.ListTeams(ctx)
	if err != nil {
		return nil, err
	}
	members, _ := q.ListAllTeamMembers(ctx)
	memberMap := make(map[uuid.UUID][]uuid.UUID)
	for _, m := range members {
		memberMap[m.TeamID] = append(memberMap[m.TeamID], m.UserID)
	}
	out := make([]TeamDTO, 0, len(teams))
	for _, t := range teams {
		var mgr *uuid.UUID
		if t.ManagerID.Valid {
			v := uuid.UUID(t.ManagerID.Bytes)
			mgr = &v
		}
		mIDs := memberMap[t.ID]
		if mIDs == nil {
			mIDs = []uuid.UUID{}
		}
		out = append(out, TeamDTO{
			ID:        t.ID,
			Name:      t.Name,
			ManagerID: mgr,
			MemberIDs: mIDs,
		})
	}
	return out, nil
}

// CreateTeam creates a sales team.
func (s *Service) CreateTeam(ctx context.Context, p Principal, name string, managerID *uuid.UUID) (TeamDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return TeamDTO{}, fmt.Errorf("missing tenant tx")
	}
	id, _ := uuid.NewV7()
	if id == uuid.Nil {
		id = uuid.New()
	}
	var mgrPG pgtype.UUID
	if managerID != nil && *managerID != uuid.Nil {
		mgrPG = pgtype.UUID{Bytes: *managerID, Valid: true}
	}
	t, err := db.New(pgtx).CreateTeam(ctx, db.CreateTeamParams{
		ID:        id,
		TenantID:  p.TenantID,
		Name:      strings.TrimSpace(name),
		ManagerID: mgrPG,
	})
	if err != nil {
		return TeamDTO{}, err
	}
	return TeamDTO{ID: t.ID, Name: t.Name, ManagerID: managerID, MemberIDs: []uuid.UUID{}}, nil
}

// AddTeamMember adds a user to a team.
func (s *Service) AddTeamMember(ctx context.Context, tenantID, teamID, userID uuid.UUID) error {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return fmt.Errorf("missing tenant tx")
	}
	return db.New(pgtx).AddTeamMember(ctx, db.AddTeamMemberParams{
		TenantID: tenantID,
		TeamID:   teamID,
		UserID:   userID,
	})
}

// TenantSettings holds tenant-level routing, SLA, AI, and retention controls.
type TenantSettings struct {
	RoutingStrategy    string  `json:"routing_strategy"`
	SLAResponseMinutes int     `json:"sla_response_minutes"`
	AIEnabled          bool    `json:"ai_enabled"`
	AIDefaultTone      string  `json:"ai_default_tone"`
	AIMonthlyBudgetUSD float64 `json:"ai_monthly_budget_usd"`
	EventRetentionDays int     `json:"event_retention_days"`
	TrackingNoticeText string  `json:"tracking_notice_text"`
}

// GetTenantSettings returns tenant configuration merged with defaults.
func (s *Service) GetTenantSettings(ctx context.Context, tenantID uuid.UUID) (TenantSettings, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return TenantSettings{}, fmt.Errorf("missing tenant tx")
	}
	t, err := db.New(pgtx).GetTenantByID(ctx, tenantID)
	if err != nil {
		return TenantSettings{}, err
	}
	cfg := TenantSettings{
		RoutingStrategy:    "round_robin",
		SLAResponseMinutes: 15,
		AIEnabled:          true,
		AIDefaultTone:      "concise",
		AIMonthlyBudgetUSD: 100,
		EventRetentionDays: 395,
		TrackingNoticeText: "In-app active work tracking only; never keystrokes, screenshots, or off-app activity.",
	}
	if len(t.Settings) > 0 {
		_ = json.Unmarshal(t.Settings, &cfg)
	}
	return cfg, nil
}

// UpdateTenantSettings persists updated tenant configuration and records an audit entry.
func (s *Service) UpdateTenantSettings(ctx context.Context, p Principal, cfg TenantSettings, ipHash string) (TenantSettings, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return TenantSettings{}, fmt.Errorf("missing tenant tx")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return TenantSettings{}, err
	}
	if _, err := db.New(pgtx).UpdateTenantSettings(ctx, db.UpdateTenantSettingsParams{
		ID:       p.TenantID,
		Settings: raw,
	}); err != nil {
		return TenantSettings{}, err
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "tenant.settings_updated", "tenant", &p.TenantID, ipHash, nil)
	return cfg, nil
}

func toUserProfile(u db.User) UserProfile {
	var ackAt *time.Time
	if u.TrackingAcknowledgedAt.Valid {
		t := u.TrackingAcknowledgedAt.Time
		ackAt = &t
	}
	return UserProfile{
		ID:                     u.ID,
		TenantID:               u.TenantID,
		Email:                  u.Email,
		FullName:               u.FullName,
		Role:                   Role(u.Role),
		IsActive:               u.IsActive,
		TrackingAcknowledged:   ackAt != nil,
		TrackingAcknowledgedAt: ackAt,
	}
}
