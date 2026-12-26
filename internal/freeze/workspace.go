package freeze

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxSnapshotFileBytes = 256 << 20 // 256 MiB per file cap
	maxSnapshotTotal     = 4 << 30   // 4 GiB baseline cap for safety
)

type snapshotEntry struct {
	RootIndex int    `json:"root_index"`
	RelPath   string `json:"rel_path"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Perm      uint32 `json:"perm"`
	BackupRel string `json:"backup_rel"`
}

type snapshotManifest struct {
	CreatedAt string          `json:"created_at"`
	Roots     []string        `json:"roots"`
	Entries   []snapshotEntry `json:"entries"`
	TotalSize int64           `json:"total_size"`
	Skipped   int             `json:"skipped"`
}

// WorkspaceStore provides real, cert-free baseline snapshot & restore over user-selected directories.
// It runs purely in user space without kernel drivers, test signing, or disabling Secure Boot.
type WorkspaceStore struct {
	mu      sync.Mutex
	baseDir string
	cfgPath string
	snapDir string
	cfg     Config
}

// NewWorkspaceStore creates a WorkspaceStore rooted at baseDir.
func NewWorkspaceStore(baseDir string) *WorkspaceStore {
	if baseDir == "" {
		baseDir = filepath.Join(os.TempDir(), "LanDevicesFreeze")
	}
	w := &WorkspaceStore{
		baseDir: baseDir,
		cfgPath: filepath.Join(baseDir, "freeze_config.json"),
		snapDir: filepath.Join(baseDir, "baseline"),
		cfg:     Config{Mode: "thawed"},
	}
	w.loadLocked()
	return w
}

func (w *WorkspaceStore) loadLocked() {
	data, err := os.ReadFile(w.cfgPath)
	if err != nil {
		return
	}
	var c Config
	if json.Unmarshal(data, &c) == nil {
		if c.Mode == "" {
			c.Mode = "thawed"
		}
		c.ProtectedDirs = uniqueCleanPaths(c.ProtectedDirs)
		c.Exclusions = uniqueCleanPaths(c.Exclusions)
		w.cfg = c
	}
}

func (w *WorkspaceStore) saveLocked() error {
	if err := os.MkdirAll(w.baseDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(w.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := w.cfgPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, w.cfgPath)
}

func (w *WorkspaceStore) Config() Config {
	w.mu.Lock()
	defer w.mu.Unlock()
	cp := w.cfg
	cp.ProtectedDirs = append([]string(nil), w.cfg.ProtectedDirs...)
	cp.Exclusions = append([]string(nil), w.cfg.Exclusions...)
	return cp
}

func (w *WorkspaceStore) SetMode(mode string, autoRestore bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch mode {
	case "frozen", "once", "thawed":
	default:
		return fmt.Errorf("不支持的还原模式：%s", mode)
	}
	w.cfg.Mode = mode
	w.cfg.AutoRestore = autoRestore
	return w.saveLocked()
}

func (w *WorkspaceStore) SetProtectedDirs(dirs []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cfg.ProtectedDirs = uniqueCleanPaths(dirs)
	return w.saveLocked()
}

func (w *WorkspaceStore) SetExclusions(exclusions []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cfg.Exclusions = uniqueCleanPaths(exclusions)
	return w.saveLocked()
}

// CreateSnapshot captures an exact baseline copy of all files inside ProtectedDirs
// (skipping exclusions, symlinks, and our own snapshot folder).
func (w *WorkspaceStore) CreateSnapshot() (SnapshotInfo, error) {
	w.mu.Lock()
	roots := uniqueCleanPaths(w.cfg.ProtectedDirs)
	exclusions := uniqueCleanPaths(w.cfg.Exclusions)
	w.mu.Unlock()

	if len(roots) == 0 {
		return SnapshotInfo{}, errors.New("请先添加至少一个受保护目录")
	}
	for _, r := range roots {
		st, err := os.Stat(r)
		if err != nil || !st.IsDir() {
			return SnapshotInfo{}, fmt.Errorf("受保护目录不存在或不可访问：%s", r)
		}
	}

	// Build into a staging folder first so an interrupted snapshot never destroys the previous baseline.
	stageDir := w.snapDir + ".staging"
	_ = os.RemoveAll(stageDir)
	filesDir := filepath.Join(stageDir, "files")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return SnapshotInfo{}, fmt.Errorf("创建快照目录失败：%w", err)
	}

	manifest := snapshotManifest{
		CreatedAt: time.Now().Format("2006-01-02 15:04:05"),
		Roots:     roots,
	}
	ownExcl := append(append([]string(nil), exclusions...), w.baseDir)

	var seq int
	for idx, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				manifest.Skipped++
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				manifest.Skipped++
				return nil
			}
			if isPathExcluded(p, ownExcl) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() {
				manifest.Skipped++
				return nil
			}
			if info.Size() > maxSnapshotFileBytes || manifest.TotalSize+info.Size() > maxSnapshotTotal {
				manifest.Skipped++
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				manifest.Skipped++
				return nil
			}
			seq++
			bakRel := fmt.Sprintf("files/%d_%d.bak", idx, seq)
			dst := filepath.Join(stageDir, bakRel)
			sum, sz, copyErr := copyAndHash(p, dst, 0o600)
			if copyErr != nil {
				manifest.Skipped++
				return nil
			}
			manifest.Entries = append(manifest.Entries, snapshotEntry{
				RootIndex: idx,
				RelPath:   rel,
				Size:      sz,
				SHA256:    sum,
				Perm:      uint32(info.Mode().Perm()),
				BackupRel: bakRel,
			})
			manifest.TotalSize += sz
			return nil
		})
		if err != nil {
			_ = os.RemoveAll(stageDir)
			return SnapshotInfo{}, fmt.Errorf("扫描目录 %s 失败：%w", root, err)
		}
	}

	mData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = os.RemoveAll(stageDir)
		return SnapshotInfo{}, err
	}
	if err := os.WriteFile(filepath.Join(stageDir, "manifest.json"), mData, 0o600); err != nil {
		_ = os.RemoveAll(stageDir)
		return SnapshotInfo{}, err
	}

	// Atomically swap staging folder into active baseline directory.
	oldDir := w.snapDir + ".old"
	_ = os.RemoveAll(oldDir)
	if _, err := os.Stat(w.snapDir); err == nil {
		if err := os.Rename(w.snapDir, oldDir); err != nil {
			_ = os.RemoveAll(stageDir)
			return SnapshotInfo{}, fmt.Errorf("替换旧基准快照失败：%w", err)
		}
	}
	if err := os.Rename(stageDir, w.snapDir); err != nil {
		_ = os.Rename(oldDir, w.snapDir)
		_ = os.RemoveAll(stageDir)
		return SnapshotInfo{}, fmt.Errorf("启用新基准快照失败：%w", err)
	}
	_ = os.RemoveAll(oldDir)

	w.mu.Lock()
	w.cfg.LastSnapshot = manifest.CreatedAt
	w.cfg.SnapshotCount = len(manifest.Entries)
	w.cfg.SnapshotBytes = manifest.TotalSize
	if w.cfg.Mode == "thawed" {
		w.cfg.Mode = "frozen"
	}
	_ = w.saveLocked()
	w.mu.Unlock()

	return SnapshotInfo{
		CreatedAt: manifest.CreatedAt,
		FileCount: len(manifest.Entries),
		TotalSize: manifest.TotalSize,
		Skipped:   manifest.Skipped,
	}, nil
}

// RestoreSnapshot reverts all protected workspace directories back to the captured baseline:
// newly created files/dirs are removed (respecting exclusions), and changed or deleted files are restored.
func (w *WorkspaceStore) RestoreSnapshot() (RestoreResult, error) {
	w.mu.Lock()
	exclusions := uniqueCleanPaths(w.cfg.Exclusions)
	w.mu.Unlock()

	mPath := filepath.Join(w.snapDir, "manifest.json")
	mData, err := os.ReadFile(mPath)
	if err != nil {
		return RestoreResult{}, errors.New("尚未创建基准快照，请先点击“创建基准快照”")
	}
	var manifest snapshotManifest
	if err := json.Unmarshal(mData, &manifest); err != nil {
		return RestoreResult{}, errors.New("基准快照清单已损坏，请重新创建快照")
	}

	ownExcl := append(append([]string(nil), exclusions...), w.baseDir)
	expectedFiles := make([]map[string]snapshotEntry, len(manifest.Roots))
	expectedDirs := make([]map[string]struct{}, len(manifest.Roots))
	for i := range manifest.Roots {
		expectedFiles[i] = map[string]snapshotEntry{}
		expectedDirs[i] = map[string]struct{}{}
	}
	for _, e := range manifest.Entries {
		if e.RootIndex < 0 || e.RootIndex >= len(manifest.Roots) {
			continue
		}
		key := cleanComparePath(filepath.Join(manifest.Roots[e.RootIndex], e.RelPath))
		expectedFiles[e.RootIndex][key] = e
		dir := filepath.Dir(e.RelPath)
		for dir != "." && dir != string(os.PathSeparator) && dir != "" {
			dKey := cleanComparePath(filepath.Join(manifest.Roots[e.RootIndex], dir))
			expectedDirs[e.RootIndex][dKey] = struct{}{}
			next := filepath.Dir(dir)
			if next == dir {
				break
			}
			dir = next
		}
	}

	var res RestoreResult

	// 1. Remove files added after snapshot (skipping exclusions & our store).
	for idx, root := range manifest.Roots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		var dirsToPrune []string
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				res.Skipped++
				return nil
			}
			if p == root {
				return nil
			}
			if isPathExcluded(p, ownExcl) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				dirsToPrune = append(dirsToPrune, p)
				return nil
			}
			key := cleanComparePath(p)
			if _, keep := expectedFiles[idx][key]; !keep {
				if err := os.Remove(p); err == nil {
					res.RemovedFiles++
				} else {
					res.Skipped++
				}
			}
			return nil
		})
		// Remove empty newly-created directories deepest-first.
		sort.Slice(dirsToPrune, func(i, j int) bool { return len(dirsToPrune[i]) > len(dirsToPrune[j]) })
		for _, dp := range dirsToPrune {
			key := cleanComparePath(dp)
			if _, keep := expectedDirs[idx][key]; keep {
				continue
			}
			if err := os.Remove(dp); err == nil {
				res.RemovedDirs++
			}
		}
	}

	// 2. Restore missing or modified baseline files (verifying SHA-256).
	for _, e := range manifest.Entries {
		if e.RootIndex < 0 || e.RootIndex >= len(manifest.Roots) {
			continue
		}
		dst := filepath.Join(manifest.Roots[e.RootIndex], e.RelPath)
		if isPathExcluded(dst, ownExcl) {
			continue
		}
		needsRestore := false
		st, sErr := os.Stat(dst)
		if sErr != nil || st.Size() != e.Size {
			needsRestore = true
		} else {
			curSum, hErr := fileSHA256(dst)
			if hErr != nil || !strings.EqualFold(curSum, e.SHA256) {
				needsRestore = true
			}
		}
		if !needsRestore {
			continue
		}
		src := filepath.Join(w.snapDir, e.BackupRel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			res.Skipped++
			continue
		}
		perm := os.FileMode(e.Perm)
		if perm == 0 {
			perm = 0o644
		}
		gotSum, sz, err := copyAndHash(src, dst, perm)
		if err != nil || !strings.EqualFold(gotSum, e.SHA256) {
			res.Skipped++
			continue
		}
		res.RestoredFiles++
		res.RestoredBytes += sz
	}

	return res, nil
}

func copyAndHash(src, dst string, perm os.FileMode) (string, int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, cErr := io.Copy(io.MultiWriter(out, h), in)
	closeErr := out.Close()
	if cErr != nil {
		_ = os.Remove(dst)
		return "", 0, cErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return "", 0, closeErr
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
