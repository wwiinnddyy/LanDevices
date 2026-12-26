//go:build windows

package sysops

import "golang.org/x/sys/windows"

func tryPlatformLock() (func(), bool) {
	name, err := windows.UTF16PtrFromString(`Local\LanDevicesSingleInstance`)
	if err != nil {
		return nil, true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return nil, false
	}
	if err != nil || h == 0 {
		// Fail open rather than blocking launch if the OS denies mutex creation.
		return nil, true
	}
	return func() {
		_ = windows.CloseHandle(h)
	}, true
}
