package upload

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/google/uuid"
)

type Local struct{ Private bool }

// LocalRoot resolves local storage and refuses configurations that expose private files.
func LocalRoot(private bool) (string, error) {
	public := global.GVA_CONFIG.Local.StorePath
	if strings.TrimSpace(public) == "" {
		return "", errors.New("未配置本地文件存储目录")
	}
	public, err := filepath.Abs(public)
	if err != nil {
		return "", fmt.Errorf("文件存储目录无效: %w", err)
	}
	privatePath := global.GVA_CONFIG.Local.PrivatePath
	if strings.TrimSpace(privatePath) == "" {
		privatePath = filepath.Join(filepath.Dir(public), "private")
		if strings.EqualFold(privatePath, public) {
			privatePath = public + "-private"
		}
	}
	privatePath, err = filepath.Abs(privatePath)
	if err != nil {
		return "", fmt.Errorf("私有文件存储目录无效: %w", err)
	}
	if pathsOverlap(public, privatePath) {
		return "", errors.New("私有文件目录与公开文件目录不能相同或相互包含")
	}
	if err := rejectSymlinkComponents(public); err != nil {
		return "", err
	}
	if err := rejectSymlinkComponents(privatePath); err != nil {
		return "", err
	}
	root := public
	if private {
		root = privatePath
	}
	if root == filepath.VolumeName(root)+string(filepath.Separator) {
		return "", errors.New("文件存储目录不能为磁盘根目录")
	}
	if err := rejectSymlinkComponents(root); err != nil {
		return "", err
	}
	return root, nil
}

func pathsOverlap(a, b string) bool {
	a, b = strings.ToLower(filepath.Clean(a)), strings.ToLower(filepath.Clean(b))
	return a == b || strings.HasPrefix(a, b+string(filepath.Separator)) || strings.HasPrefix(b, a+string(filepath.Separator))
}

func rejectSymlinkComponents(p string) error {
	for {
		info, err := os.Lstat(p)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return errors.New("文件存储路径不能包含符号链接")
		}
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("无法检查文件存储路径: %w", err)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return nil
		}
		p = parent
	}
}

func validLocalKey(key string) bool {
	if key == "" || strings.ContainsAny(key, `\:*?"<>|`+"\x00") || filepath.IsAbs(key) {
		return false
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, ". ") != part {
			return false
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9') {
			return false
		}
		for _, c := range part {
			if c < 32 || c == 127 {
				return false
			}
		}
	}
	return true
}

// LocalObjectPath accepts hierarchical object keys and legacy flat filenames.
func LocalObjectPath(key string, private bool) (string, error) {
	if !validLocalKey(key) {
		return "", errors.New("文件标识无效")
	}
	root, err := LocalRoot(private)
	if err != nil {
		return "", err
	}
	p := filepath.Join(root, filepath.FromSlash(key))
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("文件路径超出存储目录")
	}
	if err := rejectSymlinkComponents(p); err != nil {
		return "", err
	}
	return p, nil
}

func localURL(key string, private bool) (string, error) {
	if private {
		return "", nil
	}
	prefix, err := LocalPublicPath()
	if err != nil {
		return "", err
	}
	return prefix + "/" + key, nil
}

// writeLocalObject writes a hidden exclusive temporary file, closes it, then
// publishes by hard-linking. Linking is atomic and cannot overwrite an object.
func writeLocalObject(key string, private bool, src io.Reader) (err error) {
	p, err := LocalObjectPath(key, private)
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("创建文件目录失败: %w", err)
	}
	if err := rejectSymlinkComponents(dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("打开文件目录失败: %w", err)
	}
	defer root.Close()
	tempName := ".upload-" + uuid.NewString() + ".tmp"
	out, err := root.OpenFile(tempName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	defer func() { _ = out.Close(); _ = root.Remove(tempName) }()
	if _, err := io.Copy(out, src); err != nil {
		return fmt.Errorf("写入文件失败: %w", err)
	}
	if err := out.Sync(); err != nil {
		return fmt.Errorf("保存文件失败: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("关闭文件失败: %w", err)
	}
	if _, err := LocalObjectPath(key, private); err != nil {
		return err
	}
	if err := os.Link(filepath.Join(dir, tempName), p); err != nil {
		return fmt.Errorf("发布文件失败: %w", err)
	}
	return nil
}

func (l *Local) UploadFile(file *multipart.FileHeader) (string, string, error) {
	if file == nil {
		return "", "", errors.New("请选择上传文件")
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != "" {
		if len(ext) > 16 {
			return "", "", errors.New("文件扩展名无效")
		}
		for _, c := range ext[1:] {
			if c < 'a' || c > 'z' {
				if c < '0' || c > '9' {
					return "", "", errors.New("文件扩展名无效")
				}
			}
		}
	}
	key := time.Now().Format("2006/01/") + uuid.NewString() + ext
	url, err := localURL(key, l.Private)
	if err != nil {
		return "", "", err
	}
	src, err := file.Open()
	if err != nil {
		return "", "", fmt.Errorf("读取上传文件失败: %w", err)
	}
	if err := writeLocalObject(key, l.Private, src); err != nil {
		_ = src.Close()
		return "", "", err
	}
	if err := src.Close(); err != nil {
		_ = l.DeleteFile(key)
		return "", "", fmt.Errorf("关闭上传文件失败: %w", err)
	}
	return url, key, nil
}

func (l *Local) DeleteFile(key string) error {
	_, err := LocalObjectPath(key, l.Private)
	if err != nil {
		return err
	}
	rootPath, err := LocalRoot(l.Private)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(rootPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("打开文件目录失败: %w", err)
	}
	defer root.Close()
	info, err := root.Lstat(filepath.FromSlash(key))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("检查文件失败: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("只能删除普通文件")
	}
	if err := root.Remove(filepath.FromSlash(key)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("删除文件失败: %w", err)
	}
	return nil
}
