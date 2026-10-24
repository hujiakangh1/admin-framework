package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProvisionerCommandRequiresApplyForMutations(t *testing.T) {
	var output bytes.Buffer
	exitCode := run([]string{"--migrate", "--provision", "--authority=888"}, &output)
	require.NotZero(t, exitCode)
	require.Contains(t, output.String(), "--apply is required")
	require.Contains(t, output.String(), "migrate Blog tables")
	require.Contains(t, output.String(), "provision Blog metadata for authority 888")
}

func TestProvisionerCommandReportsNoRequestedActions(t *testing.T) {
	var output bytes.Buffer
	exitCode := run(nil, &output)
	require.NotZero(t, exitCode)
	require.Contains(t, output.String(), "choose --migrate and/or --provision")
}
