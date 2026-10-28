package main

import (
	"bytes"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestProvisionerCommandRequiresExplicitApply(t *testing.T) {
	for _, args := range [][]string{{}, {"--migrate"}, {"--provision"}, {"--authority=0", "--apply", "--provision"}, {"--help"}} {
		called := false
		var output bytes.Buffer
		code := run(args, &output, func(options) error { called = true; return nil })
		require.False(t, called)
		if len(args) > 0 && args[0] == "--help" {
			require.Zero(t, code)
		} else {
			require.NotZero(t, code)
		}
	}
}
func TestProvisionerCommandAcceptsBothActions(t *testing.T) {
	var output bytes.Buffer
	called := false
	code := run([]string{"--migrate", "--provision", "--apply", "--authority=888"}, &output, func(o options) error {
		called = true
		require.True(t, o.migrate)
		require.True(t, o.provision)
		require.EqualValues(t, 888, o.authority)
		return nil
	})
	require.Zero(t, code)
	require.True(t, called)
}
