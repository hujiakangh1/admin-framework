package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestOperationRecordWithoutBodyKeepsSensitiveBodiesOutOfAuditRows(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&system.SysOperationRecord{}))

	previousDB := global.GVA_DB
	previousLog := global.GVA_LOG
	global.GVA_DB = db
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB = previousDB
		global.GVA_LOG = previousLog
	})

	router := gin.New()
	router.Use(OperationRecordWithoutBody())
	router.POST("/private/blog", func(c *gin.Context) {
		var request struct {
			Content string `json:"content"`
			Email   string `json:"email"`
		}
		require.NoError(t, c.ShouldBindJSON(&request))
		require.Equal(t, "secret-markdown", request.Content)
		require.Equal(t, "private@example.test", request.Email)
		time.Sleep(time.Millisecond)
		c.Error(errors.New("private audit error: secret-markdown private@example.test internal-case")).SetType(gin.ErrorTypePrivate)
		c.JSON(http.StatusCreated, gin.H{"result": "internal-case"})
	})

	request := httptest.NewRequest(http.MethodPost, "/private/blog", bytes.NewBufferString(`{"content":"secret-markdown","email":"private@example.test"}`))
	request.RemoteAddr = "192.0.2.1:1234"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "private-client/1.0")
	request.Header.Set("X-User-Id", "42")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusCreated, response.Code)
	var responseBody map[string]string
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &responseBody))
	require.Equal(t, "internal-case", responseBody["result"])

	var records []system.SysOperationRecord
	require.NoError(t, db.Find(&records).Error)
	require.Len(t, records, 1)
	record := records[0]
	require.Equal(t, "192.0.2.1", record.Ip)
	require.Equal(t, http.MethodPost, record.Method)
	require.Equal(t, "/private/blog", record.Path)
	require.Equal(t, "private-client/1.0", record.Agent)
	require.Equal(t, 42, record.UserID)
	require.Equal(t, "[敏感内容不记录]", record.ErrorMessage)
	require.Equal(t, http.StatusCreated, record.Status)
	require.Positive(t, record.Latency)
	require.Equal(t, "[敏感内容不记录]", record.Body)
	require.Equal(t, "[敏感内容不记录]", record.Resp)

	persisted, err := json.Marshal(record)
	require.NoError(t, err)
	for _, sensitiveValue := range []string{"secret-markdown", "private@example.test", "internal-case"} {
		require.NotContains(t, string(persisted), sensitiveValue)
	}
}
