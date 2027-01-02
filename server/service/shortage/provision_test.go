package shortage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMenusOpenExistingPages(t *testing.T) {
	require.Len(t, Menus, 2)
	require.Equal(t, uint(0), Menus[0].MenuLevel)
	require.Equal(t, uint(1), Menus[1].MenuLevel)
	for _, menu := range Menus {
		_, err := os.Stat(filepath.Join("../../../web/src", menu.Component))
		require.NoError(t, err, menu.Name)
	}
}
