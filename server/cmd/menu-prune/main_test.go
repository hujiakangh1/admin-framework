package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestMenuPruneCommandKeepsFailuresPrivate(t *testing.T) {
	var output bytes.Buffer
	code := run([]string{"--apply"}, &output, func(options, func(*gorm.DB) error) error {
		return errors.New("password=do-not-print")
	})
	require.Equal(t, 1, code)
	require.NotContains(t, output.String(), "do-not-print")
}

func TestMenuPruneCommandRejectsExtraArguments(t *testing.T) {
	called := false
	var output bytes.Buffer
	code := run([]string{"unexpected"}, &output, func(options, func(*gorm.DB) error) error { called = true; return nil })
	require.Equal(t, 2, code)
	require.False(t, called)
	require.Zero(t, run([]string{"--help"}, &output, func(options, func(*gorm.DB) error) error { called = true; return nil }))
	require.False(t, called)
}

func TestMenuPruneCommandPassesApplyFlag(t *testing.T) {
	for _, apply := range []bool{false, true} {
		args := []string{}
		if apply {
			args = append(args, "--apply")
		}
		var got options
		code := run(args, &bytes.Buffer{}, func(o options, _ func(*gorm.DB) error) error { got = o; return nil })
		require.Zero(t, code)
		require.Equal(t, apply, got.apply)
	}
}
