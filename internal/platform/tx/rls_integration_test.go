package tx_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
	"github.com/stretchr/testify/require"
)

// TestRLSCrossTenantIsolation proves Tenant A cannot see Tenant B rows via Postgres RLS.
// Requires TEST_DATABASE_URL pointing to a migrated PostgreSQL using the non-superuser app role.
func TestRLSCrossTenantIsolation(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping live Postgres RLS isolation test")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()

	tenantA := uuid.MustParse("01930000-0000-7000-8000-000000000001")
	tenantB := uuid.New()

	var countA int
	err = tx.RunInTenantTx(ctx, pool, tenantA, func(pgtx pgx.Tx) error {
		return pgtx.QueryRow(ctx, "SELECT count(*) FROM leads WHERE deleted_at IS NULL").Scan(&countA)
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, countA, 1, "tenant A must see its seeded leads")

	var countB int
	err = tx.RunInTenantTx(ctx, pool, tenantB, func(pgtx pgx.Tx) error {
		return pgtx.QueryRow(ctx, "SELECT count(*) FROM leads WHERE deleted_at IS NULL").Scan(&countB)
	})
	require.NoError(t, err)
	require.Equal(t, 0, countB, "tenant B must see zero rows belonging to tenant A")
}
