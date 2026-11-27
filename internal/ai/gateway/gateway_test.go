package gateway

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactPII(t *testing.T) {
	raw := "Contact Alice at alice@acme.com or +1 (555) 123-4567 about the enterprise plan."
	out := RedactPII(raw)
	require.NotContains(t, out, "alice@acme.com")
	require.NotContains(t, out, "123-4567")
	require.Contains(t, out, "[REDACTED_EMAIL]")
	require.Contains(t, out, "[REDACTED_PHONE]")
}
