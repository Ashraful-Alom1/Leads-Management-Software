package lead

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNormalizeEmailAndPhone(t *testing.T) {
	email, err := NormalizeEmail("  Alice.Smith@Acme.COM ")
	require.NoError(t, err)
	require.Equal(t, "alice.smith@acme.com", email)

	_, err = NormalizeEmail("not-an-email")
	require.ErrorIs(t, err, ErrBadInput)

	require.Equal(t, "+15551234567", NormalizePhone("+1 (555) 123-4567"))
	require.Equal(t, "5551234567", NormalizePhone("555-123-4567"))
}

func TestCursorRoundTrip(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Nanosecond)
	id := uuid.New()
	token := encodeCursor(now, id)
	gotTS, gotID, err := decodeCursor(token)
	require.NoError(t, err)
	require.Equal(t, now, gotTS)
	require.Equal(t, id, gotID)
}
