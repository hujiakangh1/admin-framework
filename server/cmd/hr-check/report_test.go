package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReportOpensSafelyInExcel(t *testing.T) {
	dir := t.TempDir()
	values := []string{"=1+1", "+1", "-1", "@x", "\t=1", "正常, \"引号\"", "", "a=b"}
	require.NoError(t, writeReport(dir, "x.csv", []string{"a", "b", "c", "d", "e", "f", "g", "h"}, [][]string{values}))
	content, err := os.ReadFile(filepath.Join(dir, "x.csv"))
	require.NoError(t, err)
	require.Equal(t, []byte{0xEF, 0xBB, 0xBF}, content[:3])
	records, err := csv.NewReader(bytes.NewReader(content[3:])).ReadAll()
	require.NoError(t, err)
	require.Equal(t, []string{"'=1+1", "'+1", "'-1", "'@x", "'\t=1", "正常, \"引号\"", "", "a=b"}, records[1])
	require.Equal(t, "=1+1", values[0]) // the caller's data is unchanged
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "x.csv"))
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	require.Error(t, writeReport(dir, "x.csv", nil, nil)) // never overwrites
}

func TestReportRefusesUnsafeFolders(t *testing.T) {
	refuse := func(dir string) {
		t.Helper()
		source, target := testSource(), &fakeTarget{}
		err := compare(context.Background(), &bytes.Buffer{}, source, target, defaultFields(t), dir, testNow)
		var public publicError
		require.ErrorAs(t, err, &public)
		require.Empty(t, source.calls)
		require.Empty(t, target.queries)
	}
	repository := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(repository, ".git"), 0o700))
	refuse(repository)
	refuse(filepath.Join(repository, "new", "report"))
	require.NoDirExists(t, filepath.Join(repository, "new"))

	worktree := t.TempDir() // a linked worktree has a .git file
	require.NoError(t, os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: x"), 0o600))
	refuse(worktree)

	if runtime.GOOS != "windows" {
		link := filepath.Join(t.TempDir(), "link")
		inside := filepath.Join(repository, "inside")
		require.NoError(t, os.Mkdir(inside, 0o700))
		require.NoError(t, os.Symlink(inside, link))
		refuse(filepath.Join(link, "report"))
	}

	used := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(used, "employees.csv"), []byte("keep"), 0o600))
	refuse(used)
	content, err := os.ReadFile(filepath.Join(used, "employees.csv"))
	require.NoError(t, err)
	require.Equal(t, "keep", string(content))
}
