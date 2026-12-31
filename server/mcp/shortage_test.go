package mcpTool

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/agent"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

func TestShortageToolsAskTheMainServer(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.String()+" "+r.Header.Get("x-token"))
		if r.URL.Path == "/shortage/supply" {
			_, _ = w.Write([]byte(`{"code":7,"msg":"没有物料 WL-999"}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"total":21}}`))
	}))
	defer server.Close()
	old := global.GVA_CONFIG.MCP
	global.GVA_CONFIG.MCP.UpstreamBaseURL, global.GVA_CONFIG.MCP.AuthHeader = server.URL, "x-token"
	t.Cleanup(func() { global.GVA_CONFIG.MCP = old })
	ctx := context.WithValue(context.Background(), authTokenContextKey, "user-token")
	use := func(name string, arguments map[string]any) *mcp.CallToolResult {
		tool, ok := toolRegister[name]
		require.True(t, ok, name)
		result, err := tool.Handle(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: name, Arguments: arguments}})
		require.NoError(t, err)
		return result
	}
	text := func(r *mcp.CallToolResult) string { return r.Content[0].(mcp.TextContent).Text }

	require.Contains(t, text(use("query_shortages", map[string]any{"days": float64(14), "order": "MO-DEMO-0008"})), `"total": 21`)
	use("query_engineering_changes", map[string]any{"number": "ECN-DEMO-0003"})
	use("query_material_history", map[string]any{"material": "WL-014"})
	failed := use("query_material_supply", map[string]any{"material": "WL-999"})
	require.True(t, failed.IsError)
	require.Contains(t, text(failed), "没有物料 WL-999")
	require.Equal(t, []string{
		"GET /shortage/list?days=14&order=MO-DEMO-0008&pageSize=30 user-token",
		"GET /shortage/changes?number=ECN-DEMO-0003 user-token",
		"GET /shortage/material?material=WL-014 user-token",
		"GET /shortage/supply?material=WL-999 user-token",
	}, asked)

	require.True(t, use("query_shortages", map[string]any{"week": 2}).IsError) // not silently ignored
	require.Len(t, asked, 4)
}

func TestShortageToolsAreTheOnesOfTheChat(t *testing.T) {
	for _, d := range agent.Definitions {
		tool := toolRegister[d.Name].New()
		require.Equal(t, d.Description, tool.Description)
		require.JSONEq(t, string(d.Schema), string(tool.RawInputSchema))
		require.True(t, *tool.Annotations.ReadOnlyHint)
	}
}
