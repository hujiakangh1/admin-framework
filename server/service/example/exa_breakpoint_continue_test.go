package example

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/stretchr/testify/require"
)

func setupChunkUploads(t *testing.T) *FileUploadAndDownloadService {
	t.Helper()
	service := setupManagedFiles(t)
	require.NoError(t, global.GVA_DB.AutoMigrate(&model.ExaFile{}, &model.ExaFileChunk{}))
	return service
}

func TestChunkSessionOwnerIsolationAndRetry(t *testing.T) {
	service := setupChunkUploads(t)
	content := []byte("hello safe resumable attachment")
	digest := utils.MD5V(content)
	session, err := service.FindOrCreateFile(1, digest, "notes.txt", 2, "", "attachment")
	require.NoError(t, err)
	other, err := service.FindOrCreateFile(2, digest, "notes.txt", 2, "", "attachment")
	require.NoError(t, err)
	require.NotEqual(t, session.SessionID, other.SessionID)
	_, err = service.FindOrCreateFile(2, digest, "notes.txt", 2, session.SessionID, "attachment")
	require.Error(t, err)
	_, err = service.FinishChunkUpload(1, digest, "notes.txt", session.SessionID)
	require.Error(t, err)
	for index, part := range [][]byte{content[:10], content[10:]} {
		_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: digest, FileName: "notes.txt", ChunkTotal: 2, ChunkNumber: index, ChunkMd5: utils.MD5V(part), SessionID: session.SessionID}, newTestFileHeader(t, "chunk", part))
		require.NoError(t, err)
		// A transport retry replaces the same index without adding another row.
		_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: digest, FileName: "notes.txt", ChunkTotal: 2, ChunkNumber: index, ChunkMd5: utils.MD5V(part), SessionID: session.SessionID}, newTestFileHeader(t, "chunk", part))
		require.NoError(t, err)
	}
	var count int64
	require.NoError(t, global.GVA_DB.Model(&model.ExaFileChunk{}).Where("exa_file_id = ?", session.ID).Count(&count).Error)
	require.EqualValues(t, 2, count)
	_, err = service.FinishChunkUpload(2, digest, "notes.txt", session.SessionID)
	require.Error(t, err)
	var workers sync.WaitGroup
	results := make(chan model.ExaFileUploadAndDownload, 4)
	errors := make(chan error, 4)
	for worker := 0; worker < 4; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			result, finishErr := service.FinishChunkUpload(1, digest, "notes.txt", session.SessionID)
			results <- result
			errors <- finishErr
		}()
	}
	workers.Wait()
	close(results)
	close(errors)
	for finishErr := range errors {
		require.NoError(t, finishErr)
	}
	var file model.ExaFileUploadAndDownload
	for result := range results {
		if file.ID == 0 {
			file = result
		} else {
			require.Equal(t, file.ID, result.ID)
		}
	}
	retry, err := service.FinishChunkUpload(1, digest, "notes.txt", session.SessionID)
	require.NoError(t, err)
	require.Equal(t, file.ID, retry.ID)
	require.Equal(t, "private", file.Visibility)
	require.Equal(t, "temporary", file.Status)
	require.True(t, strings.HasPrefix(file.Url, "/fileUploadAndDownload/download/"))
	require.NoError(t, global.GVA_DB.Model(&model.ExaFileUploadAndDownload{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.Error(t, service.DeleteFileChunk(2, digest, "notes.txt", session.SessionID))
	require.NoError(t, service.DeleteFileChunk(1, digest, "notes.txt", session.SessionID))
	path, _, err := service.DownloadFile(file.ID, 1, false)
	require.NoError(t, err)
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, actual)
}

func TestChunkSessionRejectsOversizeAndFinalDigestMismatch(t *testing.T) {
	service := setupChunkUploads(t)
	_, err := service.FindOrCreateFile(0, strings.Repeat("a", 32), "x.txt", 1, "", "attachment")
	require.Error(t, err)
	_, err = service.FindOrCreateFile(1, "../escape", "x.txt", 1, "", "attachment")
	require.Error(t, err)
	session, err := service.FindOrCreateFile(1, utils.MD5V([]byte("expected")), "x.txt", 1, "", "attachment")
	require.NoError(t, err)
	_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: session.FileMd5, FileName: session.FileName, ChunkTotal: 1, ChunkMd5: utils.MD5V([]byte("actual")), SessionID: session.SessionID}, newTestFileHeader(t, "chunk", []byte("actual")))
	require.NoError(t, err)
	_, err = service.FinishChunkUpload(1, session.FileMd5, session.FileName, session.SessionID)
	require.Error(t, err)
	_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: session.FileMd5, FileName: session.FileName, ChunkTotal: 1, ChunkMd5: session.FileMd5, SessionID: session.SessionID}, newTestFileHeader(t, "chunk", make([]byte, utils.DefaultChunkMaxSize+1)))
	require.Error(t, err)
}

func TestChunkSessionExpiryRemovesOnlySessionFiles(t *testing.T) {
	service := setupChunkUploads(t)
	content := []byte("expires")
	session, err := service.FindOrCreateFile(1, utils.MD5V(content), "x.txt", 1, "", "attachment")
	require.NoError(t, err)
	_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: session.FileMd5, FileName: session.FileName, ChunkTotal: 1, ChunkMd5: session.FileMd5, SessionID: session.SessionID}, newTestFileHeader(t, "chunk", content))
	require.NoError(t, err)
	require.NoError(t, service.CleanupExpiredChunks(time.Now().Add(25*time.Hour)))
	var count int64
	require.NoError(t, global.GVA_DB.Model(&model.ExaFile{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestChunkSessionEnforcesAggregateSize(t *testing.T) {
	service := setupChunkUploads(t)
	global.GVA_CONFIG.Upload.Attachment.MaxSize = 8
	digest := utils.MD5V([]byte("helloworld"))
	session, err := service.FindOrCreateFile(1, digest, "x.txt", 2, "", "attachment")
	require.NoError(t, err)
	_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: digest, FileName: "x.txt", ChunkTotal: 2, ChunkNumber: 0, ChunkMd5: utils.MD5V([]byte("hello")), SessionID: session.SessionID}, newTestFileHeader(t, "chunk", []byte("hello")))
	require.NoError(t, err)
	_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: digest, FileName: "x.txt", ChunkTotal: 2, ChunkNumber: 1, ChunkMd5: utils.MD5V([]byte("world")), SessionID: session.SessionID}, newTestFileHeader(t, "chunk", []byte("world")))
	require.Error(t, err)
	_, err = service.FinishChunkUpload(1, digest, "x.txt", session.SessionID)
	require.Error(t, err)
}

func completeChunkText(t *testing.T, service *FileUploadAndDownloadService, content []byte) (model.ExaFile, model.ExaFileUploadAndDownload) {
	t.Helper()
	digest := utils.MD5V(content)
	session, err := service.FindOrCreateFile(1, digest, "retry.txt", 1, "", "attachment")
	require.NoError(t, err)
	_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: digest, FileName: "retry.txt", ChunkTotal: 1, ChunkMd5: digest, SessionID: session.SessionID}, newTestFileHeader(t, "chunk", content))
	require.NoError(t, err)
	file, err := service.FinishChunkUpload(1, digest, "retry.txt", session.SessionID)
	require.NoError(t, err)
	return session, file
}

func TestChunkSessionImplicitRetryReplacesUnavailableResult(t *testing.T) {
	for _, unavailable := range []string{"deleted", "expired", "deleting"} {
		t.Run(unavailable, func(t *testing.T) {
			service := setupChunkUploads(t)
			content := []byte("upload the same attachment again")
			previous, file := completeChunkText(t, service, content)
			switch unavailable {
			case "deleted":
				require.NoError(t, service.DeleteFileForUser(file.ID, 1))
			case "expired":
				require.NoError(t, global.GVA_DB.Model(&model.ExaFileUploadAndDownload{}).Where("id = ?", file.ID).Updates(map[string]any{"status": "temporary", "expires_at": time.Now().Add(-time.Minute)}).Error)
			case "deleting":
				require.NoError(t, global.GVA_DB.Model(&model.ExaFileUploadAndDownload{}).Where("id = ?", file.ID).Update("status", "deleting").Error)
			}
			_, err := service.FinishChunkUpload(1, previous.FileMd5, previous.FileName, previous.SessionID)
			require.Error(t, err, "explicit retries must retain the original session identity")
			replacement, err := service.FindOrCreateFile(1, previous.FileMd5, previous.FileName, 1, "", "attachment")
			require.NoError(t, err)
			require.NotEqual(t, previous.SessionID, replacement.SessionID)
			require.False(t, replacement.IsFinish)
			_, uploaded := completeChunkText(t, service, content)
			require.NotEqual(t, file.ID, uploaded.ID)
		})
	}
}

func TestChunkSessionStaleProcessingLeaseCanResumeAndFinish(t *testing.T) {
	service := setupChunkUploads(t)
	content := []byte("recover an interrupted worker")
	digest := utils.MD5V(content)
	session, err := service.FindOrCreateFile(1, digest, "retry.txt", 1, "", "attachment")
	require.NoError(t, err)
	stale := time.Now().Add(-time.Minute)
	setLease := func() {
		require.NoError(t, global.GVA_DB.Model(&model.ExaFile{}).Where("id = ?", session.ID).Updates(map[string]any{"completing": true, "processing_token": "abandoned-worker", "processing_until": stale}).Error)
	}
	setLease()
	_, err = service.ReceiveFileChunk(1, ChunkUploadRequest{FileMd5: digest, FileName: "retry.txt", ChunkTotal: 1, ChunkMd5: digest, SessionID: session.SessionID}, newTestFileHeader(t, "chunk", content))
	require.NoError(t, err)
	setLease()
	file, err := service.FinishChunkUpload(1, digest, "retry.txt", session.SessionID)
	require.NoError(t, err)
	require.NotZero(t, file.ID)
	setLease()
	require.NoError(t, service.DeleteFileChunk(1, digest, "retry.txt", session.SessionID))
}

func TestChunkProcessingLeaseRejectsOldWorkerRelease(t *testing.T) {
	service := setupChunkUploads(t)
	session, err := service.FindOrCreateFile(1, utils.MD5V([]byte("lease")), "lease.txt", 1, "", "attachment")
	require.NoError(t, err)
	firstToken, err := claimChunkProcessing(session, time.Now())
	require.NoError(t, err)
	_, err = claimChunkProcessing(session, time.Now())
	require.Error(t, err, "a live lease must reject a second worker")
	require.NoError(t, global.GVA_DB.Model(&model.ExaFile{}).Where("id = ?", session.ID).Update("processing_until", time.Now().Add(-time.Minute)).Error)
	secondToken, err := claimChunkProcessing(session, time.Now())
	require.NoError(t, err)
	require.NotEqual(t, firstToken, secondToken)
	require.NoError(t, releaseChunkProcessing(session.ID, firstToken))
	var stored model.ExaFile
	require.NoError(t, global.GVA_DB.First(&stored, session.ID).Error)
	require.True(t, stored.Completing)
	require.Equal(t, secondToken, stored.ProcessingToken)
	require.NoError(t, releaseChunkProcessing(session.ID, secondToken))
	require.NoError(t, global.GVA_DB.First(&stored, session.ID).Error)
	require.False(t, stored.Completing)
	require.Empty(t, stored.ProcessingToken)
}

func TestChunkCleanupSkipsLiveLeaseAndReclaimsStaleLease(t *testing.T) {
	service := setupChunkUploads(t)
	session, err := service.FindOrCreateFile(1, utils.MD5V([]byte("cleanup")), "cleanup.txt", 1, "", "attachment")
	require.NoError(t, err)
	now := time.Now()
	require.NoError(t, global.GVA_DB.Model(&model.ExaFile{}).Where("id = ?", session.ID).Updates(map[string]any{"updated_at": now.Add(-25 * time.Hour), "completing": true, "processing_token": "live-worker", "processing_until": now.Add(time.Minute)}).Error)
	require.NoError(t, service.CleanupExpiredChunks(now))
	var stored model.ExaFile
	require.NoError(t, global.GVA_DB.First(&stored, session.ID).Error)
	require.NoError(t, service.CleanupExpiredChunks(now.Add(2*time.Minute)))
	var count int64
	require.NoError(t, global.GVA_DB.Model(&model.ExaFile{}).Where("id = ?", session.ID).Count(&count).Error)
	require.Zero(t, count)
}
