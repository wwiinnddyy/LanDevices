//go:build windows

package usb

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetLogicalDrives     = kernel32.NewProc("GetLogicalDrives")
	procGetDriveTypeW        = kernel32.NewProc("GetDriveTypeW")
	procGetVolumeInfoW       = kernel32.NewProc("GetVolumeInformationW")
	procGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
	procDeviceIoControl      = kernel32.NewProc("DeviceIoControl")
)

const (
	driveRemovable        = 2
	fsctlLockVolume       = 0x00090018
	fsctlDismountVolume   = 0x00090020
	ioctlStorageEjectMedia = 0x002D4808
)

type winProvider struct{}

func newPlatformProvider() Provider {
	return winProvider{}
}

func (winProvider) ListDrives() []Drive {
	mask, _, _ := procGetLogicalDrives.Call()
	if mask == 0 {
		return nil
	}
	var out []Drive
	now := time.Now().Format("15:04:05")
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := fmt.Sprintf("%c:\\", 'A'+i)
		rootPtr, err := syscall.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dt, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
		if dt != driveRemovable {
			continue
		}
		var volName [260]uint16
		var fsName [64]uint16
		var label, fs string
		if ok, _, _ := procGetVolumeInfoW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&volName[0])), uintptr(len(volName)),
			0, 0, 0,
			uintptr(unsafe.Pointer(&fsName[0])), uintptr(len(fsName)),
		); ok != 0 {
			label = strings.TrimSpace(syscall.UTF16ToString(volName[:]))
			fs = strings.TrimSpace(syscall.UTF16ToString(fsName[:]))
		}
		if label == "" {
			label = "可移动磁盘"
		}
		var freeAvail, totalBytes, totalFree uint64
		_, _, _ = procGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&freeAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFree)),
		)
		var pct float64
		if totalBytes > 0 && freeAvail <= totalBytes {
			pct = float64(totalBytes-freeAvail) / float64(totalBytes) * 100
		}
		out = append(out, Drive{
			MountPath:  root,
			Label:      label,
			FileSystem: fs,
			TotalBytes: totalBytes,
			FreeBytes:  freeAvail,
			UsedPct:    pct,
			DetectedAt: now,
		})
	}
	return out
}

func (winProvider) Eject(mountPath string) error {
	trimmed := strings.TrimRight(strings.TrimSpace(mountPath), `\`)
	if len(trimmed) != 2 || trimmed[1] != ':' {
		return fmt.Errorf("无效的盘符：%s", mountPath)
	}
	devPath, err := syscall.UTF16PtrFromString(`\\.\` + trimmed)
	if err != nil {
		return err
	}
	h, err := syscall.CreateFile(
		devPath,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return fmt.Errorf("无法锁定 %s（请关闭正在使用的文件或重试）", trimmed)
	}
	defer syscall.CloseHandle(h)

	var ret uint32
	if ok, _, _ := procDeviceIoControl.Call(uintptr(h), fsctlLockVolume, 0, 0, 0, 0, uintptr(unsafe.Pointer(&ret)), 0); ok == 0 {
		return fmt.Errorf("%s 正在被其他程序占用，请关闭后重试", trimmed)
	}
	_, _, _ = procDeviceIoControl.Call(uintptr(h), fsctlDismountVolume, 0, 0, 0, 0, uintptr(unsafe.Pointer(&ret)), 0)
	if ok, _, _ := procDeviceIoControl.Call(uintptr(h), ioctlStorageEjectMedia, 0, 0, 0, 0, uintptr(unsafe.Pointer(&ret)), 0); ok == 0 {
		return fmt.Errorf("安全弹出 %s 失败，请稍后重试", trimmed)
	}
	return nil
}
