package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"github.com/stretchr/testify/require"
)

func TestArguments(t *testing.T) {
	for name, args := range map[string][]string{
		"no mode":                 {},
		"both modes":              {"--probe", "--compare", "x"},
		"user without probe":      {"--compare", "x", "--user", "1"},
		"fields without compare":  {"--probe", "--kingdee-fields", "kingdee-fields.json"},
		"kingdee without compare": {"--probe", "--kingdee", "1"},
		"missing fields file":     {"--compare", "x", "--kingdee-fields", "none.json"},
		"extra argument":          {"--probe", "extra"},
		"negative user":           {"--probe", "--user", "-1"},
		"unknown flag":            {"--unknown", "x"},
		"compare and stamp":       {"--compare", "x", "--stamp", "x", "--confirm-account", "a"},
		"stamp without account":   {"--stamp", "x"},
		"account without stamp":   {"--compare", "x", "--confirm-account", "a"},
		"stamp with Beisen":       {"--stamp", "x", "--confirm-account", "a", "--beisen", "1"},
		"missing stamp file":      {"--stamp", "none.csv", "--confirm-account", "a"},
	} {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			called := false
			require.Equal(t, 2, run(args, &output, func(options) error { called = true; return nil }))
			require.False(t, called)
			require.NotEmpty(t, output.String())
		})
	}
	var got options
	require.Zero(t, run([]string{"-c", "x.yaml", "--probe", "--beisen", "3", "--user", "7"}, &bytes.Buffer{}, func(o options) error { got = o; return nil }))
	require.Equal(t, options{config: "x.yaml", probe: true, beisen: 3, user: 7}, got)
	require.Zero(t, run([]string{"--compare", "out", "--kingdee", "4"}, &bytes.Buffer{}, func(o options) error { got = o; return nil }))
	require.Equal(t, options{compare: "out", kingdee: 4, fields: hr.DefaultFields()}, got)
}

func TestFailuresStayPrivate(t *testing.T) {
	var output bytes.Buffer
	require.Equal(t, 1, run([]string{"--probe"}, &output, func(options) error { return errors.New("user=private host=db.internal") }))
	require.NotContains(t, output.String(), "private")
	require.NotContains(t, output.String(), "db.internal")

	output.Reset()
	require.Equal(t, 1, run([]string{"--probe"}, &output, func(options) error { return publicError{errors.New("没有默认连接")} }))
	require.Contains(t, output.String(), "没有默认连接")

	output.Reset()
	require.Equal(t, 1, run([]string{"--probe"}, &output, func(options) error { return errStepFailed }))
	require.NotContains(t, output.String(), "数据库")
}
