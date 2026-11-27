package tracking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
	"github.com/redis/go-redis/v9"
)

// Consumer reads tracking events from Redis Streams in batches and persists them
// into partitioned PostgreSQL tables and daily aggregates under tenant RLS.
type Consumer struct {
	rdb          *redis.Client
	pool         *pgxpool.Pool
	log          *slog.Logger
	consumerName string
}

// NewConsumer creates a Redis Stream batch consumer for cmd/worker.
func NewConsumer(rdb *redis.Client, pool *pgxpool.Pool, log *slog.Logger, consumerName string) *Consumer {
	return &Consumer{
		rdb:          rdb,
		pool:         pool,
		log:          log,
		consumerName: consumerName,
	}
}

// EnsureGroup creates the consumer group idempotently if it does not yet exist.
func (c *Consumer) EnsureGroup(ctx context.Context) error {
	err := c.rdb.XGroupCreateMkStream(ctx, StreamName, ConsumerGroup, "0").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return fmt.Errorf("create consumer group: %w", err)
	}
	return nil
}

// Run polls Redis Streams until ctx is cancelled, batching up to 500 events or 1s flush.
func (c *Consumer) Run(ctx context.Context) error {
	if err := c.EnsureGroup(ctx); err != nil {
		return err
	}
	c.log.Info("tracking stream consumer started", "stream", StreamName, "group", ConsumerGroup)

	for {
		if ctx.Err() != nil {
			return nil
		}
		streams, err := c.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    ConsumerGroup,
			Consumer: c.consumerName,
			Streams:  []string{StreamName, ">"},
			Count:    500,
			Block:    1 * time.Second,
		}).Result()
		if err != nil {
			if errors.Is(err, redis.Nil) || ctx.Err() != nil {
				continue
			}
			c.log.Warn("redis XREADGROUP error", "err", err)
			time.Sleep(time.Second)
			continue
		}

		for _, s := range streams {
			if len(s.Messages) == 0 {
				continue
			}
			if err := c.ProcessBatch(ctx, s.Messages); err != nil {
				c.log.Error("failed processing event batch", "err", err, "count", len(s.Messages))
			}
		}
	}
}

// ProcessBatch decodes, inserts idempotently per tenant under RLS, updates daily aggregates, and ACKs.
func (c *Consumer) ProcessBatch(ctx context.Context, msgs []redis.XMessage) error {
	byTenant := make(map[uuid.UUID][]EnrichedEvent)
	ackIDs := make([]string, 0, len(msgs))

	for _, msg := range msgs {
		ackIDs = append(ackIDs, msg.ID)
		raw, ok := msg.Values["payload"].(string)
		if !ok {
			c.sendDLQ(ctx, msg.ID, "missing payload")
			continue
		}
		var ev EnrichedEvent
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			c.sendDLQ(ctx, msg.ID, "invalid json")
			continue
		}
		byTenant[ev.TenantID] = append(byTenant[ev.TenantID], ev)
	}

	for tenantID, events := range byTenant {
		if err := c.persistTenantBatch(ctx, tenantID, events); err != nil {
			return err
		}
	}

	if len(ackIDs) > 0 {
		if err := c.rdb.XAck(ctx, StreamName, ConsumerGroup, ackIDs...).Err(); err != nil {
			return fmt.Errorf("xack: %w", err)
		}
	}
	return nil
}

func (c *Consumer) persistTenantBatch(ctx context.Context, tenantID uuid.UUID, events []EnrichedEvent) error {
	return tx.RunInTenantTx(ctx, c.pool, tenantID, func(pgtx pgx.Tx) error {
		q := db.New(pgtx)

		n := len(events)
		eventIDs := make([]uuid.UUID, n)
		tenantIDs := make([]uuid.UUID, n)
		tsServers := make([]time.Time, n)
		tsClients := make([]time.Time, n)
		types := make([]string, n)
		userIDs := make([]uuid.UUID, n)
		sessionIDs := make([]uuid.UUID, n)
		entityTypes := make([]string, n)
		entityIDs := make([]uuid.UUID, n)
		ipHashes := make([]string, n)
		appVersions := make([]string, n)
		propsList := make([][]byte, n)

		type repKey struct {
			userID uuid.UUID
			day    time.Time
		}
		type repAgg struct {
			activeMS int64
			idleMS   int64
			touches  int32
			calls    int32
			emails   int32
		}
		type leadKey struct {
			leadID uuid.UUID
			day    time.Time
		}
		type leadAgg struct {
			activeMS int64
			touches  int32
			opens    int32
		}

		repMap := make(map[repKey]*repAgg)
		leadMap := make(map[leadKey]*leadAgg)

		for i, ev := range events {
			eventIDs[i] = ev.EventID
			tenantIDs[i] = ev.TenantID
			tsServers[i] = ev.TsServer.UTC()
			tsClients[i] = ev.TsClient.UTC()
			types[i] = ev.Type
			userIDs[i] = ev.UserID
			sessionIDs[i] = ev.SessionID
			if ev.Entity != nil {
				entityTypes[i] = ev.Entity.Type
				entityIDs[i] = ev.Entity.ID
			}
			ipHashes[i] = ev.IPHash
			appVersions[i] = ev.AppVersion
			rawProps, _ := json.Marshal(ev.Props)
			if len(rawProps) == 0 {
				rawProps = []byte("{}")
			}
			propsList[i] = rawProps

			day := time.Date(ev.TsServer.UTC().Year(), ev.TsServer.UTC().Month(), ev.TsServer.UTC().Day(), 0, 0, 0, 0, time.UTC)
			if ev.UserID != uuid.Nil {
				rk := repKey{userID: ev.UserID, day: day}
				agg, ok := repMap[rk]
				if !ok {
					agg = &repAgg{}
					repMap[rk] = agg
				}
				switch ev.Type {
				case "lead.heartbeat":
					act, idle := HeartbeatDurations(ev.Props)
					agg.activeMS += act
					agg.idleMS += idle
				case "lead.field_edit":
					agg.touches++
				case "call.end":
					agg.calls++
					agg.touches++
				case "email.sent":
					agg.emails++
					agg.touches++
				}
			}

			if ev.Entity != nil && ev.Entity.Type == "lead" && ev.Entity.ID != uuid.Nil {
				lk := leadKey{leadID: ev.Entity.ID, day: day}
				lagg, ok := leadMap[lk]
				if !ok {
					lagg = &leadAgg{}
					leadMap[lk] = lagg
				}
				switch ev.Type {
				case "lead.heartbeat":
					act, _ := HeartbeatDurations(ev.Props)
					lagg.activeMS += act
				case "lead.field_edit", "call.end", "email.sent":
					lagg.touches++
				case "email.open":
					lagg.opens++
				}
			}
		}

		if err := q.InsertEvents(ctx, db.InsertEventsParams{
			Column1:  eventIDs,
			Column2:  tenantIDs,
			Column3:  tsServers,
			Column4:  tsClients,
			Column5:  types,
			Column6:  userIDs,
			Column7:  sessionIDs,
			Column8:  entityTypes,
			Column9:  entityIDs,
			Column10: ipHashes,
			Column11: appVersions,
			Column12: propsList,
		}); err != nil {
			return fmt.Errorf("insert events: %w", err)
		}

		for rk, agg := range repMap {
			if agg.activeMS == 0 && agg.idleMS == 0 && agg.touches == 0 && agg.calls == 0 && agg.emails == 0 {
				continue
			}
			_ = q.UpsertRepActivityDaily(ctx, db.UpsertRepActivityDailyParams{
				TenantID:     tenantID,
				UserID:       rk.userID,
				Day:          pgtype.Date{Time: rk.day, Valid: true},
				ActiveMs:     agg.activeMS,
				IdleMs:       agg.idleMS,
				LeadsTouched: agg.touches,
				Calls:        agg.calls,
				Emails:       agg.emails,
			})
		}

		for lk, lagg := range leadMap {
			if lagg.activeMS == 0 && lagg.touches == 0 && lagg.opens == 0 {
				continue
			}
			_ = q.UpsertLeadEngagementDaily(ctx, db.UpsertLeadEngagementDailyParams{
				TenantID:    tenantID,
				LeadID:      lk.leadID,
				Day:         pgtype.Date{Time: lk.day, Valid: true},
				RepActiveMs: lagg.activeMS,
				RepTouches:  lagg.touches,
				EmailOpens:  lagg.opens,
			})
		}

		return nil
	})
}

func (c *Consumer) sendDLQ(ctx context.Context, msgID, reason string) {
	_ = c.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: DLQStreamName,
		MaxLen: 100_000,
		Approx: true,
		Values: map[string]any{"msg_id": msgID, "reason": reason},
	}).Err()
}
