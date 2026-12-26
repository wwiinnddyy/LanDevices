//go:build !windows && !darwin && !linux

package cleaner

import (
	"context"
	"os"
	"runtime"
	"time"
)

type otherProvider struct{}

func platformProvider() Provider { return otherProvider{} }

func (otherProvider) PlatformName() string {
	return runtime.GOOS + " (" + runtime.GOARCH + ")"
}

func (otherProvider) Targets() []Target {
	cacheDir, _ := os.UserCacheDir()
	return []Target{
		{
			ID:              "other-temp",
			Name:            "用户临时文件",
			Description:     "清理系统临时目录中超过 1 小时的无用文件。",
			Icon:            "folder",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          time.Hour,
			Roots:           dedupePaths([]string{os.TempDir()}),
		},
		{
			ID:              "other-cache",
			Name:            "应用缓存",
			Description:     "清理用户缓存目录（默认不勾选）。",
			Icon:            "sparkles",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          30 * time.Minute,
			Roots:           dedupePaths([]string{cacheDir}),
		},
	}
}

func (otherProvider) QuerySpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}

func (otherProvider) CleanSpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}
