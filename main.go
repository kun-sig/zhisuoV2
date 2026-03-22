package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/kun-sig/zhisuoV2/internal/aggregateapp"
)

var (
	// startupTimeout 控制聚合入口启动全部子服务的超时时间。
	startupTimeout = flag.Duration("startup-timeout", 20*time.Second, "启动超时时间")
	// shutdownTimeout 控制优雅关闭全部子服务时的最长等待时间。
	shutdownTimeout = flag.Duration("shutdown-timeout", 15*time.Second, "关闭超时时间")
	// aggregateOptions 保存聚合启动所需的配置路径参数。
	aggregateOptions = aggregateapp.RegisterFlags(flag.CommandLine, aggregateapp.Options{
		ConfigDir: "../configs",
	})
)

// main 是 cmd 目录下的聚合启动入口，兼容在当前目录直接执行 `go run main.go`。
func main() {
	flag.Parse()

	ctx, stopSignal := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignal()

	if err := aggregateapp.Run(ctx, *aggregateOptions, startupTimeout.Milliseconds(), shutdownTimeout.Milliseconds()); err != nil {
		log.Fatalf("聚合启动失败: %v", err)
	}
}
