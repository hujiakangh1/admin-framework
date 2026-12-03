package upload

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	_ "golang.org/x/image/webp"
)

const maxImagePixels int64 = 40_000_000

type Policy struct {
	MaxSize    int64    `json:"maxSize"`
	Extensions []string `json:"extensions"`
	MimeTypes  []string `json:"mimeTypes"`
	MaxWidth   int      `json:"maxWidth"`
	MaxHeight  int      `json:"maxHeight"`
	MaxPixels  int64    `json:"maxPixels"`
}

type Metadata struct {
	Size          int64
	Mime          string
	Width, Height int
}

var imageExtensions = []string{".jpg", ".jpeg", ".png", ".gif", ".webp"}
var imageMimes = []string{"image/jpeg", "image/png", "image/gif", "image/webp"}

func Policies() map[string]Policy {
	result := make(map[string]Policy, 3)
	for _, scene := range []string{"image", "richtext", "attachment"} {
		result[scene], _ = PolicyFor(scene)
	}
	return result
}

func PolicyFor(scene string) (Policy, error) {
	var settings config.UploadScene
	var defaultSize int64
	switch scene {
	case "image":
		settings, defaultSize = global.GVA_CONFIG.Upload.Image, 5<<20
	case "richtext":
		settings, defaultSize = global.GVA_CONFIG.Upload.Richtext, 10<<20
	case "attachment":
		settings, defaultSize = global.GVA_CONFIG.Upload.Attachment, 20<<20
	default:
		return Policy{}, errors.New("不支持的上传场景")
	}
	policy := Policy{MaxSize: defaultSize, Extensions: append([]string(nil), imageExtensions...), MimeTypes: append([]string(nil), imageMimes...), MaxWidth: 8192, MaxHeight: 8192, MaxPixels: maxImagePixels}
	if settings.MaxSize > 0 && settings.MaxSize <= 100<<20 {
		policy.MaxSize = settings.MaxSize
	}
	if settings.MaxWidth > 0 && settings.MaxWidth < policy.MaxWidth {
		policy.MaxWidth = settings.MaxWidth
	}
	if settings.MaxHeight > 0 && settings.MaxHeight < policy.MaxHeight {
		policy.MaxHeight = settings.MaxHeight
	}
	if scene == "attachment" {
		// Windows browsers report .csv as application/vnd.ms-excel when Excel is
		// installed. Validate still checks the content, so .xls stays rejected.
		policy.Extensions = append(policy.Extensions, ".pdf", ".zip", ".docx", ".xlsx", ".pptx", ".txt", ".csv", ".mp4", ".webm")
		policy.MimeTypes = append(policy.MimeTypes, "application/pdf", "application/zip", "application/x-zip-compressed", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "application/vnd.openxmlformats-officedocument.presentationml.presentation", "text/plain", "text/csv", "application/vnd.ms-excel", "video/mp4", "video/webm", "application/octet-stream")
	}
	return policy, nil
}

func Validate(header *multipart.FileHeader, scene string) (Metadata, error) {
	var metadata Metadata
	policy, err := PolicyFor(scene)
	if err != nil {
		return metadata, err
	}
	if header == nil || header.Filename == "" || len(header.Filename) > 255 || strings.ContainsAny(header.Filename, "\\/\x00\r\n") {
		return metadata, errors.New("文件名无效")
	}
	ext := strings.ToLower(path.Ext(header.Filename))
	allowed := false
	for _, extension := range policy.Extensions {
		if ext == extension {
			allowed = true
			break
		}
	}
	if !allowed {
		return metadata, errors.New("不支持此文件类型；SVG、HTML 和可执行文件禁止上传")
	}
	if header.Size > policy.MaxSize {
		return metadata, fmt.Errorf("文件不能超过 %.1f MiB", float64(policy.MaxSize)/(1<<20))
	}
	file, err := header.Open()
	if err != nil {
		return metadata, errors.New("无法读取上传文件")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, policy.MaxSize+1))
	if err != nil {
		return metadata, errors.New("上传文件读取不完整")
	}
	if int64(len(data)) > policy.MaxSize {
		return metadata, fmt.Errorf("文件不能超过 %.1f MiB", float64(policy.MaxSize)/(1<<20))
	}
	if len(data) == 0 {
		return metadata, errors.New("不能上传空文件")
	}
	metadata.Size = int64(len(data))
	for _, extension := range imageExtensions {
		if ext == extension {
			return validateRaster(data, ext, policy, metadata)
		}
	}
	switch ext {
	case ".txt", ".csv":
		if !safeText(data) {
			return Metadata{}, errors.New("文本文件包含不支持的二进制或脚本内容")
		}
		metadata.Mime = "text/plain"
		if ext == ".csv" {
			metadata.Mime = "text/csv"
		}
	case ".pdf":
		if len(data) < 12 || !bytes.HasPrefix(data, []byte("%PDF-1.")) && !bytes.HasPrefix(data, []byte("%PDF-2.")) || !bytes.Contains(data[max(0, len(data)-4096):], []byte("%%EOF")) {
			return Metadata{}, errors.New("PDF 内容与扩展名不匹配")
		}
		metadata.Mime = "application/pdf"
	case ".zip", ".docx", ".xlsx", ".pptx":
		metadata.Mime, err = validateArchive(data, ext)
		if err != nil {
			return Metadata{}, err
		}
	case ".mp4":
		if !validMP4(data) {
			return Metadata{}, errors.New("MP4 文件内容无效")
		}
		metadata.Mime = "video/mp4"
	case ".webm":
		if len(data) < 16 || !bytes.HasPrefix(data, []byte{0x1a, 0x45, 0xdf, 0xa3}) || !bytes.Contains(bytes.ToLower(data[:min(len(data), 4096)]), []byte("webm")) {
			return Metadata{}, errors.New("WebM 文件内容无效")
		}
		metadata.Mime = "video/webm"
	default:
		return Metadata{}, errors.New("不支持此文件内容")
	}
	return metadata, nil
}

func validateRaster(data []byte, extension string, policy Policy, metadata Metadata) (Metadata, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Metadata{}, errors.New("无法识别图片内容")
	}
	expected := map[string]string{".jpg": "jpeg", ".jpeg": "jpeg", ".png": "png", ".gif": "gif", ".webp": "webp"}
	if expected[extension] != format {
		return Metadata{}, errors.New("图片内容与扩展名不匹配")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > policy.MaxWidth || cfg.Height > policy.MaxHeight || int64(cfg.Width)*int64(cfg.Height) > policy.MaxPixels {
		return Metadata{}, fmt.Errorf("图片尺寸不能超过 %d × %d，且总像素不能超过4000万", policy.MaxWidth, policy.MaxHeight)
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return Metadata{}, errors.New("图片内容不完整或已损坏")
	}
	metadata.Width, metadata.Height = cfg.Width, cfg.Height
	metadata.Mime = "image/" + format
	if format == "jpeg" {
		metadata.Mime = "image/jpeg"
	}
	return metadata, nil
}

func safeText(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	for _, b := range data {
		if b == 0 || b < 0x20 && b != '\t' && b != '\r' && b != '\n' {
			return false
		}
	}
	start := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(string(data)), "\ufeff"))
	for _, marker := range []string{"mz", "#!", "<script", "<html", "<!doctype", "<svg", "<?php", "<iframe"} {
		if strings.HasPrefix(start, marker) {
			return false
		}
	}
	mime := http.DetectContentType(data)
	return strings.HasPrefix(mime, "text/plain") || strings.HasPrefix(mime, "text/csv")
}

func validateArchive(data []byte, extension string) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) == 0 || len(archive.File) > 10000 {
		return "", errors.New("压缩文件无效或条目过多")
	}
	entries := make(map[string]*zip.File, len(archive.File))
	var total uint64
	for _, file := range archive.File {
		name := file.Name
		if name == "" || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") || path.Clean(name) != strings.TrimSuffix(name, "/") || name == ".." || strings.HasPrefix(name, "../") || file.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("压缩文件包含不安全的路径")
		}
		if file.UncompressedSize64 > 200<<20 || total > (200<<20)-file.UncompressedSize64 {
			return "", errors.New("压缩文件展开体积过大")
		}
		total += file.UncompressedSize64
		if entries[name] != nil {
			return "", errors.New("压缩文件包含重复条目")
		}
		entries[name] = file
	}
	if extension == ".zip" {
		return "application/zip", nil
	}
	mainPart := map[string]string{".docx": "word/document.xml", ".xlsx": "xl/workbook.xml", ".pptx": "ppt/presentation.xml"}[extension]
	if entries["[Content_Types].xml"] == nil || entries["_rels/.rels"] == nil || entries[mainPart] == nil {
		return "", errors.New("Office 文件内容与扩展名不匹配")
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", mainPart} {
		entry := entries[name]
		if entry.UncompressedSize64 > 8<<20 {
			return "", errors.New("Office 文件内容过大")
		}
		reader, err := entry.Open()
		if err != nil {
			return "", errors.New("Office 文件内容损坏")
		}
		decoder := xml.NewDecoder(io.LimitReader(reader, (8<<20)+1))
		found := false
		for {
			token, tokenErr := decoder.Token()
			if tokenErr == io.EOF {
				break
			}
			if tokenErr != nil {
				reader.Close()
				return "", errors.New("Office 文件内容损坏")
			}
			if _, ok := token.(xml.StartElement); ok {
				found = true
			}
		}
		reader.Close()
		if !found {
			return "", errors.New("Office 文件内容无效")
		}
	}
	return map[string]string{".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation"}[extension], nil
}

func validMP4(data []byte) bool {
	if len(data) < 24 {
		return false
	}
	ftyp, media, movie := false, false, false
	for offset := 0; offset < len(data); {
		if len(data)-offset < 8 {
			return false
		}
		size := uint64(binary.BigEndian.Uint32(data[offset : offset+4]))
		kind := string(data[offset+4 : offset+8])
		header := uint64(8)
		if size == 1 {
			if len(data)-offset < 16 {
				return false
			}
			size, header = binary.BigEndian.Uint64(data[offset+8:offset+16]), 16
		} else if size == 0 {
			size = uint64(len(data) - offset)
		}
		if size < header || size > uint64(len(data)-offset) {
			return false
		}
		if kind == "ftyp" {
			if size < 16 {
				return false
			}
			ftyp = true
		}
		if kind == "mdat" && size > header {
			media = true
		}
		if kind == "moov" && size > header {
			movie = true
		}
		offset += int(size)
	}
	return ftyp && media && movie
}
