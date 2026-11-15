package main

import (
	"bytes"
	"errors"
	"fmt"
	driver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestProvisionerCommandReportsSafeMySQLErrorCodes(t *testing.T) {
	for _, number := range []uint16{1101, 1142, 1045} {
		t.Run(fmt.Sprint(number), func(t *testing.T) {
			var output bytes.Buffer
			code := run([]string{"--migrate", "--apply"}, &output, func(options) error {
				return fmt.Errorf("migration: %w", &driver.MySQLError{Number: number, Message: "password=do-not-print; user=private-user; host=internal.example.test"})
			})
			require.Equal(t, 1, code)
			require.Contains(t, output.String(), fmt.Sprintf("MySQL error %d", number))
			for _, secret := range []string{"do-not-print", "private-user", "internal.example.test"} {
				require.NotContains(t, output.String(), secret)
			}
		})
	}
}

func TestProvisionerCommandKeepsUnknownFailuresPrivate(t *testing.T) {
	var output bytes.Buffer
	code := run([]string{"--migrate", "--apply"}, &output, func(options) error { return errors.New("private database details") })
	require.Equal(t, 1, code)
	require.NotContains(t, output.String(), "private database details")
	require.NotContains(t, output.String(), "complete")
}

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
