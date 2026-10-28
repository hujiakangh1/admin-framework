package blog

import (
	"errors"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"go.uber.org/zap"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPrivateErrorsDoNotExposeDatabaseConnectionDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	oldLog := global.GVA_LOG
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() { global.GVA_LOG = oldLog })
	failPrivateError(errors.New("dial tcp private-db.example.test:3306: connection refused"), c)
	require.NotContains(t, w.Body.String(), "private-db")
	require.Contains(t, w.Body.String(), "操作失败")
}
