package source

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestOpen(t *testing.T) {
	for _, name := range []string{"", "mock"} {
		opened, err := Open(config.Shortage{Source: name, BaseDate: "2027-01-04"}, nil)
		require.NoError(t, err)
		require.IsType(t, &Mock{}, opened)
		require.Equal(t, "2027-01-04", load(t, opened).BaseDate.String())
	}
	for says, wrong := range map[string]config.Shortage{
		"shortage.source":            {Source: "Kingdee "},
		"shortage.base-date":         {BaseDate: "2027/01/04"},
		"shortage.kingdee-config-id": {Source: "kingdee"},
		"shortage.kingdee-fields":    {Source: "kingdee", KingdeeConfigID: 1},
		"materials.form":             {Source: "kingdee", KingdeeConfigID: 1, KingdeeFields: exampleFile},
	} {
		_, err := Open(wrong, nil)
		require.ErrorContains(t, err, says)
	}
	// Old documents must not be judged by a day that is not today.
	_, err := Open(config.Shortage{Source: "kingdee", BaseDate: "2027-01-04", KingdeeConfigID: 1}, nil)
	require.ErrorContains(t, err, "shortage.base-date")
}

// Nothing that is started from the repository may connect to Kingdee.
func TestCommittedConfigurationsUseMockData(t *testing.T) {
	for _, file := range []string{"config.yaml", "config.docker.yaml", "config.init.yaml"} {
		v := viper.New()
		v.SetConfigFile("../../../" + file)
		require.NoError(t, v.ReadInConfig(), file)
		require.True(t, v.IsSet("shortage.source"), file)
		var server config.Server
		require.NoError(t, v.Unmarshal(&server), file)
		opened, err := Open(server.Shortage, nil)
		require.NoError(t, err, file)
		require.IsType(t, &Mock{}, opened, file)
	}
}
