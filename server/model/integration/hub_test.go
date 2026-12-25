package integration

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHubKeyHashIsExact(t *testing.T) {
	seen := map[string]bool{}
	for _, parts := range [][]string{{"f", "E1"}, {"f", "e1"}, {"f", "E1 "}, {"fE", "1"}} {
		hash := HubKeyHash(parts...)
		require.Len(t, hash, 64)
		require.Equal(t, hash, HubKeyHash(parts...))
		require.False(t, seen[hash], "%q", parts)
		seen[hash] = true
	}
}

func TestHubTaskJSONHidesPayload(t *testing.T) {
	encoded, err := json.Marshal(HubTask{BizKey: "E1", PayloadEncrypted: "hidden-1", PayloadHash: "hidden-2", LeaseToken: "hidden-3", KeyHash: "hidden-4"})
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"bizKey":"E1"`)
	require.NotContains(t, string(encoded), "hidden")
}
