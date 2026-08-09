package system

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSetUserAuthoritiesRejectsEmptyAuthorityIDs(t *testing.T) {
	err := (&UserService{}).SetUserAuthorities(1, 1, nil)

	require.EqualError(t, err, "at least one authority is required")
}
