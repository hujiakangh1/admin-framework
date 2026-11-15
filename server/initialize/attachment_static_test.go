package initialize

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAttachmentStaticRootRejectsPrivateSymlinksAndHiddenFiles(t *testing.T) {
	root := t.TempDir()
	public := filepath.Join(root, "public")
	require.NoError(t, os.Mkdir(public, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "private.txt"), []byte("private"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(public, "public.txt"), []byte("public"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(public, ".partial"), []byte("partial"), 0o600))
	fs := justFilesFilesystem{http.Dir(public)}
	f, err := fs.Open("/public.txt")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	_, err = fs.Open("/.partial")
	require.Error(t, err)
	_, err = fs.Open("/../private.txt")
	require.Error(t, err)
	if err := os.Symlink(filepath.Join(root, "private.txt"), filepath.Join(public, "escape.txt")); err != nil {
		t.Log("symlink unavailable on this host:", err)
		return
	}
	_, err = fs.Open("/escape.txt")
	require.Error(t, err)
}
