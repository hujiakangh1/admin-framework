package kingdee

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

// recordingServer answers logins and queries and records every path it gets.
func recordingServer(t *testing.T) (*httptest.Server, func() []string) {
	var mu sync.Mutex
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if strings.Contains(r.URL.Path, "AuthService.") {
			http.SetCookie(w, &http.Cookie{Name: sessionCookieName, Value: "s1"})
			_, _ = w.Write([]byte(`{"LoginResultType":1}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(server.Close)
	return server, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, paths...)
	}
}

func readOnlyClient(server *httptest.Server) *ReadOnly {
	return NewReadOnly(integrationModel.KingdeeLingxingConfig{BaseURL: server.URL + "/K3Cloud", AccountID: "acct", AppKey: "app-1"},
		server.Client(), transport.Credentials{Username: "user", AppSecret: "secret-value"})
}

func TestReadOnlyQueries(t *testing.T) {
	server, paths := recordingServer(t)
	rows, err := readOnlyClient(server).Query(context.Background(), BillQuery{FormID: "PRD_MO", FieldKeys: "FBillNo", OrderString: "FBillNo ASC"})
	require.NoError(t, err)
	require.Empty(t, rows)
	require.Equal(t, []string{
		"/K3Cloud/Kingdee.BOS.WebApi.ServicesStub.AuthService.LoginByAppSecret.common.kdsvc",
		"/K3Cloud/Kingdee.BOS.WebApi.ServicesStub.DynamicFormService.ExecuteBillQuery.common.kdsvc",
	}, paths())
}

// Even code that gets hold of the full client inside cannot write.
func TestReadOnlyNeverSendsWrites(t *testing.T) {
	ctx := context.Background()
	server, paths := recordingServer(t)
	client := readOnlyClient(server).client
	require.NoError(t, client.TestConnection(ctx))
	for _, service := range []string{"Save", "BatchSave", "Draft", "Submit", "Audit", "UnAudit", "Delete", "Push", "ExcuteOperation", "CancelAssign", "View"} {
		_, err := client.invoke(ctx, service, "test", map[string]any{})
		require.Error(t, err, service)
	}
	require.Len(t, paths(), 1, "only the login may arrive")
}

func TestReadOnlyRefusesOtherRequests(t *testing.T) {
	const query = "/K3Cloud/Kingdee.BOS.WebApi.ServicesStub.DynamicFormService.ExecuteBillQuery.common.kdsvc"
	server, paths := recordingServer(t)
	client := readOnlyClient(server).client.httpClient
	for _, one := range []struct{ method, path string }{
		{http.MethodGet, query},
		{http.MethodPost, query + "/Save"},
		{http.MethodPost, "/K3Cloud/x.ExecuteBillQuery.common.kdsvc"},
		{http.MethodPost, "/K3Cloud/Kingdee.BOS.WebApi.ServicesStub.DynamicFormService.Save.common.kdsvc?x=" + query},
	} {
		request, err := http.NewRequest(one.method, server.URL+one.path, nil)
		require.NoError(t, err)
		_, err = client.Do(request)
		require.ErrorIs(t, err, ErrReadOnly, one.path)
	}
	require.Empty(t, paths())
}
