package tracking

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/logger"
	"github.com/redis/go-redis/v9"
)

// IngestHandler serves POST /v1/events for batched Browser SDK events.
type IngestHandler struct {
	rdb        *redis.Client
	ipHashSalt string
	appVersion string
}

// NewIngestHandler creates an IngestHandler pushing validated events to Redis Streams.
func NewIngestHandler(rdb *redis.Client, ipHashSalt, appVersion string) *IngestHandler {
	return &IngestHandler{rdb: rdb, ipHashSalt: ipHashSalt, appVersion: appVersion}
}

// IngestBatch handles POST /v1/events, validates the batch, enriches server fields,
// enqueues onto Redis Stream, and returns 202 Accepted.
func (h *IngestHandler) IngestBatch(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}

	var req struct {
		Events []Event `json:"events"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid event batch payload.")
		return
	}
	if len(req.Events) == 0 || len(req.Events) > 200 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Batch must contain 1 to 200 events.")
		return
	}

	if h.rdb == nil {
		httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
			"accepted": 0,
			"status":   "redis_unavailable",
		})
		return
	}

	now := time.Now().UTC()
	ipHash := httpx.HashIP(r, h.ipHashSalt)
	pipe := h.rdb.Pipeline()

	for _, ev := range req.Events {
		if err := ev.Validate(); err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
			return
		}
		if ev.TsClient.IsZero() {
			ev.TsClient = now
		}
		if ev.Props == nil {
			ev.Props = map[string]any{}
		}
		enriched := EnrichedEvent{
			Event:      ev,
			TsServer:   now,
			TenantID:   p.TenantID,
			UserID:     p.UserID,
			IPHash:     ipHash,
			AppVersion: h.appVersion,
		}
		payload, err := json.Marshal(enriched)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to serialize event.")
			return
		}
		pipe.XAdd(r.Context(), &redis.XAddArgs{
			Stream: StreamName,
			MaxLen: 1_000_000,
			Approx: true,
			Values: map[string]any{"payload": string(payload)},
		})
	}

	if _, err := pipe.Exec(r.Context()); err != nil {
		logger.FromContext(r.Context()).Error("redis XADD batch failed", "err", err)
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Event stream unavailable.")
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"accepted": len(req.Events),
	})
}
