package tx

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type dbtxKey struct{}

// WithTx attaches an active pgx.Tx to the request context.
func WithTx(ctx context.Context, t pgx.Tx) context.Context {
	return context.WithValue(ctx, dbtxKey{}, t)
}

// FromContext returns the active pgx.Tx from context, if present.
func FromContext(ctx context.Context) (pgx.Tx, bool) {
	t, ok := ctx.Value(dbtxKey{}).(pgx.Tx)
	return t, ok
}

// RunInTenantTx executes fn inside a PostgreSQL transaction with app.tenant_id set locally for RLS.
func RunInTenantTx(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, fn func(pgx.Tx) error) error {
	t, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tenant tx: %w", err)
	}
	defer func() {
		_ = t.Rollback(ctx)
	}()

	if _, err := t.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
		return fmt.Errorf("set app.tenant_id: %w", err)
	}
	if err := fn(t); err != nil {
		return err
	}
	if err := t.Commit(ctx); err != nil {
		return fmt.Errorf("commit tenant tx: %w", err)
	}
	return nil
}

// RunInFirebaseLookupTx executes fn inside a transaction scoped strictly to a single verified firebase_uid.
func RunInFirebaseLookupTx(ctx context.Context, pool *pgxpool.Pool, firebaseUID string, fn func(pgx.Tx) error) error {
	t, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin lookup tx: %w", err)
	}
	defer func() {
		_ = t.Rollback(ctx)
	}()

	if _, err := t.Exec(ctx, "SELECT set_config('app.firebase_uid', $1, true)", firebaseUID); err != nil {
		return fmt.Errorf("set app.firebase_uid: %w", err)
	}
	if err := fn(t); err != nil {
		return err
	}
	if err := t.Commit(ctx); err != nil {
		return fmt.Errorf("commit lookup tx: %w", err)
	}
	return nil
}
