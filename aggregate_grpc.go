package main

import (
	"context"
	"fmt"
	"sort"

	assetserver "github.com/kun-sig/zhisuoV2/internal/asset"
	"github.com/kun-sig/zhisuoV2/internal/bootstrap"
	iamserver "github.com/kun-sig/zhisuoV2/internal/iam"
	"github.com/kun-sig/zhisuoV2/internal/module"
	platformserver "github.com/kun-sig/zhisuoV2/internal/platform"
	questionbankserver "github.com/kun-sig/zhisuoV2/internal/questionbank"
	appconfig "github.com/kun-sig/zhisuoV2/internal/shared/config"
	"github.com/opencode-sig/go-middleware/logger"
	"github.com/opencode-sig/go-middleware/micro/grpcsvc"
	"google.golang.org/grpc"
)

// startGRPCGroup 根据服务组配置批量启动全部领域 gRPC 服务。
func startGRPCGroup(
	ctx context.Context,
	configPath string,
	cfg appconfig.GRPCServiceGroupConfig,
	deps *bootstrap.Bootstrap,
) (*grpcsvc.Group, error) {
	if deps == nil || deps.App() == nil {
		return nil, fmt.Errorf("聚合 bootstrap 未初始化")
	}

	app := deps.App()
	reg, err := app.Registry()
	if err != nil {
		return nil, fmt.Errorf("初始化注册中心失败: %w", err)
	}

	groupOptions := make([]grpcsvc.GroupOption, 0, len(cfg.Services)*2)
	for _, service := range cfg.Services {
		register, err := grpcRegisterByName(ctx, service.Name, deps)
		if err != nil {
			return nil, err
		}

		groupOptions = append(groupOptions,
			grpcsvc.WithGroupRegistry(service.Name, reg),
			grpcsvc.WithGroupRegister(service.Name, register),
		)
	}

	group, err := grpcsvc.NewGroupFromFile(configPath, groupOptions...)
	if err != nil {
		return nil, fmt.Errorf("初始化 gRPC 服务组失败: %w", err)
	}

	if err := group.Start(ctx); err != nil {
		return nil, fmt.Errorf("启动 gRPC 服务组失败: %w", err)
	}

	logGroupStatus(ctx, group)
	return group, nil
}

// logGroupStatus 按名称排序输出所有 gRPC 服务的启动状态，便于排查监听地址与注册状态。
func logGroupStatus(ctx context.Context, group *grpcsvc.Group) {
	statuses := group.Statuses()
	names := make([]string, 0, len(statuses))
	for name := range statuses {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		st := statuses[name]
		logger.Infow(ctx, "gRPC 服务启动完成",
			"service", name,
			"state", st.State,
			"listen_address", st.ListenAddress,
			"advertise_address", st.AdvertiseAddress,
		)
	}
}

// grpcRegisterByName 根据模块名返回对应的 gRPC 注册函数。
func grpcRegisterByName(ctx context.Context, name string, deps *bootstrap.Bootstrap) (func(*grpc.Server, map[string]string) error, error) {
	switch name {
	case module.Asset:
		return assetserver.NewRegisterWithBootstrap(ctx, deps), nil
	case module.IAM:
		return iamserver.NewRegisterWithBootstrap(ctx, deps), nil
	case module.Platform:
		return platformserver.NewRegisterWithBootstrap(ctx, deps), nil
	case module.Questionbank:
		return questionbankserver.NewRegisterWithBootstrap(ctx, deps), nil
	default:
		return nil, fmt.Errorf("gRPC 服务 %s 尚未实现聚合启动注册，请先从 grpcsvcs.yaml 移除或补齐模块实现", name)
	}
}
