package example

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	claims "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestChunkAPIRejectsOversizedRequestBeforeParsing(t *testing.T) {
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("claims", &claims.CustomClaims{BaseClaims: claims.BaseClaims{ID: 7}}) })
	api := &FileUploadAndDownloadApi{}
	router.POST("/chunk", api.BreakpointContinue)
	req := httptest.NewRequest(http.MethodPost, "/chunk", bytes.NewBufferString("ignored"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=test")
	req.ContentLength = utils.DefaultChunkMaxSize + (1 << 20) + 1
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	require.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
}
