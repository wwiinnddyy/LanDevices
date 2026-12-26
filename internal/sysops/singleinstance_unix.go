//go:build !windows

package sysops

import (
	"os"
	"path/filepath"
	"syscall"
)

func tryPlatformLock() (func(), bool) {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	lockPath := filepath.Join(dir, "LanDevices", "instance.lock")
	_ = os.MkdirAll(filepath.Dir(lockPath), 0o700)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, true
}
