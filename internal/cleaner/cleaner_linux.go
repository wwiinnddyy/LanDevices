//go:build linux

package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type linuxProvider struct{}

func platformProvider() Provider { return linuxProvider{} }

func (linuxProvider) PlatformName() string {
	return "Linux (" + runtime.GOARCH + ")"
}

func (linuxProvider) Targets() []Target {
	home, _ := os.UserHomeDir()
	cacheHome := os.Getenv("XDG_CACHE_HOME")
	if cacheHome == "" && home != "" {
		cacheHome = filepath.Join(home, ".cache")
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}

	var thumbs, browserCache, devCache, trash []string
	if cacheHome != "" {
		thumbs = []string{filepath.Join(cacheHome, "thumbnails")}
		browserCache = []string{
			filepath.Join(cacheHome, "google-chrome"),
			filepath.Join(cacheHome, "chromium"),
			filepath.Join(cacheHome, "microsoft-edge"),
			filepath.Join(cacheHome, "mozilla"),
		}
		devCache = []string{
			filepath.Join(cacheHome, "go-build"),
			filepath.Join(cacheHome, "pip"),
		}
	}
	if home != "" {
		devCache = append(devCache, filepath.Join(home, ".npm", "_cacache"))
	}
	if dataHome != "" {
		trash = []string{
			filepath.Join(dataHome, "Trash", "files"),
			filepath.Join(dataHome, "Trash", "info"),
		}
	}

	return []Target{
		{
			ID:              "linux-temp",
			Name:            "用户临时文件",
			Description:     "仅清理 /tmp 及临时目录中属于当前用户且超过 1 小时的文件。",
			Icon:            "folder",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          time.Hour,
			OnlyCurrentUID:  true,
			Roots:           dedupePaths([]string{os.TempDir(), "/tmp"}),
		},
		{
			ID:              "linux-thumbnails",
			Name:            "缩略图缓存",
			Description:     "清理 ~/.cache/thumbnails 中缓存的文件与图片缩略图。",
			Icon:            "sparkles",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          0,
			Roots:           dedupePaths(thumbs),
		},
		{
			ID:              "linux-user-cache",
			Name:            "应用缓存",
			Description:     "清理 XDG 缓存目录中的通用缓存（不含缩略图、浏览器与开发缓存）。",
			Icon:            "hard-drive",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          30 * time.Minute,
			Roots:           dedupePaths([]string{cacheHome}),
			ExcludeNames:    []string{"thumbnails", "google-chrome", "chromium", "microsoft-edge", "mozilla", "go-build", "pip"},
		},
		{
			ID:              "linux-browser-cache",
			Name:            "浏览器网页缓存",
			Description:     "清理 Chrome / Chromium / Edge / Firefox 本地缓存。",
			Icon:            "globe",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          10 * time.Minute,
			Roots:           dedupePaths(browserCache),
		},
		{
			ID:              "linux-dev-cache",
			Name:            "开发者构建缓存",
			Description:     "清理 Go、npm、pip 本地缓存（默认不勾选）。",
			Icon:            "code",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          0,
			Roots:           dedupePaths(devCache),
		},
		{
			ID:              "linux-trash",
			Name:            "回收站",
			Description:     "清理 XDG Trash 目录中的已删除文件（操作不可撤销，默认不勾选）。",
			Icon:            "trash-2",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          0,
			Roots:           dedupePaths(trash),
		},
	}
}

func (linuxProvider) QuerySpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}

func (linuxProvider) CleanSpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}
