package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHealthlessRouterRegistersConfigListRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	group := r.Group("")
	api := &KingdeeLingxingApi{}
	api.RegisterTestRoutes(group)

	req := httptest.NewRequest(http.MethodGet, "/integration/kingdeeLingxing/configList", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.NotEqual(t, http.StatusNotFound, w.Code)
}
