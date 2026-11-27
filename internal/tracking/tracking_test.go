package tracking

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestEventValidationAndHeartbeatCap(t *testing.T) {
	ev := Event{
		EventID:   uuid.New(),
		Type:      "lead.heartbeat",
		TsClient:  time.Now().UTC(),
		SessionID: uuid.New(),
		Props:     map[string]any{"active": true, "interval_ms": float64(45000)},
	}
	require.NoError(t, ev.Validate())

	act, idle := HeartbeatDurations(ev.Props)
	require.Equal(t, int64(20_000), act, "active heartbeat must be capped at 20s")
	require.Equal(t, int64(0), idle)

	act2, idle2 := HeartbeatDurations(map[string]any{"active": false, "interval_ms": 15000})
	require.Equal(t, int64(0), act2)
	require.Equal(t, int64(15_000), idle2)

	bad := Event{EventID: uuid.New(), Type: "keystroke.log", SessionID: uuid.New()}
	require.Error(t, bad.Validate())
}

func TestOpenPixelReturnsGIF(t *testing.T) {
	h := &PixelHandler{}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/t/o/.gif", nil)
	rec := httptest.NewRecorder()
	h.OpenPixel(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "image/gif", rec.Header().Get("Content-Type"))
	require.NotEmpty(t, rec.Body.Bytes())
}
