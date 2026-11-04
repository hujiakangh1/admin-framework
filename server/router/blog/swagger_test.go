package blog_test

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/docs"
	blogRouter "github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestReconciledSwaggerMatchesBlogAndIntegrationRoutes(t *testing.T) {
	type document struct {
		Paths       map[string]interface{} `json:"paths" yaml:"paths"`
		Definitions map[string]interface{} `json:"definitions" yaml:"definitions"`
	}
	var jsonDoc, yamlDoc, runtimeDoc document
	jsonData, err := os.ReadFile("../../docs/swagger.json")
	require.NoError(t, err)
	yamlData, err := os.ReadFile("../../docs/swagger.yaml")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(jsonData, &jsonDoc))
	require.NoError(t, yaml.Unmarshal(yamlData, &yamlDoc))
	require.NoError(t, json.Unmarshal([]byte(docs.SwaggerInfo.ReadDoc()), &runtimeDoc))
	jsonNormalized, err := json.Marshal(jsonDoc)
	require.NoError(t, err)
	yamlNormalized, err := json.Marshal(yamlDoc)
	require.NoError(t, err)
	runtimeNormalized, err := json.Marshal(runtimeDoc)
	require.NoError(t, err)
	require.JSONEq(t, string(jsonNormalized), string(yamlNormalized))
	require.JSONEq(t, string(jsonNormalized), string(runtimeNormalized))

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	private, public := engine.Group(""), engine.Group("")
	new(blogRouter.RouterGroup).InitBlogRouter(private, public)
	new(integrationRouter.KingdeeLingxingRouter).InitKingdeeLingxingRouter(private)
	parameter := regexp.MustCompile(`:([a-zA-Z]+)`)
	for _, route := range engine.Routes() {
		path := parameter.ReplaceAllString(route.Path, `{$1}`)
		item, ok := jsonDoc.Paths[path].(map[string]interface{})
		require.True(t, ok, route.Method+" "+path)
		operation, ok := item[strings.ToLower(route.Method)].(map[string]interface{})
		require.True(t, ok, route.Method+" "+path)
		if strings.HasPrefix(path, "/public/") {
			require.Empty(t, operation["security"], path)
		} else {
			require.NotEmpty(t, operation["security"], path)
		}
	}
}

func TestCertificationSwaggerSeparatesPublicAndAdminFields(t *testing.T) {
	data, err := os.ReadFile("../../docs/swagger.json")
	require.NoError(t, err)
	var doc struct {
		Definitions map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"definitions"`
	}
	require.NoError(t, json.Unmarshal(data, &doc))
	public, found := doc.Definitions["response.PublicCertification"]
	require.True(t, found, "public certification schema must be documented")
	require.Contains(t, public.Properties, "verificationUrl")
	require.NotContains(t, public.Properties, "isPublic")
	admin, found := doc.Definitions["blog.Certification"]
	require.True(t, found)
	require.Contains(t, admin.Properties, "isPublic")
	profile, found := doc.Definitions["response.PublicSiteProfile"]
	require.True(t, found)
	require.Contains(t, profile.Properties, "certifications")
}
