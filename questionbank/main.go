package main

import (
	"context"
	"flag"
	"log"

	"github.com/kun-sig/zhisuoV2/internal/bootstrap"
	questionbankserver "github.com/kun-sig/zhisuoV2/internal/questionbank"
	appconfig "github.com/kun-sig/zhisuoV2/internal/shared/config"
	"github.com/opencode-sig/go-middleware/logger"
	"github.com/opencode-sig/go-middleware/micro/grpcsvc"
	"github.com/opencode-sig/go-middleware/middleware"
)

// configFile 指定题库领域服务独立启动时使用的配置文件路径。
var configFile = flag.String("config", "../../configs/services/questionbank.yaml", "配置文件路径")

// main 启动题库领域服务，并负责中间件、注册中心与 gRPC 服务生命周期管理。
func main() {
	flag.Parse()

	ctx := context.Background()

	cfg, err := appconfig.LoadRPCServiceConfig(*configFile)
	if err != nil {
		log.Fatalf("加载 questionbank 配置失败: %v", err)
	}
	if cfg.Logger.ServiceName == "" {
		cfg.Logger.ServiceName = cfg.App.Name
	}
	if !cfg.Logger.EnableStdout && !cfg.Logger.EnableFile {
		cfg.Logger.EnableStdout = true
		cfg.Logger.EnableFile = true
	}
	if _, err := logger.InitGlobal(cfg.Logger); err != nil {
		log.Fatalf("初始化 questionbank 日志失败: %v", err)
	}
	defer func() { _ = logger.Sync() }()

	deps, err := bootstrap.New(
		ctx,
		cfg.Middleware,
		bootstrap.WithMiddlewareOptions(
			middleware.WithRegistry(),
			middleware.WithMySQL(),
			middleware.WithRedis(),
		),
	)
	if err != nil {
		log.Fatalf("初始化 questionbank bootstrap 失败: %v", err)
	}
	defer func() { _ = deps.Close() }()

	reg, err := deps.App().Registry()
	if err != nil {
		log.Fatalf("初始化 questionbank 注册中心失败: %v", err)
	}

	cfg.GRPC.Registry = reg
	cfg.GRPC.RegisterWithMetadata = questionbankserver.NewRegisterWithBootstrap(ctx, deps)

	manager, err := grpcsvc.New(cfg.GRPC)
	if err != nil {
		log.Fatalf("初始化 questionbank gRPC 服务失败: %v", err)
	}

	if err := manager.Start(ctx); err != nil {
		log.Fatalf("启动 questionbank gRPC 服务失败: %v", err)
	}

	status := manager.Status()
	logger.Infow(ctx, "questionbank 领域服务启动完成",
		"service", cfg.App.Name,
		"listen", status.ListenAddress,
		"advertise", status.AdvertiseAddress,
	)

	if err := manager.WaitForShutdown(ctx, 0); err != nil {
		log.Fatalf("关闭 questionbank gRPC 服务失败: %v", err)
	}
}
