package example

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	claims "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestLimitUploadBodyRejectsUnknownLengthOverflow(t *testing.T) {
	router := gin.New()
	router.POST("/upload", func(c *gin.Context) {
		if !LimitUploadBody(c, 8) {
			return
		}
		_, err := io.Copy(io.Discard, c.Request.Body)
		if err != nil {
			uploadBodyError(c, err)
			return
		}
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewBufferString("123456789"))
	req.ContentLength = -1
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	require.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
}

func TestUploadAPIRegistersFileAndRejectsSpoofedImage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "api.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ExaFileUploadAndDownload{}, &model.ExaAttachmentReference{}))
	oldDB, oldConfig := global.GVA_DB, global.GVA_CONFIG
	global.GVA_DB = db
	global.GVA_CONFIG.System.OssType = "local"
	global.GVA_CONFIG.Local.StorePath = filepath.Join(t.TempDir(), "public")
	global.GVA_CONFIG.Local.PrivatePath = filepath.Join(t.TempDir(), "private")
	global.GVA_CONFIG.Local.Path = "uploads/file"
	t.Cleanup(func() { global.GVA_DB, global.GVA_CONFIG = oldDB, oldConfig; raw, _ := db.DB(); raw.Close() })
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("claims", &claims.CustomClaims{BaseClaims: claims.BaseClaims{ID: 7}}) })
	api := &FileUploadAndDownloadApi{}
	router.POST("/upload", api.UploadFile)
	requestUpload := func(content []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", "image.png")
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
		require.NoError(t, writer.WriteField("scene", "image"))
		require.NoError(t, writer.WriteField("temporary", "true"))
		require.NoError(t, writer.Close())
		req := httptest.NewRequest(http.MethodPost, "/upload?noSave=1", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	response := requestUpload([]byte("<script>alert(1)</script>"))
	var rejected struct {
		Code int `json:"code"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &rejected))
	require.NotZero(t, rejected.Code)
	var count int64
	require.NoError(t, db.Model(&model.ExaFileUploadAndDownload{}).Count(&count).Error)
	require.Zero(t, count)
	var content bytes.Buffer
	require.NoError(t, png.Encode(&content, image.NewRGBA(image.Rect(0, 0, 8, 8))))
	response = requestUpload(content.Bytes())
	var result struct {
		Code int `json:"code"`
		Data struct {
			File model.ExaFileUploadAndDownload `json:"file"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	require.Zero(t, result.Code, response.Body.String())
	require.NotZero(t, result.Data.File.ID)
	require.Equal(t, result.Data.File.ID, result.Data.File.FileID)
	require.Equal(t, "temporary", result.Data.File.Status)
	require.Equal(t, uint(7), result.Data.File.OwnerID)
	require.NoError(t, db.Model(&model.ExaFileUploadAndDownload{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestUploadAndListReportOutdatedSchema(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "legacy.db")), &gorm.Config{})
	require.NoError(t, err)
	// Table shape before managed attachments: a skipped production migration.
	require.NoError(t, db.Exec("CREATE TABLE exa_file_upload_and_downloads (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at DATETIME, updated_at DATETIME, deleted_at DATETIME, name TEXT, class_id INTEGER DEFAULT 0, url TEXT, tag TEXT, `key` TEXT)").Error)
	oldDB, oldConfig, oldLog := global.GVA_DB, global.GVA_CONFIG, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	global.GVA_CONFIG.System.OssType = "local"
	global.GVA_CONFIG.Local.StorePath = filepath.Join(t.TempDir(), "public")
	global.GVA_CONFIG.Local.PrivatePath = filepath.Join(t.TempDir(), "private")
	global.GVA_CONFIG.Local.Path = "uploads/file"
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_CONFIG, global.GVA_LOG = oldDB, oldConfig, oldLog
		raw, _ := db.DB()
		raw.Close()
	})
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("claims", &claims.CustomClaims{BaseClaims: claims.BaseClaims{ID: 7}}) })
	api := &FileUploadAndDownloadApi{}
	router.POST("/upload", api.UploadFile)
	router.POST("/getFileList", api.GetFileList)
	decode := func(response *httptest.ResponseRecorder) (int, string) {
		var body struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
		return body.Code, body.Msg
	}

	var image bytes.Buffer
	require.NoError(t, png.Encode(&image, image0()))
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "photo.png")
	require.NoError(t, err)
	_, err = part.Write(image.Bytes())
	require.NoError(t, err)
	require.NoError(t, writer.WriteField("scene", "image"))
	require.NoError(t, writer.Close())
	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	code, msg := decode(response)
	require.NotZero(t, code)
	require.Equal(t, schemaOutdatedMessage, msg)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/getFileList", bytes.NewBufferString(`{"page":1,"pageSize":10}`)))
	code, msg = decode(response)
	require.NotZero(t, code)
	require.Equal(t, schemaOutdatedMessage, msg)
}

func image0() image.Image { return image.NewRGBA(image.Rect(0, 0, 4, 4)) }
