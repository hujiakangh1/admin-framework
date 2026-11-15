package utils

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const DefaultChunkMaxSize int64 = 5 << 20
const DefaultChunkFileMaxSize int64 = 100 << 20

// ChunkStorage keeps untrusted resumable content outside the public file root.
// Paths contain only server-issued session IDs, owner IDs and numeric indices.
type ChunkStorage struct {
	Root         string
	MaxFileSize  int64
	MaxChunkSize int64
}

func ValidChunkDigest(value string) bool {
	if len(value) != 32 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func ValidateChunkMetadata(name, digest string, number, total int, maxFileSize int64) error {
	if maxFileSize <= 0 {
		maxFileSize = DefaultChunkFileMaxSize
	}
	if !ValidChunkDigest(digest) || name == "" || name == "." || name == ".." || len(name) > 255 || filepath.Base(name) != name || strings.ContainsAny(name, `/\:*?"<>|`) || strings.TrimSpace(name) != name || strings.HasSuffix(name, ".") {
		return errors.New("文件名或MD5不合法")
	}
	for _, ch := range name {
		if ch < 32 || ch == 127 {
			return errors.New("文件名不合法")
		}
	}
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
		return errors.New("文件名不合法")
	}
	if total <= 0 || total > 10000 || int64(total) > maxFileSize || number < 0 || number >= total {
		return errors.New("分片序号或数量不合法")
	}
	return nil
}

func (s ChunkStorage) Limits() (int64, int64) {
	fileLimit, chunkLimit := s.MaxFileSize, s.MaxChunkSize
	if fileLimit <= 0 {
		fileLimit = DefaultChunkFileMaxSize
	}
	if chunkLimit <= 0 {
		chunkLimit = DefaultChunkMaxSize
	}
	if chunkLimit > fileLimit {
		chunkLimit = fileLimit
	}
	return fileLimit, chunkLimit
}

func (s ChunkStorage) SessionPath(owner uint, session string) (string, error) {
	if owner == 0 || !ValidChunkDigest(session) || s.Root == "" {
		return "", errors.New("上传会话无效")
	}
	root, err := filepath.Abs(s.Root)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, strconv.FormatUint(uint64(owner), 10), strings.ToLower(session)), nil
}

// EnsureChunkDirectory rejects links, including links in any existing ancestor.
func EnsureChunkDirectory(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	parent := filepath.Dir(abs)
	if parent != abs {
		if err := EnsureChunkDirectory(parent); err != nil {
			return err
		}
	}
	info, err := os.Lstat(abs)
	if os.IsNotExist(err) {
		return os.Mkdir(abs, 0700)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("分片目录不安全")
	}
	return nil
}

func (s ChunkStorage) WriteChunk(owner uint, session, name, digest string, number, total int, chunkDigest string, content io.Reader) (string, int64, error) {
	fileLimit, chunkLimit := s.Limits()
	if err := ValidateChunkMetadata(name, digest, number, total, fileLimit); err != nil {
		return "", 0, err
	}
	if !ValidChunkDigest(chunkDigest) {
		return "", 0, errors.New("分片MD5不合法")
	}
	dir, err := s.SessionPath(owner, session)
	if err != nil {
		return "", 0, err
	}
	if err := EnsureChunkDirectory(dir); err != nil {
		return "", 0, err
	}
	tmp, err := os.CreateTemp(dir, ".part-*")
	if err != nil {
		return "", 0, err
	}
	defer os.Remove(tmp.Name())
	hash := md5.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(content, chunkLimit+1))
	closeErr := tmp.Close()
	if err != nil {
		return "", 0, err
	}
	if closeErr != nil {
		return "", 0, closeErr
	}
	if n <= 0 || n > chunkLimit {
		return "", 0, errors.New("分片大小超过限制或内容为空")
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), chunkDigest) {
		return "", 0, errors.New("分片MD5不匹配")
	}
	path := filepath.Join(dir, strconv.Itoa(number)+".chunk")
	if info, statErr := os.Lstat(path); statErr == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
		return "", 0, errors.New("分片路径不安全")
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", 0, err
	}
	return path, n, nil
}

func (s ChunkStorage) MergeChunks(owner uint, session, name, digest string, total int) (string, error) {
	fileLimit, chunkLimit := s.Limits()
	if err := ValidateChunkMetadata(name, digest, 0, total, fileLimit); err != nil {
		return "", err
	}
	dir, err := s.SessionPath(owner, session)
	if err != nil {
		return "", err
	}
	if err := EnsureChunkDirectory(dir); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	count := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".chunk") {
			count++
		}
	}
	if count != total {
		return "", errors.New("分片数量不完整")
	}
	merged, err := os.CreateTemp(dir, ".merged-*")
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		merged.Close()
		if !success {
			os.Remove(merged.Name())
		}
	}()
	hash := md5.New()
	var size int64
	for index := 0; index < total; index++ {
		path := filepath.Join(dir, strconv.Itoa(index)+".chunk")
		info, err := os.Lstat(path)
		if err != nil {
			return "", fmt.Errorf("分片%d缺失: %w", index, err)
		}
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 || info.Size() > chunkLimit || info.Size() > fileLimit-size {
			return "", errors.New("分片大小或路径不合法")
		}
		chunk, err := os.Open(path)
		if err != nil {
			return "", err
		}
		n, copyErr := io.Copy(io.MultiWriter(merged, hash), io.LimitReader(chunk, info.Size()+1))
		closeErr := chunk.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if n != info.Size() {
			return "", errors.New("分片内容已改变")
		}
		size += n
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		return "", errors.New("完整文件MD5不匹配")
	}
	if err := merged.Close(); err != nil {
		return "", err
	}
	success = true
	return merged.Name(), nil
}

func (s ChunkStorage) RemoveSession(owner uint, session string) error {
	dir, err := s.SessionPath(owner, session)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	}
	if err := EnsureChunkDirectory(dir); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func CheckMd5(content []byte, chunkMd5 string) bool {
	return ValidChunkDigest(chunkMd5) && strings.EqualFold(MD5V(content), chunkMd5)
}
