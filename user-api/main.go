package main

import (
	"context"
	"flag"
	"log"

	"github.com/kun-sig/zhisuoV2/internal/bootstrap"
	appconfig "github.com/kun-sig/zhisuoV2/internal/shared/config"
	"github.com/kun-sig/zhisuoV2/internal/shared/transport"
	"github.com/kun-sig/zhisuoV2/internal/userapi/route"
	"github.com/opencode-sig/go-middleware/gateway"
	"github.com/opencode-sig/go-middleware/logger"
	"github.com/opencode-sig/go-middleware/middleware"
)

// configFile 指定用户端接入层独立启动时使用的配置文件路径。
var configFile = flag.String("config", "../../configs/services/user-api.yaml", "配置文件路径")

// main 启动用户端接入服务，并负责网关、缓存依赖和下游客户端生命周期管理。
func main() {
	flag.Parse()

	ctx := context.Background()

	cfg, err := appconfig.LoadAPIServiceConfig(*configFile)
	if err != nil {
		log.Fatalf("加载用户端配置失败: %v", err)
	}
	if cfg.Logger.ServiceName == "" {
		cfg.Logger.ServiceName = cfg.App.Name
	}
	if !cfg.Logger.EnableStdout && !cfg.Logger.EnableFile {
		cfg.Logger.EnableStdout = true
		cfg.Logger.EnableFile = true
	}
	if _, err := logger.InitGlobal(cfg.Logger); err != nil {
		log.Fatalf("初始化用户端日志失败: %v", err)
	}
	defer func() { _ = logger.Sync() }()

	gw, err := gateway.New(cfg.Gateway)
	if err != nil {
		log.Fatalf("初始化用户端网关失败: %v", err)
	}
	transport.RegisterPublicRoutes(gw, cfg.App.Name)

	deps, err := bootstrap.New(
		ctx,
		cfg.Middleware,
		bootstrap.WithMiddlewareOptions(middleware.WithRegistry(), middleware.WithRedis()),
		bootstrap.WithRPCAsset(),
		bootstrap.WithRPCQuestionbank(),
	)
	if err != nil {
		log.Fatalf("初始化用户端 bootstrap 失败: %v", err)
	}
	defer func() { _ = deps.Close() }()

	if err := route.Register(gw, cfg, deps); err != nil {
		log.Fatalf("注册用户端路由失败: %v", err)
	}

	if err := gw.Start(ctx); err != nil {
		log.Fatalf("启动用户端网关失败: %v", err)
	}

	logger.Infow(ctx, "用户端接入服务启动完成",
		"service", cfg.App.Name,
		"listen", gw.ListenAddress(),
		"base_path", gw.BasePath(),
	)

	if err := gw.WaitForShutdown(
		ctx,
		gw.ShutdownTimeout(),
		gateway.WithAfterShutdown(func(stopCtx context.Context) error {
			return deps.Close()
		}),
	); err != nil {
		log.Fatalf("用户端网关关闭失败: %v", err)
	}
}
