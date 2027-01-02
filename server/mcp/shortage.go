package mcpTool

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/agent"
	"github.com/mark3labs/mcp-go/mcp"
)

func init() {
	for _, definition := range agent.Definitions {
		RegisterTool(&shortageTool{definition})
	}
}

// shortageTool offers a tool of the shortage analysis to MCP clients. It asks
// the main server with the user's token, so the user's permissions apply.
type shortageTool struct{ agent.Definition }

func (s *shortageTool) New() mcp.Tool {
	tool := mcp.NewToolWithRawSchema(s.Name, s.Description, s.Schema)
	mcp.WithReadOnlyHintAnnotation(true)(&tool)
	mcp.WithDestructiveHintAnnotation(false)(&tool)
	return tool
}

func (s *shortageTool) Handle(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	arguments, err := json.Marshal(request.GetArguments())
	if err != nil {
		return nil, fmt.Errorf("读取参数失败: %w", err)
	}
	path, query, err := agent.Request(s.Name, arguments)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	reply, err := getUpstream[json.RawMessage](ctx, path, query)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return textResultWithJSON("", reply.Data)
}
