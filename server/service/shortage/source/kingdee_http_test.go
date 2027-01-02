package source

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// The whole way from the configuration to the data, over HTTP.
func TestOpenedKingdeeSourceOnlyLogsInAndQueries(t *testing.T) {
	const secretKey = "0123456789abcdef0123456789abcdef"
	t.Setenv("INTEGRATION_SECRET_KEY", secretKey)
	fake := newFake(t)
	services := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		service := path.Base(r.URL.Path)
		services[service]++
		if service == "Kingdee.BOS.WebApi.ServicesStub.AuthService.LoginByAppSecret.common.kdsvc" {
			_, _ = w.Write([]byte(`{"LoginResultType":1,"KDSVCSessionId":"s1"}`))
			return
		}
		var body struct {
			Data struct {
				FormID, FieldKeys, FilterString string
				StartRow                        int
			}
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Data.StartRow > 0 {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		rows, err := fake.Query(r.Context(), kingdee.BillQuery{FormID: body.Data.FormID, FieldKeys: body.Data.FieldKeys, FilterString: body.Data.FilterString})
		if err != nil || json.NewEncoder(w).Encode(rows) != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, db.AutoMigrate(&integrationModel.KingdeeLingxingConfig{}, &integrationModel.HubAPIUsage{}))
	codec, err := integration.NewSecretCodec(secretKey)
	require.NoError(t, err)
	saved := integrationModel.KingdeeLingxingConfig{Name: "test", SystemType: integrationModel.SystemTypeKingdee, BaseURL: server.URL + "/K3Cloud", AccountID: "acct", AppKey: "app-1"}
	saved.UsernameEncrypted, err = codec.Encrypt("user")
	require.NoError(t, err)
	saved.AppSecretEncrypted, err = codec.Encrypt("secret-value")
	require.NoError(t, err)
	require.NoError(t, db.Create(&saved).Error)

	raw, err := json.Marshal(fake.fields)
	require.NoError(t, err)
	fieldFile := filepath.Join(t.TempDir(), "fields.json")
	require.NoError(t, os.WriteFile(fieldFile, raw, 0o600))

	opened, err := Open(config.Shortage{Source: "kingdee", KingdeeConfigID: saved.ID, KingdeeFields: fieldFile}, db)
	require.NoError(t, err)
	snapshot, err := opened.Load(context.Background())
	require.NoError(t, err)
	require.Len(t, snapshot.Requirements, 1)
	require.Len(t, snapshot.Purchases, 1)
	require.Len(t, services, 2, services)
	require.Equal(t, 1, services["Kingdee.BOS.WebApi.ServicesStub.AuthService.LoginByAppSecret.common.kdsvc"])
	require.Equal(t, 18, services["Kingdee.BOS.WebApi.ServicesStub.DynamicFormService.ExecuteBillQuery.common.kdsvc"]) // 9 forms, each with a last empty page
}
