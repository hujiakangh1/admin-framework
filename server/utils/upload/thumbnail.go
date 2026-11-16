package upload

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path"
	"time"

	"github.com/google/uuid"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// GenerateThumbnail creates a bounded first-frame preview of a supported raster.
// The original is retained; private previews have no public URL.
func GenerateThumbnail(key string, private bool) (string, string, error) {
	if _, err := LocalObjectPath(key, private); err != nil {
		return "", "", err
	}
	rootPath, err := LocalRoot(private)
	if err != nil {
		return "", "", err
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return "", "", fmt.Errorf("打开图片目录失败: %w", err)
	}
	defer root.Close()
	f, err := root.Open(key)
	if err != nil {
		return "", "", fmt.Errorf("打开原图失败: %w", err)
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return "", "", fmt.Errorf("读取图片信息失败: %w", err)
	}
	if !stat.Mode().IsRegular() || stat.Size() > 100<<20 {
		return "", "", errors.New("缩略图原图无效或过大")
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		return "", "", fmt.Errorf("读取图片尺寸失败: %w", err)
	}
	if format != "jpeg" && format != "png" && format != "gif" && format != "webp" {
		return "", "", errors.New("图片格式不支持缩略图")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000 || cfg.Height > 12000 || int64(cfg.Width)*int64(cfg.Height) > 40_000_000 {
		return "", "", errors.New("原图尺寸超过缩略图处理限制")
	}
	if _, err := f.Seek(0, 0); err != nil {
		return "", "", fmt.Errorf("读取原图失败: %w", err)
	}
	src, _, err := image.Decode(f)
	if err != nil {
		return "", "", fmt.Errorf("图片内容无效: %w", err)
	}
	w, h := cfg.Width, cfg.Height
	if w > 480 || h > 480 {
		if w >= h {
			h = max(1, h*480/w)
			w = 480
		} else {
			w = max(1, w*480/h)
			h = 480
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var data bytes.Buffer
	ext := ".png"
	if format == "jpeg" {
		ext = ".jpg"
		err = jpeg.Encode(&data, dst, &jpeg.Options{Quality: 82})
	} else {
		err = png.Encode(&data, dst)
	}
	if err != nil {
		return "", "", fmt.Errorf("生成缩略图失败: %w", err)
	}
	thumbKey := path.Join(time.Now().Format("2006/01"), uuid.NewString()+"_thumb"+ext)
	url, err := localURL(thumbKey, private)
	if err != nil {
		return "", "", err
	}
	if err := writeLocalObject(thumbKey, private, &data); err != nil {
		return "", "", err
	}
	return thumbKey, url, nil
}
