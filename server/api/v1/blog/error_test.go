package blog

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestPrivateErrorsDoNotExposeDatabaseConnectionDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	reply(c, nil, errors.New("dial tcp private-db.example.test:3306: connection refused"), false)
	require.NotContains(t, w.Body.String(), "private-db")
	require.Contains(t, w.Body.String(), "操作失败，请重试")
}
