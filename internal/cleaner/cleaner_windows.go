//go:build windows

package cleaner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	shell32               = syscall.NewLazyDLL("shell32.dll")
	procSHQueryRecycleBin = shell32.NewProc("SHQueryRecycleBinW")
	procSHEmptyRecycleBin = shell32.NewProc("SHEmptyRecycleBinW")
)

const (
	sherbNoConfirmation = 0x00000001
	sherbNoProgressUI   = 0x00000002
	sherbNoSound        = 0x00000004
)

type shQueryRBInfo struct {
	cbSize      uint32
	i64Size     int64
	i64NumItems int64
}

type windowsProvider struct{}

func platformProvider() Provider { return windowsProvider{} }

func (windowsProvider) PlatformName() string {
	return "Windows (" + runtime.GOARCH + ")"
}

func (windowsProvider) Targets() []Target {
	localAppData := os.Getenv("LOCALAPPDATA")
	winDir := os.Getenv("WINDIR")
	if winDir == "" {
		winDir = os.Getenv("SystemRoot")
	}

	userTemp := []string{os.TempDir()}
	if localAppData != "" {
		userTemp = append(userTemp, filepath.Join(localAppData, "Temp"))
	}

	var sysTemp []string
	if winDir != "" {
		sysTemp = append(sysTemp, filepath.Join(winDir, "Temp"))
	}

	var crashDumps []string
	if localAppData != "" {
		crashDumps = append(crashDumps,
			filepath.Join(localAppData, "CrashDumps"),
			filepath.Join(localAppData, "Microsoft", "Windows", "WER", "ReportArchive"),
			filepath.Join(localAppData, "Microsoft", "Windows", "WER", "ReportQueue"),
		)
	}

	var systemCache []string
	if localAppData != "" {
		systemCache = append(systemCache,
			filepath.Join(localAppData, "Microsoft", "Windows", "INetCache"),
			filepath.Join(localAppData, "D3DSCache"),
		)
	}

	var browserCache []string
	if localAppData != "" {
		browserCache = append(browserCache,
			filepath.Join(localAppData, "Google", "Chrome", "User Data", "Default", "Cache"),
			filepath.Join(localAppData, "Google", "Chrome", "User Data", "Default", "Code Cache"),
			filepath.Join(localAppData, "Google", "Chrome", "User Data", "Default", "GPUCache"),
			filepath.Join(localAppData, "Microsoft", "Edge", "User Data", "Default", "Cache"),
			filepath.Join(localAppData, "Microsoft", "Edge", "User Data", "Default", "Code Cache"),
			filepath.Join(localAppData, "Microsoft", "Edge", "User Data", "Default", "GPUCache"),
		)
	}

	var devCache []string
	if localAppData != "" {
		devCache = append(devCache,
			filepath.Join(localAppData, "go-build"),
			filepath.Join(localAppData, "npm-cache"),
			filepath.Join(localAppData, "pip", "cache"),
		)
	}

	targets := []Target{
		{
			ID:              "win-user-temp",
			Name:            "用户临时文件",
			Description:     "清理当前用户 Temp 目录中超过 1 小时的无用临时文件。",
			Icon:            "folder",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          time.Hour,
			Roots:           dedupePaths(userTemp),
		},
		{
			ID:              "win-sys-temp",
			Name:            "系统临时目录",
			Description:     "清理 Windows\\Temp 中超过 1 小时的临时文件（无权限或占用项自动跳过）。",
			Icon:            "hard-drive",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          time.Hour,
			Roots:           dedupePaths(sysTemp),
		},
		{
			ID:              "win-crash-dumps",
			Name:            "崩溃转储与错误报告",
			Description:     "清理应用崩溃生成的 DMP 文件与 Windows 错误报告归档。",
			Icon:            "file-warning",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          0,
			Roots:           dedupePaths(crashDumps),
		},
		{
			ID:              "win-system-cache",
			Name:            "系统网络与着色器缓存",
			Description:     "清理 INetCache 与 Direct3D 着色器缓存，释放磁盘空间。",
			Icon:            "sparkles",
			Risk:            RiskSafe,
			DefaultSelected: true,
			MinAge:          30 * time.Minute,
			Roots:           dedupePaths(systemCache),
		},
		{
			ID:              "win-browser-cache",
			Name:            "浏览器网页缓存",
			Description:     "清理 Chrome / Edge 默认配置下的页面、脚本与 GPU 缓存。",
			Icon:            "globe",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          10 * time.Minute,
			Roots:           dedupePaths(browserCache),
		},
		{
			ID:              "win-dev-cache",
			Name:            "开发者构建缓存",
			Description:     "清理 Go、npm、pip 本地缓存（默认不勾选，清理后下次构建会变慢）。",
			Icon:            "code",
			Risk:            RiskCaution,
			DefaultSelected: false,
			MinAge:          0,
			Roots:           dedupePaths(devCache),
		},
		{
			ID:              "win-recycle-bin",
			Name:            "系统回收站",
			Description:     "清空 Windows 回收站中的已删除文件（操作不可撤销，默认不勾选）。",
			Icon:            "trash-2",
			Risk:            RiskCaution,
			DefaultSelected: false,
			Special:         SpecialRecycleBin,
		},
	}
	return targets
}

func (windowsProvider) QuerySpecial(_ context.Context, t Target) (int, int64, error) {
	if t.Special != SpecialRecycleBin {
		return 0, 0, nil
	}
	var info shQueryRBInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	r1, _, err := procSHQueryRecycleBin.Call(0, uintptr(unsafe.Pointer(&info)))
	if r1 != 0 {
		return 0, 0, fmt.Errorf("查询回收站失败 (HRESULT 0x%x): %w", uint32(r1), err)
	}
	if info.i64NumItems < 0 {
		info.i64NumItems = 0
	}
	if info.i64Size < 0 {
		info.i64Size = 0
	}
	return int(info.i64NumItems), info.i64Size, nil
}

func (p windowsProvider) CleanSpecial(ctx context.Context, t Target) (int, int64, error) {
	if t.Special != SpecialRecycleBin {
		return 0, 0, nil
	}
	files, size, qErr := p.QuerySpecial(ctx, t)
	if qErr != nil {
		return 0, 0, qErr
	}
	if files == 0 && size == 0 {
		return 0, 0, nil
	}
	flags := uintptr(sherbNoConfirmation | sherbNoProgressUI | sherbNoSound)
	r1, _, err := procSHEmptyRecycleBin.Call(0, 0, flags)
	if r1 != 0 {
		// Windows returns E_UNEXPECTED when the Recycle Bin is already empty.
		if uint32(r1) == 0x8000FFFF {
			return 0, 0, nil
		}
		return 0, 0, fmt.Errorf("清空回收站失败 (HRESULT 0x%x): %w", uint32(r1), err)
	}
	return files, size, nil
}
