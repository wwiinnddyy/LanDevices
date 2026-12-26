//go:build linux

package av

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

func newPlatformEngine() Engine {
	return &zavEngine{binPath: findZav()}
}

type zavEngine struct {
	binPath string
}

func (z *zavEngine) Name() string { return "zav (Zig)" }

func (z *zavEngine) Status(context.Context) Status {
	if z.binPath != "" {
		return Status{
			EngineName: "zav (Zig)",
			Available:  true,
			Enabled:    false,
			Detail:     "已检测到 Zig zav 程序（" + z.binPath + "），待对接扫描与特征库参数",
		}
	}
	return Status{
		EngineName: "zav (Zig)",
		Available:  false,
		Enabled:    false,
		Detail:     "Linux 端计划内置 Zig zav 引擎（zig-utils/zig-anti-virus，不使用 Rust）；当前未检测到 zav",
	}
}

func (z *zavEngine) Scan(context.Context, ScanType, string) (ScanResult, error) {
	return ScanResult{}, ErrNotAvailable
}

func (z *zavEngine) UpdateSignatures(context.Context) (string, error) {
	return "", ErrNotAvailable
}

func (z *zavEngine) ListThreats(context.Context) ([]Threat, error) {
	return nil, nil
}

func findZav() string {
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "sidecar", "zav", "zav")
		if st, sErr := os.Stat(cand); sErr == nil && !st.IsDir() {
			return cand
		}
	}
	for _, p := range []string{"/opt/zav/zav", "/usr/local/bin/zav", "/usr/bin/zav"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath("zav"); err == nil {
		return p
	}
	return ""
}
