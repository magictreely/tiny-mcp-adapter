package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tiny-rag-mcp-adapter/internal/formatting"
	"tiny-rag-mcp-adapter/internal/tools"
)

// NewServer 注册 rag_search 和 rag_health 两个 MCP 工具。
func NewServer(service *tools.Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "tiny-rag-mcp-adapter", Version: "0.1.0"}, nil)
	mcp.AddTool[tools.SearchInput, formatting.Output](server, &mcp.Tool{
		Name:         "rag_search",
		Title:        "RAG Search",
		Description:  "Search configured tiny_rag knowledge evidence. The result is retrieved evidence, not a final answer.",
		InputSchema:  RagSearchInputSchema(),
		OutputSchema: RagSearchOutputSchema(),
	}, searchHandler(service))
	mcp.AddTool[struct{}, tools.HealthOutput](server, &mcp.Tool{
		Name:         "rag_health",
		Title:        "RAG Health",
		Description:  "Check the MCP adapter and upstream tiny_rag health through the MCP path.",
		InputSchema:  map[string]any{"type": "object", "additionalProperties": false},
		OutputSchema: RagHealthOutputSchema(),
	}, healthHandler(service))
	return server
}

// searchHandler 把 MCP 请求转成 Service 调用，并返回 structuredContent 和 fallback text。
func searchHandler(service *tools.Service) mcp.ToolHandlerFor[tools.SearchInput, formatting.Output] {
	return func(ctx context.Context, req *mcp.CallToolRequest, input tools.SearchInput) (*mcp.CallToolResult, formatting.Output, error) {
		out, fallback, err := service.RagSearch(ctx, input)
		if err != nil {
			return nil, formatting.Output{}, err
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: fallback}},
		}, out, nil
	}
}

// healthHandler 把 rag_health MCP 请求转成 Service 调用。
func healthHandler(service *tools.Service) mcp.ToolHandlerFor[struct{}, tools.HealthOutput] {
	return func(ctx context.Context, req *mcp.CallToolRequest, input struct{}) (*mcp.CallToolResult, tools.HealthOutput, error) {
		out, err := service.RagHealth(ctx)
		if err != nil {
			return nil, tools.HealthOutput{}, err
		}
		return nil, out, nil
	}
}
