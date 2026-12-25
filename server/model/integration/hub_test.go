package integration

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm/schema"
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

// In production a string column without a size holds only 191 characters.
func TestHubColumnsOnMySQL(t *testing.T) {
	dialector := mysql.New(mysql.Config{DefaultStringSize: 191})
	for _, model := range []any{&HubFlow{}, &HubTask{}, &HubTaskLog{}, &HubDocLink{}, &HubAPIUsage{}} {
		parsed, err := schema.Parse(model, &sync.Map{}, schema.NamingStrategy{})
		require.NoError(t, err)
		for _, field := range parsed.Fields {
			if field.DataType != schema.String {
				continue
			}
			require.NotZero(t, field.Size, "%s.%s", parsed.Table, field.DBName)
			if field.DBName == "payload_encrypted" {
				require.Equal(t, "mediumtext", dialector.DataTypeOf(field))
			}
		}
	}
}
