package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type stubVerifier struct {
	tok VerifiedToken
	err error
}

func (s stubVerifier) VerifyIDToken(context.Context, string) (VerifiedToken, error) {
	return s.tok, s.err
}

func (s stubVerifier) VerifyIDTokenAndCheckRevoked(context.Context, string) (VerifiedToken, error) {
	return s.tok, s.err
}

type stubLoader struct {
	p      Principal
	active bool
	err    error
}

func (s stubLoader) LoadByFirebaseUID(context.Context, VerifiedToken) (Principal, bool, error) {
	return s.p, s.active, s.err
}

func TestRBACPermissions(t *testing.T) {
	require.True(t, Allows(RoleRep, PermViewOwnLeads))
	require.False(t, Allows(RoleRep, PermViewTeamLeads))
	require.False(t, Allows(RoleRep, PermReassignLeads))
	require.False(t, Allows(RoleRep, PermConfigurePipelines))

	require.True(t, Allows(RoleManager, PermViewTeamLeads))
	require.True(t, Allows(RoleManager, PermReassignLeads))
	require.True(t, Allows(RoleManager, PermViewTeamTracking))
	require.False(t, Allows(RoleManager, PermConfigurePipelines))
	require.False(t, Allows(RoleManager, PermViewTenantTracking))

	require.True(t, Allows(RoleAdmin, PermConfigurePipelines))
	require.True(t, Allows(RoleAdmin, PermViewAudit))

	require.True(t, Allows(RoleExec, PermViewTenantLeads))
	require.False(t, Allows(RoleExec, PermReassignLeads))
	require.False(t, Allows(RoleExec, PermEditLeads))
}

func TestAuthenticateAndRequirePermission(t *testing.T) {
	tenantID := uuid.New()
	userID := uuid.New()
	mw := NewMiddleware(
		stubVerifier{tok: VerifiedToken{UID: "fb-rep-1"}},
		stubLoader{p: Principal{UserID: userID, TenantID: tenantID, Role: RoleRep}, active: true},
		nil,
	)

	h := mw.Authenticate(false)(RequirePermission(PermReassignLeads)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	// Missing token -> 401 RFC 7807
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/leads/1/assign", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	var prob map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &prob))
	require.Equal(t, float64(401), prob["status"])

	// Rep attempting manager-only reassign -> 403
	req2 := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/leads/1/assign", nil)
	req2.Header.Set("Authorization", "Bearer valid-token")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusForbidden, rec2.Code)
}
