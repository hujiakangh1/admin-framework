package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"github.com/stretchr/testify/require"
)

func TestReportOpensSafelyInExcel(t *testing.T) {
	dir := t.TempDir()
	want := map[string]string{
		// formulas
		"=1+1": `="=1+1"`, "+1": `="+1"`, "-1": `="-1"`, "@x": `="@x"`, "\t=1": "=\"\t=1\"", `=A("b")`: `="=A(""b"")"`, "=测试": `="=测试"`,
		// numbers and dates Excel would rewrite
		"00123": `="00123"`, "1E5": `="1E5"`, "1-2": `="1-2"`, "MAR1": `="MAR1"`, "1234567890123456": `="1234567890123456"`, "true": `="true"`, "0.10": `="0.10"`,
		// unchanged
		"123": "123", "0": "0", "": "", "测试甲, \"引号\"": "测试甲, \"引号\"", "7、8": `="7、8"`, "3月1日": `="3月1日"`, "研发1部": "研发1部", "Alice": "Alice",
	}
	var values, expected []string
	for value, cell := range want {
		values, expected = append(values, value), append(expected, cell)
	}
	before := slices.Clone(values)
	require.NoError(t, writeReport(dir, "x.csv", make([]string, len(values)), [][]string{values}))
	content, err := os.ReadFile(filepath.Join(dir, "x.csv"))
	require.NoError(t, err)
	require.Equal(t, []byte{0xEF, 0xBB, 0xBF}, content[:3])
	records, err := csv.NewReader(bytes.NewReader(content[3:])).ReadAll()
	require.NoError(t, err)
	require.Equal(t, expected, records[1])
	require.Equal(t, before, values)                                                         // the caller's data is unchanged
	require.Equal(t, "'="+strings.Repeat("x", 300), excelCell("="+strings.Repeat("x", 300))) // too long for a text formula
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
		err := compare(context.Background(), &bytes.Buffer{}, source, target, hr.DefaultFields(), dir, testNow)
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

func readAll(t *testing.T, path string) [][]string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	records, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(content, []byte("\uFEFF")))).ReadAll()
	require.NoError(t, err)
	return records
}
