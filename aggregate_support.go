package main

import "github.com/opencode-sig/go-middleware/logger"

// firstNonEmpty 返回参数列表中第一个非空字符串，常用于命令行参数与默认值合并。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// prepareLoggerConfig 补齐聚合入口日志配置，统一控制服务名、文件前缀和输出格式。
func prepareLoggerConfig(cfg logger.Config, serviceName, filePrefix string) logger.Config {
	cfg.ServiceName = serviceName
	cfg.FilePrefix = filePrefix
	if !cfg.EnableStdout && !cfg.EnableFile {
		cfg.EnableFile = true
	}
	cfg.EnableStdout = true
	cfg.Format = "console"
	return cfg
}
