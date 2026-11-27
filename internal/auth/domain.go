package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Role represents a user's authorization role inside a tenant.
type Role string

const (
	RoleRep     Role = "rep"
	RoleManager Role = "manager"
	RoleAdmin   Role = "admin"
	RoleExec    Role = "exec"
)

// Permission represents an application capability enforced by RBAC.
type Permission string

const (
	PermViewOwnLeads       Permission = "leads:view_own"
	PermViewTeamLeads      Permission = "leads:view_team"
	PermViewTenantLeads    Permission = "leads:view_tenant"
	PermEditLeads          Permission = "leads:edit"
	PermReassignLeads      Permission = "leads:reassign"
	PermViewOwnTracking    Permission = "tracking:view_own"
	PermViewTeamTracking   Permission = "tracking:view_team"
	PermViewTenantTracking Permission = "tracking:view_tenant"
	PermConfigurePipelines Permission = "pipelines:configure"
	PermExportData         Permission = "data:export"
	PermViewAudit          Permission = "audit:view"
)

var rolePermissions = map[Role]map[Permission]bool{
	RoleRep: {
		PermViewOwnLeads:    true,
		PermEditLeads:       true,
		PermViewOwnTracking: true,
	},
	RoleManager: {
		PermViewOwnLeads:     true,
		PermViewTeamLeads:    true,
		PermEditLeads:        true,
		PermReassignLeads:    true,
		PermViewOwnTracking:  true,
		PermViewTeamTracking: true,
		PermExportData:       true,
	},
	RoleAdmin: {
		PermViewOwnLeads:       true,
		PermViewTeamLeads:      true,
		PermViewTenantLeads:    true,
		PermEditLeads:          true,
		PermReassignLeads:      true,
		PermViewOwnTracking:    true,
		PermViewTeamTracking:   true,
		PermViewTenantTracking: true,
		PermConfigurePipelines: true,
		PermExportData:         true,
		PermViewAudit:          true,
	},
	RoleExec: {
		PermViewOwnLeads:    true,
		PermViewTeamLeads:   true,
		PermViewTenantLeads: true,
		PermViewOwnTracking: true,
	},
}

// Allows returns true when role grants perm.
func Allows(role Role, perm Permission) bool {
	perms, ok := rolePermissions[role]
	if !ok {
		return false
	}
	return perms[perm]
}

// Principal is the authenticated, DB-backed user attached to request contexts.
type Principal struct {
	UserID                 uuid.UUID
	TenantID               uuid.UUID
	Role                   Role
	TeamIDs                []uuid.UUID
	FirebaseUID            string
	Email                  string
	FullName               string
	TrackingAcknowledgedAt *time.Time
	MFASatisfied           bool
}

type principalCtxKey struct{}

// WithPrincipal attaches p to ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalCtxKey{}, p)
}

// PrincipalFromContext retrieves the Principal from ctx.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalCtxKey{}).(Principal)
	return p, ok
}
