package main

import (
	"bytes"
	"errors"
	"testing"

	driver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
)

func TestIntegrationProvisionRequiresExplicitApply(t *testing.T) {
	for _, args := range [][]string{{}, {"--provision"}, {"--authority=0", "--provision", "--apply"}, {"--apply"}} {
		called := false
		var output bytes.Buffer
		code := run(args, &output, func(options) error { called = true; return nil })
		require.False(t, called, args)
		require.NotZero(t, code, args)
	}
}

func TestIntegrationProvisionRunsWithApply(t *testing.T) {
	var got options
	var output bytes.Buffer
	code := run([]string{"--provision", "--apply", "--authority=9528"}, &output, func(o options) error { got = o; return nil })
	require.Zero(t, code)
	require.EqualValues(t, 9528, got.authority)
	require.Contains(t, output.String(), "Restart the API service")
}

func TestIntegrationProvisionKeepsFailuresPrivate(t *testing.T) {
	var output bytes.Buffer
	code := run([]string{"--provision", "--apply"}, &output, func(options) error {
		return &driver.MySQLError{Number: 1045, Message: "user=private-user host=internal.example.test"}
	})
	require.Equal(t, 1, code)
	require.Contains(t, output.String(), "MySQL error 1045")
	require.NotContains(t, output.String(), "private-user")

	output.Reset()
	code = run([]string{"--provision", "--apply"}, &output, func(options) error { return errors.New("private database details") })
	require.Equal(t, 1, code)
	require.NotContains(t, output.String(), "private database details")
}
