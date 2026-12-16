package lingxing

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSignMatchesReferenceVector(t *testing.T) {
	got, err := sign(map[string]any{
		"app_key": "ak_test12345678x", "access_token": "tok-1", "timestamp": int64(1700000000),
		"offset": 0, "length": 1000, "order_status": []string{"Shipped"}, "date_type": 2,
		"start_date": "2026-12-01 00:00:00", "end_date": "2026-12-02 00:00:00",
		"sid_list": nil, "note": "",
	}, "ak_test12345678x")
	require.NoError(t, err)
	// Computed offline with the lingxingapi 2.1.8 generate_sign algorithm
	// (canonical MD5 = 1283ACF3A6971817EFCFC158A120846D).
	require.Equal(t, "HckjBnVwI9SuNpIO4O8bbJfMvkSnODaNVb/cawRqHgQ70PBBp35hx+4opVyb4Hac", got)
}

func TestSignRejectsBadAppIDLength(t *testing.T) {
	_, err := sign(map[string]any{"a": "b"}, "short")
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "configuration_error:"), err.Error())
	require.NotContains(t, err.Error(), "short")
}
