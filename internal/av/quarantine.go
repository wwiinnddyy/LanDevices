package av

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const quarantineXORKey byte = 0x5A

// QuarantineVault isolates detected files safely so they cannot execute or re-trigger scanners.
type QuarantineVault struct {
	mu  sync.Mutex
	dir string
}

// NewQuarantineVault returns a vault rooted at the given directory (or default user config dir).
func NewQuarantineVault(dir string) *QuarantineVault {
	if strings.TrimSpace(dir) == "" {
		base, err := os.UserConfigDir()
		if err != nil || base == "" {
			base = os.TempDir()
		}
		dir = filepath.Join(base, "LanDevices", "quarantine")
	}
	return &QuarantineVault{dir: dir}
}

func (v *QuarantineVault) indexPath() string {
	return filepath.Join(v.dir, "index.json")
}

func (v *QuarantineVault) blobPath(id string) string {
	return filepath.Join(v.dir, id+".qtn")
}

func (v *QuarantineVault) loadLocked() ([]QuarantineItem, error) {
	data, err := os.ReadFile(v.indexPath())
	if errors.Is(err, os.ErrNotExist) {
		return []QuarantineItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []QuarantineItem
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (v *QuarantineVault) saveLocked(items []QuarantineItem) error {
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	tmp := v.indexPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, v.indexPath())
}

// Quarantine moves origPath into the encrypted/masked vault and deletes the original file.
func (v *QuarantineVault) Quarantine(origPath, threatName string) (QuarantineItem, error) {
	origPath = strings.TrimSpace(origPath)
	if origPath == "" {
		return QuarantineItem{}, errors.New("文件路径为空")
	}
	absPath, err := filepath.Abs(origPath)
	if err != nil {
		return QuarantineItem{}, err
	}
	st, err := os.Lstat(absPath)
	if err != nil {
		return QuarantineItem{}, fmt.Errorf("待隔离文件不存在或不可访问：%w", err)
	}
	if st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return QuarantineItem{}, errors.New("暂不支持直接隔离目录或符号链接")
	}
	if st.Size() > 128<<20 {
		return QuarantineItem{}, errors.New("文件超过 128 MB 隔离上限")
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return QuarantineItem{}, fmt.Errorf("创建隔离区目录失败：%w", err)
	}

	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	id := "q_" + hex.EncodeToString(idBytes)
	blob := v.blobPath(id)

	src, err := os.Open(absPath)
	if err != nil {
		return QuarantineItem{}, fmt.Errorf("读取待隔离文件失败：%w", err)
	}
	dst, err := os.OpenFile(blob, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		src.Close()
		return QuarantineItem{}, fmt.Errorf("写入隔离区失败：%w", err)
	}

	hasher := sha256.New()
	buf := make([]byte, 32<<10)
	var written int64
	for {
		n, rErr := src.Read(buf)
		if n > 0 {
			hasher.Write(buf[:n])
			for i := 0; i < n; i++ {
				buf[i] ^= quarantineXORKey
			}
			if _, wErr := dst.Write(buf[:n]); wErr != nil {
				src.Close()
				dst.Close()
				_ = os.Remove(blob)
				return QuarantineItem{}, fmt.Errorf("保存隔离文件失败：%w", wErr)
			}
			written += int64(n)
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			src.Close()
			dst.Close()
			_ = os.Remove(blob)
			return QuarantineItem{}, fmt.Errorf("读取文件时出错：%w", rErr)
		}
	}
	src.Close()
	if err := dst.Close(); err != nil {
		_ = os.Remove(blob)
		return QuarantineItem{}, err
	}

	if err := os.Remove(absPath); err != nil {
		_ = os.Remove(blob)
		return QuarantineItem{}, fmt.Errorf("移除原文件失败（可能被占用或无权限）：%w", err)
	}

	if strings.TrimSpace(threatName) == "" {
		threatName = "未知威胁"
	}
	item := QuarantineItem{
		ID:            id,
		ThreatName:    threatName,
		OrigPath:      absPath,
		SizeBytes:     written,
		SHA256:        hex.EncodeToString(hasher.Sum(nil)),
		QuarantinedAt: time.Now().Format("2006-01-02 15:04"),
	}
	items, err := v.loadLocked()
	if err != nil {
		items = []QuarantineItem{}
	}
	items = append([]QuarantineItem{item}, items...)
	if err := v.saveLocked(items); err != nil {
		return QuarantineItem{}, err
	}
	return item, nil
}

// List returns all items currently stored in the quarantine vault.
func (v *QuarantineVault) List() ([]QuarantineItem, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.loadLocked()
}

// Restore writes a quarantined file back to its original location without overwriting existing files.
func (v *QuarantineVault) Restore(id string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	items, err := v.loadLocked()
	if err != nil {
		return "", err
	}
	idx := -1
	for i := range items {
		if items[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return "", errors.New("未找到该隔离记录")
	}
	item := items[idx]
	if _, err := os.Stat(item.OrigPath); err == nil {
		return "", errors.New("原路径已存在同名文件，请先移走后再还原")
	}
	if err := os.MkdirAll(filepath.Dir(item.OrigPath), 0o755); err != nil {
		return "", fmt.Errorf("创建目标目录失败：%w", err)
	}
	src, err := os.Open(v.blobPath(id))
	if err != nil {
		return "", fmt.Errorf("隔离文件已丢失：%w", err)
	}
	dst, err := os.OpenFile(item.OrigPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		src.Close()
		return "", fmt.Errorf("还原文件失败：%w", err)
	}
	buf := make([]byte, 32<<10)
	for {
		n, rErr := src.Read(buf)
		if n > 0 {
			for i := 0; i < n; i++ {
				buf[i] ^= quarantineXORKey
			}
			if _, wErr := dst.Write(buf[:n]); wErr != nil {
				src.Close()
				dst.Close()
				_ = os.Remove(item.OrigPath)
				return "", fmt.Errorf("写入还原文件失败：%w", wErr)
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			src.Close()
			dst.Close()
			_ = os.Remove(item.OrigPath)
			return "", err
		}
	}
	src.Close()
	if err := dst.Close(); err != nil {
		_ = os.Remove(item.OrigPath)
		return "", err
	}
	_ = os.Remove(v.blobPath(id))
	items = slices.Delete(items, idx, idx+1)
	if err := v.saveLocked(items); err != nil {
		return item.OrigPath, err
	}
	return item.OrigPath, nil
}

// Delete permanently removes a quarantined payload and its manifest entry.
func (v *QuarantineVault) Delete(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	items, err := v.loadLocked()
	if err != nil {
		return err
	}
	idx := -1
	for i := range items {
		if items[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("未找到该隔离记录")
	}
	_ = os.Remove(v.blobPath(id))
	items = slices.Delete(items, idx, idx+1)
	return v.saveLocked(items)
}
