package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"tiny-rag-mcp-adapter/internal/config"
	"tiny-rag-mcp-adapter/internal/httpserver"
	"tiny-rag-mcp-adapter/internal/mcpserver"
	"tiny-rag-mcp-adapter/internal/metrics"
	"tiny-rag-mcp-adapter/internal/tinyrag"
	"tiny-rag-mcp-adapter/internal/tools"
)

// main 是适配器进程入口，后续任务会在这里装配配置、MCP 服务和 HTTP 服务。
func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run 承载可测试的启动逻辑，避免把依赖装配直接写死在 main 里。
func run(ctx context.Context) error {
	_ = ctx
	// 配置读取集中在启动期完成，避免 MCP tool 调用时才发现环境变量缺失。
	cfg, err := config.LoadFromEnv()
	if err != nil {
		return err
	}

	// 核心服务只通过 HTTP 调用 tiny_rag，不直接依赖 Python 代码或本地数据库。
	registry := metrics.NewRegistry()
	upstream := tinyrag.NewClient(cfg.HTTPBaseURL, cfg.HTTPAPIKey, cfg.Timeout)
	service := tools.NewService(cfg, upstream, registry)
	mcpServer := mcpserver.NewServer(service)

	// HTTP 层同时承载 MCP endpoint 和运维 endpoint。
	handler := httpserver.New(httpserver.StreamableHandler(mcpServer), service, registry)
	server := &http.Server{
		Addr:              listenAddr(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return server.ListenAndServe()
}

func listenAddr() string {
	if value := os.Getenv("TINY_RAG_MCP_LISTEN_ADDR"); value != "" {
		return value
	}
	return ":8080"
}
