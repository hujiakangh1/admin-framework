package upload

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

func uploadHeader(t *testing.T, name string, data []byte) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	r := multipart.NewReader(&body, w.Boundary())
	form, err := r.ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = form.RemoveAll() })
	return form.File["file"][0]
}

func raster(t *testing.T, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func localConfig(t *testing.T) string {
	t.Helper()
	old := global.GVA_CONFIG
	t.Cleanup(func() { global.GVA_CONFIG = old })
	root := filepath.Join(t.TempDir(), "public")
	global.GVA_CONFIG.Local.StorePath = root
	global.GVA_CONFIG.Local.Path = "/uploads"
	global.GVA_CONFIG.Local.PrivatePath = ""
	return root
}

func TestLocalSameFilenameCannotOverwrite(t *testing.T) {
	root := localConfig(t)
	storage := &Local{}
	url1, key1, err := storage.UploadFile(uploadHeader(t, "same.txt", []byte("first")))
	if err != nil {
		t.Fatal(err)
	}
	_, key2, err := storage.UploadFile(uploadHeader(t, "same.txt", []byte("second")))
	if err != nil {
		t.Fatal(err)
	}
	if key1 == key2 {
		t.Fatal("same-name uploads overwrote one another")
	}
	if len(strings.Split(key1, "/")) != 3 || !strings.HasSuffix(key1, ".txt") {
		t.Fatalf("not a date/UUID key: %q", key1)
	}
	if url1 != "/uploads/"+key1 {
		t.Fatalf("incorrect URL %q", url1)
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(key1)))
	if err != nil || string(got) != "first" {
		t.Fatalf("first object lost: %q, %v", got, err)
	}
	if err = storage.DeleteFile(key1); err != nil {
		t.Fatal(err)
	}
	if err = storage.DeleteFile(key1); err != nil {
		t.Fatalf("delete must be idempotent: %v", err)
	}
}

func TestLocalPrivateAndTraversal(t *testing.T) {
	root := localConfig(t)
	url, key, err := (&Local{Private: true}).UploadFile(uploadHeader(t, "secret.txt", []byte("private")))
	if err != nil {
		t.Fatal(err)
	}
	if url != "" {
		t.Fatalf("private object has public URL: %q", url)
	}
	p, err := LocalObjectPath(key, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(p, root+string(os.PathSeparator)) {
		t.Fatal("private object inside static root")
	}
	if _, err = os.Stat(p); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "../escape", "/absolute", "a/../../escape", `a\escape`, "C:/escape", "a/./b", "a//b", "a/b.", "a/NUL.txt", "a/b "} {
		if _, err := LocalObjectPath(key, false); err == nil {
			t.Errorf("accepted dangerous key %q", key)
		}
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "legacy.txt"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := (&Local{}).DeleteFile("legacy.txt"); err != nil {
		t.Fatal(err)
	}
	global.GVA_CONFIG.Local.PrivatePath = filepath.Join(root, "private")
	if _, err := LocalRoot(true); err == nil {
		t.Fatal("private root inside public root accepted")
	}
}

func TestLocalRejectsSymlink(t *testing.T) {
	root := localConfig(t)
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := LocalObjectPath("link/escape.txt", false); err == nil {
		t.Fatal("followed directory symlink")
	}
	if err := os.Symlink(filepath.Join(outside, "target.txt"), filepath.Join(root, "file.txt")); err != nil {
		t.Fatal(err)
	}
	if err := (&Local{}).DeleteFile("file.txt"); err == nil {
		t.Fatal("accepted file symlink")
	}
}

func TestValidateImageContentAndDimensions(t *testing.T) {
	localConfig(t)
	metadata, err := Validate(uploadHeader(t, "photo.png", raster(t, 8, 4)), "image")
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Width != 8 || metadata.Height != 4 || metadata.Mime != "image/png" || metadata.Size == 0 {
		t.Fatalf("invalid metadata: %+v", metadata)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"fake.png", []byte("<svg onload='alert(1)'/>")},
		{"fake.jpg", raster(t, 2, 2)},
		{"active.svg", []byte("<svg/>")},
		{"bad.png", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 30)...)},
	} {
		if _, err := Validate(uploadHeader(t, tc.name, tc.data), "image"); err == nil {
			t.Errorf("accepted invalid image %s", tc.name)
		}
	}
	global.GVA_CONFIG.Upload.Image.MaxWidth = 4
	if _, err := Validate(uploadHeader(t, "wide.png", raster(t, 8, 1)), "image"); err == nil {
		t.Fatal("dimension limit ignored")
	}
	if _, err := PolicyFor("unknown"); err == nil {
		t.Fatal("unknown scene accepted")
	}
}

func TestValidateCountsActualBytes(t *testing.T) {
	localConfig(t)
	global.GVA_CONFIG.Upload.Attachment.MaxSize = 4
	f := uploadHeader(t, "large.txt", []byte("too large"))
	f.Size = 1
	if _, err := Validate(f, "attachment"); err == nil {
		t.Fatal("trusted spoofed multipart size")
	}
	if _, err := Validate(uploadHeader(t, "small.txt", []byte("ok")), "attachment"); err != nil {
		t.Fatal(err)
	}
}

func TestAttachmentPolicyAcceptsWindowsCSVMimeButNotXLS(t *testing.T) {
	localConfig(t)
	policy, err := PolicyFor("attachment")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, mime := range policy.MimeTypes {
		found = found || mime == "application/vnd.ms-excel"
	}
	if !found {
		t.Fatal("Windows CSV MIME application/vnd.ms-excel is missing from the attachment policy")
	}
	for _, extension := range policy.Extensions {
		if extension == ".xls" || extension == ".doc" || extension == ".ppt" {
			t.Fatalf("legacy Office extension %s must stay unsupported", extension)
		}
	}
	metadata, err := Validate(uploadHeader(t, "report.csv", []byte("name,amount\nA,1\n")), "attachment")
	if err != nil || metadata.Mime != "text/csv" {
		t.Fatalf("csv upload rejected: %v %q", err, metadata.Mime)
	}
	if _, err := Validate(uploadHeader(t, "report.xls", []byte("name,amount\n")), "attachment"); err == nil {
		t.Fatal(".xls accepted")
	}
}

func zipData(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, content := range entries {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestValidateAttachmentContainers(t *testing.T) {
	localConfig(t)
	for _, tc := range []struct {
		name  string
		data  []byte
		valid bool
	}{
		{"report.txt", []byte("ordinary text"), true},
		{"data.csv", []byte("name,value\r\na,1\r\n"), true},
		{"renamed.txt", []byte("MZ\x00\x00executable"), false},
		{"active.txt", []byte("<script>alert(1)</script>"), false},
		{"page.html", []byte("<html/>"), false},
		{"report.pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n"), true},
		{"fake.pdf", []byte("%PDF-not really"), false},
		{"archive.zip", zipData(t, map[string]string{"hello.txt": "hello"}), true},
		{"escape.zip", zipData(t, map[string]string{"../escape": "hello"}), false},
		{"fake.docx", zipData(t, map[string]string{"hello.txt": "hello"}), false},
		{"fake.mp4", []byte("\x00\x00\x00\x18ftypisom"), false},
	} {
		_, err := Validate(uploadHeader(t, tc.name, tc.data), "attachment")
		if (err == nil) != tc.valid {
			t.Errorf("%s: valid=%v error=%v", tc.name, tc.valid, err)
		}
	}
}

func TestLocalThumbnail(t *testing.T) {
	localConfig(t)
	_, key, err := (&Local{}).UploadFile(uploadHeader(t, "large.png", raster(t, 960, 240)))
	if err != nil {
		t.Fatal(err)
	}
	thumbKey, url, err := GenerateThumbnail(key, false)
	if err != nil {
		t.Fatal(err)
	}
	if url != "/uploads/"+thumbKey || thumbKey == key {
		t.Fatalf("bad thumbnail key/url %s %s", thumbKey, url)
	}
	p, err := LocalObjectPath(thumbKey, false)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width != 480 || cfg.Height != 120 {
		t.Fatalf("incorrect thumbnail: %+v %v", cfg, err)
	}
	if _, err := NewOssWithType("unconfigured"); err == nil {
		t.Fatal("unknown backend silently fell back")
	}
}

type interruptedUpload struct{ sent bool }

func (r *interruptedUpload) Read(p []byte) (int, error) {
	if !r.sent {
		r.sent = true
		return copy(p, "partial"), nil
	}
	return 0, errors.New("interrupted stream")
}

func TestAtomicPublishLeavesNoPartialFiles(t *testing.T) {
	root := localConfig(t)
	if err := writeLocalObject("2026/11/failed.txt", false, &interruptedUpload{}); err == nil {
		t.Fatal("ignored failed stream")
	}
	files, err := os.ReadDir(filepath.Join(root, "2026", "11"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("partial or temporary files leaked: %v", files)
	}
	if err := writeLocalObject("2026/11/once.txt", false, strings.NewReader("first")); err != nil {
		t.Fatal(err)
	}
	if err := writeLocalObject("2026/11/once.txt", false, strings.NewReader("second")); err == nil {
		t.Fatal("overwrote existing object")
	}
	got, err := os.ReadFile(filepath.Join(root, "2026", "11", "once.txt"))
	if err != nil || string(got) != "first" {
		t.Fatalf("original object changed %q %v", got, err)
	}
}
