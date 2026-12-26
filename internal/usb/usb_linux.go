//go:build linux

package usb

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type linuxProvider struct{}

func newPlatformProvider() Provider {
	return linuxProvider{}
}

func (linuxProvider) ListDrives() []Drive {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()

	var out []Drive
	now := time.Now().Format("15:04:05")
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		dev, mp, fsType := fields[0], fields[1], fields[2]
		if !strings.HasPrefix(dev, "/dev/") {
			continue
		}
		if !isRemovableMount(dev, mp) {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(mp, &st); err != nil || st.Bsize <= 0 {
			continue
		}
		tot := st.Blocks * uint64(st.Bsize)
		free := st.Bavail * uint64(st.Bsize)
		var pct float64
		if tot > 0 && free <= tot {
			pct = float64(tot-free) / float64(tot) * 100
		}
		label := filepath.Base(mp)
		if label == "" || label == "/" {
			label = "移动设备"
		}
		out = append(out, Drive{
			MountPath:  mp,
			Label:      label,
			FileSystem: strings.ToUpper(fsType),
			TotalBytes: tot,
			FreeBytes:  free,
			UsedPct:    pct,
			DetectedAt: now,
		})
	}
	return out
}

func isRemovableMount(devPath, mountPoint string) bool {
	if strings.HasPrefix(mountPoint, "/media/") || strings.HasPrefix(mountPoint, "/run/media/") {
		return true
	}
	base := filepath.Base(devPath)
	disk := strings.TrimRight(base, "0123456789")
	if strings.HasPrefix(disk, "mmcblk") && strings.HasSuffix(disk, "p") {
		disk = strings.TrimSuffix(disk, "p")
	}
	if b, err := os.ReadFile(filepath.Join("/sys/block", disk, "removable")); err == nil {
		return strings.TrimSpace(string(b)) == "1"
	}
	return false
}

func (linuxProvider) Eject(mountPath string) error {
	mp := strings.TrimSpace(mountPath)
	if mp == "" {
		return fmt.Errorf("无效的挂载路径")
	}
	if out, err := exec.Command("umount", mp).CombinedOutput(); err != nil {
		return fmt.Errorf("卸载 %s 失败：%s", mp, strings.TrimSpace(string(out)))
	}
	return nil
}
