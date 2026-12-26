//go:build darwin

package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type darwinProvider struct{}

func platformProvider() Provider { return darwinProvider{} }

func (darwinProvider) PlatformName() string {
	return "macOS (" + runtime.GOARCH + ")"
}

func (darwinProvider) Targets() []Target {
	home, _ := os.UserHomeDir()
	caches := ""
	logs := ""
	trash := ""
	if home != "" {
		caches = filepath.Join(home, "Library", "Caches")
		logs = filepath.Join(home, "Library", "Logs")
		trash = filepath.Join(home, ".Trash")
	}

	var browserCache []string
	var devCache []string
	if home != "" {
		browserCache = []string{
			filepath.Join(caches, "Google", "Chrome"),
			filepath.Join(caches, "Microsoft Edge"),
			filepath.Join(caches, "Firefox", "Profiles"),
		}
		devCache = []string{
			filepath.Join(caches, "go-build"),
			filepath.Join(home, ".npm", "_cacache"),
			filepath.Join(caches, "pip"),
		}
	}

	return []Target{
		{
			ID:              "mac-user-temp",
			Name:            "用户临时文件",
			Description:     "清理当前用户临时目录中超过 1 小时的无用文件。",
			Icon:            "folder",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          time.Hour,
			OnlyCurrentUID:  true,
			Roots:           dedupePaths([]string{os.TempDir(), "/private/var/tmp"}),
		},
		{
			ID:              "mac-user-caches",
			Name:            "应用缓存",
			Description:     "清理 ~/Library/Caches 中的通用缓存（不含浏览器与开发缓存）。",
			Icon:            "sparkles",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          30 * time.Minute,
			Roots:           dedupePaths([]string{caches}),
			ExcludeNames:    []string{"Google", "Microsoft Edge", "Firefox", "go-build", "pip"},
		},
		{
			ID:              "mac-user-logs",
			Name:            "用户日志与诊断报告",
			Description:     "清理 ~/Library/Logs 中超过 24 小时的历史日志与崩溃报告。",
			Icon:            "file-warning",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          24 * time.Hour,
			Roots:           dedupePaths([]string{logs}),
		},
		{
			ID:              "mac-browser-cache",
			Name:            "浏览器网页缓存",
			Description:     "清理 Chrome / Edge / Firefox 本地缓存。",
			Icon:            "globe",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          10 * time.Minute,
			Roots:           dedupePaths(browserCache),
		},
		{
			ID:              "mac-dev-cache",
			Name:            "开发者构建缓存",
			Description:     "清理 Go、npm、pip 本地缓存（默认不勾选）。",
			Icon:            "code",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          0,
			Roots:           dedupePaths(devCache),
		},
		{
			ID:              "mac-trash",
			Name:            "废纸篓",
			Description:     "清理 ~/.Trash 中的已删除文件（操作不可撤销，默认不勾选）。",
			Icon:            "trash-2",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          0,
			Roots:           dedupePaths([]string{trash}),
		},
	}
}

func (darwinProvider) QuerySpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}

func (darwinProvider) CleanSpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}
