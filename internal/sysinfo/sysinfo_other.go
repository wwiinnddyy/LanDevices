//go:build !windows && !darwin && !linux

package sysinfo

import "runtime"

func platformDisplayName() string {
	return runtime.GOOS + " (" + runtime.GOARCH + ")"
}

func fillPlatformMetrics(*Info) {}
