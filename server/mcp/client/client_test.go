package client

import (
	"context"
	"fmt"
	"os"
	"testing"

	mcpClient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestMcpClientConnection(t *testing.T) {
	skipMCPIntegration(t)
	c := newTestClient(t)
	defer c.Close()
}

func TestTools(t *testing.T) {
	skipMCPIntegration(t)
	t.Run("currentTime", func(t *testing.T) {
		c := newTestClient(t)
		defer c.Close()
		ctx := context.Background()

		request := mcp.CallToolRequest{}
		request.Params.Name = "currentTime"
		request.Params.Arguments = map[string]interface{}{
			"timezone": "UTC+8",
		}

		result, err := c.CallTool(ctx, request)
		if err != nil {
			t.Fatalf("call tool: %v", err)
		}

		if len(result.Content) != 1 {
			t.Errorf("expected one content item, got %d", len(result.Content))
		}
		if content, ok := result.Content[0].(mcp.TextContent); ok {
			t.Logf("text content: %s", content.Text)
		} else {
			t.Logf("content: %+v", content)
		}
	})

	t.Run("getNickname", func(t *testing.T) {
		c := newTestClient(t)
		defer c.Close()
		ctx := context.Background()

		initRequest := mcp.InitializeRequest{}
		initRequest.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
		initRequest.Params.ClientInfo = mcp.Implementation{
			Name:    "test-client",
			Version: "1.0.0",
		}

		_, err := c.Initialize(ctx, initRequest)
		if err != nil {
			t.Fatalf("initialize: %v", err)
		}

		request := mcp.CallToolRequest{}
		request.Params.Name = "getNickname"
		request.Params.Arguments = map[string]interface{}{
			"username": "admin",
		}

		result, err := c.CallTool(ctx, request)
		if err != nil {
			t.Fatalf("call tool: %v", err)
		}

		if len(result.Content) != 1 {
			t.Errorf("expected one content item, got %d", len(result.Content))
		}
		if content, ok := result.Content[0].(mcp.TextContent); ok {
			t.Logf("text content: %s", content.Text)
		} else {
			t.Logf("content: %+v", content)
		}
	})
}

func TestGetTools(t *testing.T) {
	skipMCPIntegration(t)
	c := newTestClient(t)
	defer c.Close()
	ctx := context.Background()

	toolsRequest := mcp.ListToolsRequest{}
	toolListResult, err := c.ListTools(ctx, toolsRequest)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	for i := range toolListResult.Tools {
		tool := toolListResult.Tools[i]
		fmt.Printf("tool name: %s\n", tool.Name)
		fmt.Printf("tool description: %s\n", tool.Description)

		if tool.InputSchema.Properties != nil {
			fmt.Println("parameters:")
			for paramName, prop := range tool.InputSchema.Properties {
				required := "no"
				for _, reqField := range tool.InputSchema.Required {
					if reqField == paramName {
						required = "yes"
						break
					}
				}
				propMap, _ := prop.(map[string]any)
				fmt.Printf("  - %s (type: %v, description: %v, required: %s)\n", paramName, propMap["type"], propMap["description"], required)
			}
		} else {
			fmt.Println("tool has no parameters")
		}
		fmt.Println("-------------------")
	}
}

func newTestClient(t *testing.T) *mcpClient.Client {
	t.Helper()
	c, err := NewClient("http://localhost:8888/sse", "test-client", "1.0.0", "gin-vue-admin MCP??")
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	return c
}

func skipMCPIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("RUN_MCP_INTEGRATION_TESTS") != "1" {
		t.Skip("set RUN_MCP_INTEGRATION_TESTS=1 to run MCP integration tests")
	}
}
