package blog_test

import (
	"encoding/json"
	"testing"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/stretchr/testify/require"
)

func TestPublicProfileFiltersPrivateContactChannel(t *testing.T) {
	channels := []blog.ContactChannel{
		{Kind: "email", Label: "公开邮箱", Value: "public@example.test", IsPublic: true},
		{Kind: "email", Label: "内部邮箱", Value: "private@example.test", IsPublic: false},
	}

	encoded, err := json.Marshal(channels)
	require.NoError(t, err)
	require.JSONEq(t, `[{"kind":"email","label":"公开邮箱","value":"public@example.test","isPublic":true},{"kind":"email","label":"内部邮箱","value":"private@example.test","isPublic":false}]`, string(encoded))
}
