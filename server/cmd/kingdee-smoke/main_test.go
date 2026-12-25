package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func specFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spec.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestSmokeRefusesUnsafeArguments(t *testing.T) {
	valid := "example.json"
	for name, args := range map[string][]string{
		"audit without write":   {"--audit"},
		"write without account": {"--write", valid},
		"extra argument":        {"extra"},
		"missing file":          {"--write", filepath.Join(t.TempDir(), "none.json"), "--confirm-account", "a"},
		"unknown field":         {"--write", specFile(t, `{"form":"X","typo":1}`), "--confirm-account", "a"},
		"incomplete file":       {"--write", specFile(t, `{"form":"X"}`), "--confirm-account", "a"},
	} {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			called := false
			code := run(args, &output, func(options) error { called = true; return nil })
			require.Equal(t, 2, code)
			require.False(t, called)
			require.NotEmpty(t, output.String())
		})
	}
}

func TestSmokeReadsExample(t *testing.T) {
	var got options
	code := run([]string{"--write", "example.json", "--confirm-account", "acct", "--audit", "--connection", "3"}, &bytes.Buffer{}, func(o options) error { got = o; return nil })
	require.Zero(t, code)
	require.Equal(t, "SAL_SaleOrder", got.spec.Form)
	require.Equal(t, "acct", got.confirmAccount)
	require.True(t, got.audit)
	require.EqualValues(t, 3, got.connection)
	require.Equal(t, "BD_MATERIAL", got.queryForm)
	require.Equal(t, "FMATERIALID", got.queryKey)
}

func TestSmokeKeepsFailuresPrivate(t *testing.T) {
	var output bytes.Buffer
	require.Equal(t, 1, run(nil, &output, func(options) error { return errors.New("user=private host=db.internal") }))
	require.NotContains(t, output.String(), "private")
	require.NotContains(t, output.String(), "db.internal")

	output.Reset()
	require.Equal(t, 1, run(nil, &output, func(options) error { return publicError{errors.New("没有默认连接")} }))
	require.Contains(t, output.String(), "没有默认连接")
}
