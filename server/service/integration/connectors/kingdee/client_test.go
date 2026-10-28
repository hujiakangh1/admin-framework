package kingdee

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
)

func TestConnectionDoesNotTreatNonemptyURLAsSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"LoginResultType":0,"Message":"password=private-value"}`)
	}))
	defer server.Close()
	client := NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: server.URL}, server.Client())
	err := client.TestConnection(context.Background())
	require.Error(t, err)
	require.NotContains(t, err.Error(), "private-value")
}
