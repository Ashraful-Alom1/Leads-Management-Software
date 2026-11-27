package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/big"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/platform/config"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/logger"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
	"github.com/leadpulse/leadpulse/internal/tracking"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg := config.Load()
	log := logger.New(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("worker failed to connect postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Error("worker failed to connect redis", "err", err)
		os.Exit(1)
	}
	defer func() { _ = rdb.Close() }()

	consumer := tracking.NewConsumer(rdb, pool, log, "worker-1")

	go func() {
		if err := consumer.Run(ctx); err != nil {
			log.Error("tracking consumer exited", "err", err)
		}
	}()

	// Periodic reward attribution loop for RL/bandit feedback (Backend Schema.md §7-8).
	go runRewardAttributionLoop(ctx, pool, cfg.DatabaseMigrateURL, log)

	log.Info("worker started", "redis", cfg.RedisAddr)
	<-ctx.Done()
	log.Info("worker shutting down")
}

func runRewardAttributionLoop(ctx context.Context, appPool *pgxpool.Pool, migrateDSN string, log *slog.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	adminPool, err := pgxpool.New(ctx, migrateDSN)
	if err != nil {
		log.Warn("reward attribution disabled: admin pool connect failed", "err", err)
		return
	}
	defer adminPool.Close()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			attributeTenantRewards(ctx, adminPool, appPool, log)
		}
	}
}

func attributeTenantRewards(ctx context.Context, adminPool, appPool *pgxpool.Pool, _ *slog.Logger) {
	rows, err := adminPool.Query(ctx, "SELECT id FROM tenants")
	if err != nil {
		return
	}
	defer rows.Close()

	var tenantIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err == nil {
			tenantIDs = append(tenantIDs, id)
		}
	}

	for _, tid := range tenantIDs {
		_ = tx.RunInTenantTx(ctx, appPool, tid, func(pgtx pgx.Tx) error {
			q := db.New(pgtx)
			pending, err := q.ListPendingRewardDecisions(ctx)
			if err != nil {
				return err
			}
			for _, d := range pending {
				if !d.LeadID.Valid || !d.Response.Valid {
					continue
				}
				var rewardType string
				var rewardVal int64
				switch d.Response.String {
				case "accepted":
					rewardType = "suggestion_accepted"
					rewardVal = 1
				case "edited":
					rewardType = "suggestion_edited"
					rewardVal = 1
				case "dismissed":
					rewardType = "suggestion_dismissed"
					rewardVal = 0
				default:
					continue
				}
				outID, _ := uuid.NewV7()
				if outID == uuid.Nil {
					outID = uuid.New()
				}
				_, _ = q.InsertAIOutcome(ctx, db.InsertAIOutcomeParams{
					ID:          outID,
					DecisionID:  d.DecisionID,
					TenantID:    tid,
					RewardType:  rewardType,
					RewardValue: pgtype.Numeric{Int: big.NewInt(rewardVal), Exp: 0, Valid: true},
				})
			}

			// Autonomous PulseAgent SLA Watchdog: emit urgent notification when unresponded enterprise leads breach SLA.
			if breached, bErr := q.ListSLABreachedLeads(ctx); bErr == nil {
				for _, l := range breached {
					if !l.OwnerID.Valid || !l.SlaDueAt.Valid || l.SlaDueAt.Time.After(time.Now().UTC()) {
						continue
					}
					ownerID := uuid.UUID(l.OwnerID.Bytes)
					var recentCount int64
					_ = pgtx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE entity_id = $1 AND created_at > now() - interval '6 hours'`, l.ID).Scan(&recentCount)
					if recentCount > 0 {
						continue
					}
					nid, _ := uuid.NewV7()
					if nid == uuid.Nil {
						nid = uuid.New()
					}
					_, _ = q.CreateNotification(ctx, db.CreateNotificationParams{
						ID:         nid,
						TenantID:   tid,
						UserID:     ownerID,
						Title:      "SLA Breach Alert",
						Body:       fmt.Sprintf("%s %s (%s) exceeded initial response SLA.", l.FirstName, l.LastName, l.Company),
						EntityType: "lead",
						EntityID:   pgtype.UUID{Bytes: l.ID, Valid: true},
					})
				}
			}
			return nil
		})
	}
}
