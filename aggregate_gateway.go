package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	adminroute "github.com/kun-sig/zhisuoV2/internal/adminapi/route"
	"github.com/kun-sig/zhisuoV2/internal/bootstrap"
	appconfig "github.com/kun-sig/zhisuoV2/internal/shared/config"
	"github.com/kun-sig/zhisuoV2/internal/shared/transport"
	userroute "github.com/kun-sig/zhisuoV2/internal/userapi/route"
	"github.com/opencode-sig/go-middleware/gateway"
	"github.com/opencode-sig/go-middleware/logger"
	"github.com/opencode-sig/go-middleware/middleware"
)

// shutdowner 抽象可被聚合入口统一关闭的运行对象。
type shutdowner interface {
	// Name 返回运行对象名称，用于关闭阶段的日志标识。
	Name() string
	// Stop 在给定上下文内执行优雅关闭。
	Stop(context.Context) error
}

// closeAll 顺序关闭一组可关闭资源，并汇总错误。
type closeAll []io.Closer

// Close 关闭全部资源。
func (items closeAll) Close() error {
	var errs []error
	for _, item := range items {
		if item == nil {
			continue
		}
		if err := item.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// startedGateway 记录已经启动成功的 HTTP 接入层实例及其依赖。
type startedGateway struct {
	// name 是当前接入层服务名称，用于日志输出与关闭顺序识别。
	name string
	// server 是已经启动的 HTTP 网关实例。
	server *gateway.Server
	// clients 保存接入层创建的下游客户端集合，关闭时统一回收。
	clients interface{ Close() error }
}

// Name 返回当前网关实例的逻辑服务名。
func (g *startedGateway) Name() string {
	return g.name
}

// Stop 依次关闭网关服务和下游客户端，并汇总关闭过程中的错误。
func (g *startedGateway) Stop(ctx context.Context) error {
	var errs []error
	if g.server != nil {
		if err := g.server.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s 网关关闭失败: %w", g.name, err))
		}
	}
	if g.clients != nil {
		if err := g.clients.Close(); err != nil {
			errs = append(errs, fmt.Errorf("%s 下游客户端关闭失败: %w", g.name, err))
		}
	}
	return errors.Join(errs...)
}

// startAggregateGateway 在聚合模式下启动一个共享 gateway，统一承载 admin-api 与 user-api。
func startAggregateGateway(
	ctx context.Context,
	cfg appconfig.APIBootstrapConfig,
	middlewareCfg middleware.Config,
	app *middleware.App,
) (*startedGateway, error) {
	gw, err := gateway.New(cfg.Gateway)
	if err != nil {
		return nil, fmt.Errorf("初始化聚合 gateway 失败: %w", err)
	}

	adminDeps, err := bootstrap.NewWithApp(ctx, app, bootstrap.WithRPCAsset(), bootstrap.WithRPCIAM(), bootstrap.WithRPCPlatform(), bootstrap.WithRPCQuestionbank())
	if err != nil {
		return nil, fmt.Errorf("初始化 admin-api bootstrap 失败: %w", err)
	}
	userDeps, err := bootstrap.NewWithApp(ctx, app, bootstrap.WithRPCAsset(), bootstrap.WithRPCQuestionbank())
	if err != nil {
		_ = adminDeps.Close()
		return nil, fmt.Errorf("初始化 user-api bootstrap 失败: %w", err)
	}

	transport.RegisterPublicRoutes(gw, "aggregate-gateway")

	apiCfg := appconfig.APIServiceConfig{App: cfg.Admin.App, Middleware: middlewareCfg, Gateway: cfg.Gateway}
	if err := adminroute.Register(gw, apiCfg, adminDeps); err != nil {
		_ = userDeps.Close()
		_ = adminDeps.Close()
		return nil, fmt.Errorf("注册 admin-api 路由失败: %w", err)
	}

	apiCfg = appconfig.APIServiceConfig{
		App:        cfg.User.App,
		Middleware: middlewareCfg,
		Gateway:    cfg.Gateway,
	}
	if err := userroute.Register(gw, apiCfg, userDeps); err != nil {
		_ = userDeps.Close()
		_ = adminDeps.Close()
		return nil, fmt.Errorf("注册 user-api 路由失败: %w", err)
	}

	if err := gw.Start(ctx); err != nil {
		_ = userDeps.Close()
		_ = adminDeps.Close()
		return nil, fmt.Errorf("启动聚合 gateway 失败: %w", err)
	}

	logger.Infow(ctx, "聚合 gateway 启动完成",
		"listen", gw.ListenAddress(),
		"base_path", gw.BasePath(),
	)

	return &startedGateway{
		name:    "aggregate-gateway",
		server:  gw,
		clients: closeAll{adminDeps, userDeps},
	}, nil
}
