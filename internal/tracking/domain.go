package tracking

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	// StreamName is the Redis Stream key for tracking event ingestion.
	StreamName = "leadpulse:events"
	// DLQStreamName holds batches that failed persistence after retries.
	DLQStreamName = "leadpulse:events:dlq"
	// ConsumerGroup is the Redis consumer group name used by cmd/worker.
	ConsumerGroup = "leadpulse-workers"
	// MaxHeartbeatMS caps a single heartbeat's active time at 20 seconds per TRD §6 & database.md §5.
	MaxHeartbeatMS int64 = 20_000
)

var allowedEventTypes = map[string]bool{
	"lead.view":           true,
	"lead.heartbeat":      true,
	"lead.field_edit":     true,
	"call.end":            true,
	"email.sent":          true,
	"email.open":          true,
	"page.view":           true,
	"search":              true,
	"suggestion.shown":    true,
	"suggestion.accepted": true,
}

// EntityRef identifies the CRM entity associated with a tracking event.
type EntityRef struct {
	Type string    `json:"type"`
	ID   uuid.UUID `json:"id"`
}

// Event matches the client Browser SDK event contract in Backend Schema.md §5-6.
type Event struct {
	EventID   uuid.UUID      `json:"event_id"`
	Type      string         `json:"type"`
	TsClient  time.Time      `json:"ts_client"`
	SessionID uuid.UUID      `json:"session_id"`
	Entity    *EntityRef     `json:"entity,omitempty"`
	Props     map[string]any `json:"props"`
}

// EnrichedEvent adds server-trusted metadata before writing to Redis Stream.
type EnrichedEvent struct {
	Event
	TsServer   time.Time `json:"ts_server"`
	TenantID   uuid.UUID `json:"tenant_id"`
	UserID     uuid.UUID `json:"user_id"`
	IPHash     string    `json:"ip_hash"`
	AppVersion string    `json:"app_version"`
}

// Validate checks required fields and event type allow-list.
func (e Event) Validate() error {
	if e.EventID == uuid.Nil {
		return errors.New("event_id is required")
	}
	if !allowedEventTypes[e.Type] {
		return errors.New("unsupported event type")
	}
	if e.SessionID == uuid.Nil {
		return errors.New("session_id is required")
	}
	return nil
}

// HeartbeatDurations computes (activeMS, idleMS) for a lead.heartbeat event, capped at 20s.
func HeartbeatDurations(props map[string]any) (int64, int64) {
	intervalMS := int64(15_000)
	if raw, ok := props["interval_ms"]; ok {
		switch v := raw.(type) {
		case float64:
			if v > 0 {
				intervalMS = int64(v)
			}
		case int64:
			if v > 0 {
				intervalMS = v
			}
		case int:
			if v > 0 {
				intervalMS = int64(v)
			}
		}
	}
	if intervalMS > MaxHeartbeatMS {
		intervalMS = MaxHeartbeatMS
	}
	if active, ok := props["active"].(bool); ok && active {
		return intervalMS, 0
	}
	return 0, intervalMS
}
