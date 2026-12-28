package blog

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestVisitLimiter(t *testing.T) {
	limiter := NewVisitLimiter(2, time.Minute)
	now := time.Date(2026, 12, 28, 2, 0, 0, 0, time.UTC)
	require.True(t, limiter.Allow("a", now))
	require.True(t, limiter.Allow("a", now))
	require.False(t, limiter.Allow("a", now.Add(59*time.Second)))
	require.True(t, limiter.Allow("b", now.Add(59*time.Second)))
	require.True(t, limiter.Allow("a", now.Add(time.Minute)))
	require.Len(t, limiter.counts, 1, "earlier addresses are forgotten")
}
