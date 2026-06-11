package main

import (
	"context"
	"fmt"
	"os"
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
	return nil
}
