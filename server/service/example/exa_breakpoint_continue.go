package example

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/flipped-aurora/gin-vue-admin/server/utils/upload"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FileUploadAndDownloadService struct{}

var FileUploadAndDownloadServiceApp = new(FileUploadAndDownloadService)
var chunkSessionMu sync.Mutex

// The server's upload processing timeout is ten minutes. A longer lease lets
// another worker recover an interrupted request without stealing a live one.
const chunkProcessingLeaseDuration = 15 * time.Minute

var errChunkProcessingBusy = errors.New("上传会话正在处理，请稍后重试")

func claimChunkProcessing(file example.ExaFile, now time.Time) (string, error) {
	return claimChunkProcessingBefore(file, now, nil)
}

func claimChunkProcessingBefore(file example.ExaFile, now time.Time, staleBefore *time.Time) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(random[:])
	query := global.GVA_DB.Model(&example.ExaFile{}).Where("id = ? AND owner_id = ? AND is_finish = ?", file.ID, file.OwnerID, file.IsFinish).
		Where("(completing = ? OR processing_until IS NULL OR processing_until <= ?)", false, now)
	if staleBefore != nil {
		query = query.Where("updated_at < ?", *staleBefore)
	}
	result := query.Updates(map[string]any{"completing": true, "processing_token": token, "processing_until": now.Add(chunkProcessingLeaseDuration), "updated_at": now})
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected != 1 {
		return "", errChunkProcessingBusy
	}
	return token, nil
}

func releaseChunkProcessing(id uint, token string) error {
	return global.GVA_DB.Model(&example.ExaFile{}).Where("id = ? AND processing_token = ?", id, token).
		Updates(map[string]any{"completing": false, "processing_token": "", "processing_until": nil}).Error
}

func checkChunkProcessing(tx *gorm.DB, id uint, token string) error {
	var current example.ExaFile
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "processing_token", "processing_until").First(&current, id).Error; err != nil {
		return err
	}
	if current.ProcessingToken != token || current.ProcessingUntil == nil || !current.ProcessingUntil.After(time.Now()) {
		return errChunkProcessingBusy
	}
	return nil
}

func (e *FileUploadAndDownloadService) completedChunkFile(session example.ExaFile, owner uint) (example.ExaFileUploadAndDownload, error) {
	if session.FileID == 0 {
		return example.ExaFileUploadAndDownload{}, ErrFileUnavailable
	}
	_, managed, err := e.DownloadFile(session.FileID, owner, false)
	if err != nil {
		return example.ExaFileUploadAndDownload{}, err
	}
	if managed.OwnerID != owner {
		return example.ExaFileUploadAndDownload{}, ErrFileAccessDenied
	}
	return managed, nil
}

type ChunkUploadRequest struct {
	FileMd5     string
	FileName    string
	ChunkMd5    string
	ChunkNumber int
	ChunkTotal  int
	SessionID   string
	Scene       string
}

func chunkStorage(scene string) (utils.ChunkStorage, error) {
	if scene == "" {
		scene = "attachment"
	}
	policy, err := upload.PolicyFor(scene)
	if err != nil {
		return utils.ChunkStorage{}, err
	}
	if global.GVA_CONFIG.Local.StorePath == "" {
		return utils.ChunkStorage{}, errors.New("未配置本地附件目录")
	}
	public, err := filepath.Abs(global.GVA_CONFIG.Local.StorePath)
	if err != nil {
		return utils.ChunkStorage{}, err
	}
	return utils.ChunkStorage{Root: filepath.Join(filepath.Dir(public), ".chunks"), MaxFileSize: policy.MaxSize, MaxChunkSize: utils.DefaultChunkMaxSize}, nil
}

// FindOrCreateFile never resolves an upload using its content digest alone.
func (e *FileUploadAndDownloadService) FindOrCreateFile(owner uint, md5, name string, total int, sessionID, scene string) (example.ExaFile, error) {
	chunkSessionMu.Lock()
	defer chunkSessionMu.Unlock()
	return e.findOrCreateChunkSession(owner, md5, name, total, sessionID, scene)
}

func (e *FileUploadAndDownloadService) findOrCreateChunkSession(owner uint, md5, name string, total int, sessionID, scene string) (file example.ExaFile, err error) {
	if owner == 0 {
		return file, ErrFileAccessDenied
	}
	storage, err := chunkStorage(scene)
	if err != nil {
		return file, err
	}
	fileLimit, _ := storage.Limits()
	if err := utils.ValidateChunkMetadata(name, md5, 0, total, fileLimit); err != nil {
		return file, err
	}
	md5 = strings.ToLower(md5)
	query := global.GVA_DB.Where("owner_id = ? AND file_md5 = ? AND file_name = ?", owner, md5, name)
	if sessionID != "" {
		if !utils.ValidChunkDigest(sessionID) {
			return file, errors.New("上传会话无效")
		}
		query = query.Where("session_id = ?", strings.ToLower(sessionID))
	} else {
		query = query.Where("chunk_total = ? AND updated_at >= ?", total, time.Now().Add(-24*time.Hour))
	}
	err = query.Order("id DESC").Preload("ExaFileChunk").First(&file).Error
	if err == nil {
		if file.ChunkTotal != total || (scene != "" && scene != file.Scene) || file.SessionID == "" || file.UpdatedAt.Before(time.Now().Add(-24*time.Hour)) {
			return example.ExaFile{}, errors.New("上传会话参数不匹配或已过期")
		}
		if sessionID == "" && file.IsFinish {
			if _, usableErr := e.completedChunkFile(file, owner); usableErr != nil {
				// Keep explicit retry identity, while an implicit upload can restart
				// when its former managed result was released or became unavailable.
				err = gorm.ErrRecordNotFound
			} else {
				return file, nil
			}
		} else {
			return file, nil
		}
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return file, err
	}
	if sessionID != "" {
		return file, ErrFileAccessDenied
	}
	if scene == "" {
		scene = "attachment"
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return file, err
	}
	file = example.ExaFile{OwnerID: owner, SessionID: hex.EncodeToString(random[:]), Scene: scene, FileName: name, FileMd5: md5, ChunkTotal: total}
	err = global.GVA_DB.Create(&file).Error
	return file, err
}

func (e *FileUploadAndDownloadService) ReceiveFileChunk(owner uint, req ChunkUploadRequest, header *multipart.FileHeader) (example.ExaFile, error) {
	chunkSessionMu.Lock()
	defer chunkSessionMu.Unlock()
	file, err := e.findOrCreateChunkSession(owner, req.FileMd5, req.FileName, req.ChunkTotal, req.SessionID, req.Scene)
	if err != nil {
		return file, err
	}
	if file.IsFinish {
		return file, errors.New("上传会话已完成或正在合并")
	}
	token, err := claimChunkProcessing(file, time.Now())
	if err != nil {
		return file, err
	}
	defer releaseChunkProcessing(file.ID, token)
	// Reload after claiming: another worker may have accepted an index between
	// the original lookup and this request acquiring the persisted claim.
	if err := global.GVA_DB.Preload("ExaFileChunk").First(&file, file.ID).Error; err != nil {
		return file, err
	}
	storage, err := chunkStorage(file.Scene)
	if err != nil {
		return file, err
	}
	fileLimit, chunkLimit := storage.Limits()
	if err := utils.ValidateChunkMetadata(req.FileName, req.FileMd5, req.ChunkNumber, req.ChunkTotal, fileLimit); err != nil {
		return file, err
	}
	if header == nil || header.Size <= 0 || header.Size > chunkLimit {
		return file, errors.New("分片大小超过限制或内容为空")
	}
	var aggregate int64
	for _, chunk := range file.ExaFileChunk {
		if chunk.FileChunkNumber != req.ChunkNumber {
			aggregate += chunk.Size
		}
	}
	if header.Size > fileLimit-aggregate {
		return file, errors.New("文件总大小超过场景限制")
	}
	f, err := header.Open()
	if err != nil {
		return file, err
	}
	defer f.Close()
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := checkChunkProcessing(tx, file.ID, token); err != nil {
			return err
		}
		// Keep the row locked while publishing this bounded disk-backed chunk,
		// so a worker whose lease was replaced cannot overwrite a newer index.
		path, size, err := storage.WriteChunk(owner, file.SessionID, file.FileName, file.FileMd5, req.ChunkNumber, file.ChunkTotal, req.ChunkMd5, f)
		if err != nil {
			return err
		}
		if size != header.Size || size > fileLimit-aggregate {
			os.Remove(path)
			return errors.New("分片实际大小不匹配")
		}
		if err := tx.Unscoped().Where("exa_file_id = ? AND file_chunk_number = ?", file.ID, req.ChunkNumber).Delete(&example.ExaFileChunk{}).Error; err != nil {
			return err
		}
		chunk := example.ExaFileChunk{ExaFileID: file.ID, FileChunkNumber: req.ChunkNumber, FileChunkPath: path, Size: size, Md5: strings.ToLower(req.ChunkMd5)}
		if err := tx.Create(&chunk).Error; err != nil {
			return err
		}
		return tx.Model(&example.ExaFile{}).Where("id = ? AND processing_token = ?", file.ID, token).Update("updated_at", time.Now()).Error
	})
	if err != nil {
		return file, err
	}
	err = global.GVA_DB.Preload("ExaFileChunk").First(&file, file.ID).Error
	return file, err
}

func loadChunkSession(owner uint, md5, name, sessionID string) (file example.ExaFile, err error) {
	if owner == 0 || !utils.ValidChunkDigest(md5) || (sessionID != "" && !utils.ValidChunkDigest(sessionID)) {
		return file, ErrFileAccessDenied
	}
	query := global.GVA_DB.Where("owner_id = ? AND file_md5 = ? AND file_name = ?", owner, strings.ToLower(md5), name)
	if sessionID != "" {
		query = query.Where("session_id = ?", strings.ToLower(sessionID))
	}
	err = query.Order("id DESC").Preload("ExaFileChunk").First(&file).Error
	if err != nil {
		return example.ExaFile{}, ErrFileAccessDenied
	}
	if file.SessionID == "" || file.UpdatedAt.Before(time.Now().Add(-24*time.Hour)) {
		return example.ExaFile{}, errors.New("上传会话已过期")
	}
	return file, nil
}

func (e *FileUploadAndDownloadService) FinishChunkUpload(owner uint, md5, name, sessionID string) (managed example.ExaFileUploadAndDownload, err error) {
	chunkSessionMu.Lock()
	defer chunkSessionMu.Unlock()
	file, err := loadChunkSession(owner, md5, name, sessionID)
	if err != nil {
		return managed, err
	}
	if file.IsFinish {
		return e.completedChunkFile(file, owner)
	}
	// A persisted claim also prevents a second application process from completing
	// the same upload concurrently. Failed attempts release the claim.
	token, err := claimChunkProcessing(file, time.Now())
	if err != nil {
		return managed, err
	}
	defer releaseChunkProcessing(file.ID, token)
	storage, err := chunkStorage(file.Scene)
	if err != nil {
		return managed, err
	}
	if len(file.ExaFileChunk) != file.ChunkTotal {
		return managed, errors.New("分片数量不完整")
	}
	seen := make(map[int]bool, file.ChunkTotal)
	for _, chunk := range file.ExaFileChunk {
		if chunk.FileChunkNumber < 0 || chunk.FileChunkNumber >= file.ChunkTotal || seen[chunk.FileChunkNumber] {
			return managed, errors.New("分片序号重复或不合法")
		}
		dir, pathErr := storage.SessionPath(owner, file.SessionID)
		if pathErr != nil {
			return managed, pathErr
		}
		info, statErr := os.Lstat(filepath.Join(dir, fmt.Sprintf("%d.chunk", chunk.FileChunkNumber)))
		if statErr != nil || chunk.Size <= 0 || info.Size() != chunk.Size {
			return managed, errors.New("分片缺失或实际大小与记录不匹配")
		}
		seen[chunk.FileChunkNumber] = true
	}
	merged, err := storage.MergeChunks(owner, file.SessionID, file.FileName, file.FileMd5, file.ChunkTotal)
	if err != nil {
		return managed, err
	}
	defer os.Remove(merged)
	header, cleanup, err := mergedFileHeader(merged, file.FileName)
	if err != nil {
		return managed, err
	}
	defer cleanup()
	managed, err = e.UploadManagedFile(header, UploadOptions{OwnerID: owner, Scene: file.Scene, Visibility: "private", Temporary: true})
	if err != nil {
		return managed, err
	}
	result := global.GVA_DB.Model(&example.ExaFile{}).Where("id = ? AND owner_id = ? AND processing_token = ? AND processing_until > ?", file.ID, owner, token, time.Now()).Updates(map[string]any{"file_id": managed.ID, "is_finish": true, "file_path": managed.Url, "completing": false, "processing_token": "", "processing_until": nil})
	if result.Error != nil || result.RowsAffected != 1 {
		cleanupErr := e.DeleteFileForUser(managed.ID, owner)
		return example.ExaFileUploadAndDownload{}, errors.Join(errors.New("合并结果登记失败"), result.Error, cleanupErr)
	}
	return managed, nil
}

// mergedFileHeader uses a file-backed multipart parser so a completed file is
// validated through exactly the same managed upload pipeline as a normal upload.
func mergedFileHeader(path, name string) (*multipart.FileHeader, func(), error) {
	input, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer input.Close()
	spool, err := os.CreateTemp(filepath.Dir(path), ".multipart-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.Remove(spool.Name())
	defer spool.Close()
	writer := multipart.NewWriter(spool)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		return nil, nil, err
	}
	if _, err = io.Copy(part, input); err != nil {
		return nil, nil, err
	}
	if err = writer.Close(); err != nil {
		return nil, nil, err
	}
	if _, err = spool.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	form, err := multipart.NewReader(spool, writer.Boundary()).ReadForm(0)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { form.RemoveAll() }
	files := form.File["file"]
	if len(files) != 1 {
		cleanup()
		return nil, nil, fmt.Errorf("合并文件解析失败")
	}
	return files[0], cleanup, nil
}

func (e *FileUploadAndDownloadService) DeleteFileChunk(owner uint, md5, name, sessionID string) error {
	chunkSessionMu.Lock()
	defer chunkSessionMu.Unlock()
	file, err := loadChunkSession(owner, md5, name, sessionID)
	if err != nil {
		return err
	}
	token, err := claimChunkProcessing(file, time.Now())
	if err != nil {
		return err
	}
	defer releaseChunkProcessing(file.ID, token)
	storage, err := chunkStorage(file.Scene)
	if err != nil {
		return err
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := checkChunkProcessing(tx, file.ID, token); err != nil {
			return err
		}
		if err := storage.RemoveSession(owner, file.SessionID); err != nil {
			return err
		}
		if err := tx.Unscoped().Where("exa_file_id = ?", file.ID).Delete(&example.ExaFileChunk{}).Error; err != nil {
			return err
		}
		// A completion retry must still resolve to the same managed file.
		if file.IsFinish {
			return nil
		}
		return tx.Unscoped().Where("id = ? AND processing_token = ?", file.ID, token).Delete(&example.ExaFile{}).Error
	})
}

func (e *FileUploadAndDownloadService) CleanupExpiredChunks(now time.Time) error {
	chunkSessionMu.Lock()
	defer chunkSessionMu.Unlock()
	var files []example.ExaFile
	if err := global.GVA_DB.Where("updated_at < ? AND owner_id > 0 AND session_id <> ?", now.Add(-24*time.Hour), "").Where("(completing = ? OR processing_until IS NULL OR processing_until <= ?)", false, now).Limit(500).Find(&files).Error; err != nil {
		return err
	}
	var failures []error
	for _, file := range files {
		cutoff := now.Add(-24 * time.Hour)
		token, err := claimChunkProcessingBefore(file, now, &cutoff)
		if errors.Is(err, errChunkProcessingBusy) {
			continue
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		storage, err := chunkStorage(file.Scene)
		if err == nil {
			err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
				if err := checkChunkProcessing(tx, file.ID, token); err != nil {
					return err
				}
				if err := storage.RemoveSession(file.OwnerID, file.SessionID); err != nil {
					return err
				}
				if err := tx.Unscoped().Where("exa_file_id = ?", file.ID).Delete(&example.ExaFileChunk{}).Error; err != nil {
					return err
				}
				return tx.Unscoped().Where("id = ? AND processing_token = ?", file.ID, token).Delete(&example.ExaFile{}).Error
			})
		}
		if err != nil {
			// Keep failed cleanup eligible for the next worker run.
			global.GVA_DB.Model(&example.ExaFile{}).Where("id = ? AND processing_token = ?", file.ID, token).Updates(map[string]any{"completing": false, "processing_token": "", "processing_until": nil, "updated_at": file.UpdatedAt})
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
