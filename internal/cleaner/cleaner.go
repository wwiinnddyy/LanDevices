package cleaner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Risk levels for cleanup targets.
const (
	RiskSafe    = "safe"
	RiskCaution = "caution"
)

// Special actions handled by platform adapters rather than plain file walking.
const (
	SpecialRecycleBin = "recycle_bin"
)

// Target describes one platform-specific cleanup category.
type Target struct {
	ID              string
	Name            string
	Description     string
	Icon            string
	Risk            string // RiskSafe or RiskCaution
	DefaultSelected bool
	MinAge          time.Duration
	Roots           []string
	// ExcludeNames skips top-level entries directly under a root (case-insensitive on Windows).
	ExcludeNames []string
	// OnlyCurrentUID skips entries not owned by the current user on Unix systems.
	OnlyCurrentUID bool
	// Special identifies a platform-native cleanup mechanism such as Windows Recycle Bin.
	Special string
}

// TargetResult holds the scan summary for a single target category.
// All fields are comparable for clean reactive UI updates.
type TargetResult struct {
	TargetID        string
	Name            string
	Description     string
	Icon            string
	Risk            string
	DefaultSelected bool
	PathSummary     string
	Files           int
	Size            int64
	Locked          int
	Error           string
	Special         string
}

// FileEntry records one scanned file eligible for deletion.
type FileEntry struct {
	Path string
	Root string
	Size int64
}

// ScanSnapshot contains the full result of a scan pass.
type ScanSnapshot struct {
	Platform   string
	Targets    []TargetResult
	Entries    map[string][]FileEntry
	Roots      map[string][]string
	TotalFiles int
	TotalSize  int64
	ScannedAt  time.Time
}

// Progress reports incremental scan or clean progress.
type Progress struct {
	Stage   string
	Current int
	Total   int
	Files   int
	Size    int64
}

// CleanItemResult summarizes cleanup outcome for one target category.
type CleanItemResult struct {
	TargetID     string
	Name         string
	DeletedFiles int
	FreedBytes   int64
	SkippedFiles int
	FailedFiles  int
	Error        string
}

// CleanReport summarizes a full cleanup run.
type CleanReport struct {
	Results      []CleanItemResult
	DeletedFiles int
	FreedBytes   int64
	SkippedFiles int
	FailedFiles  int
	FinishedAt   time.Time
}

// Provider supplies platform-specific cleanup targets and optional native actions.
type Provider interface {
	PlatformName() string
	Targets() []Target
	QuerySpecial(ctx context.Context, t Target) (files int, size int64, err error)
	CleanSpecial(ctx context.Context, t Target) (deleted int, freed int64, err error)
}

// Cleaner scans and safely removes local junk files.
type Cleaner interface {
	PlatformName() string
	Targets() []Target
	Scan(ctx context.Context, onProgress func(Progress)) (*ScanSnapshot, error)
	Clean(ctx context.Context, snap *ScanSnapshot, selected map[string]bool, onProgress func(Progress)) (*CleanReport, error)
}

type engine struct {
	provider Provider
	now      func() time.Time
}

// New returns the cross-platform junk cleaner for the current operating system.
func New() Cleaner {
	return newEngine(platformProvider())
}

// NewWithProvider returns a cleaner backed by a custom provider (useful for testing).
func NewWithProvider(p Provider) Cleaner {
	return newEngine(p)
}

func newEngine(p Provider) *engine {
	return &engine{
		provider: p,
		now:      time.Now,
	}
}

func (e *engine) PlatformName() string {
	return e.provider.PlatformName()
}

func (e *engine) Targets() []Target {
	return e.provider.Targets()
}

func (e *engine) Scan(ctx context.Context, onProgress func(Progress)) (*ScanSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	targets := e.provider.Targets()
	snap := &ScanSnapshot{
		Platform:  e.provider.PlatformName(),
		Targets:   make([]TargetResult, 0, len(targets)),
		Entries:   make(map[string][]FileEntry, len(targets)),
		Roots:     make(map[string][]string, len(targets)),
		ScannedAt: e.now(),
	}
	cutoffBase := e.now()

	for i, t := range targets {
		if err := ctx.Err(); err != nil {
			return snap, err
		}
		if onProgress != nil {
			onProgress(Progress{
				Stage:   "正在扫描：" + t.Name,
				Current: i + 1,
				Total:   len(targets),
				Files:   snap.TotalFiles,
				Size:    snap.TotalSize,
			})
		}

		res := TargetResult{
			TargetID:        t.ID,
			Name:            t.Name,
			Description:     t.Description,
			Icon:            t.Icon,
			Risk:            t.Risk,
			DefaultSelected: t.DefaultSelected,
			PathSummary:     summarizeRoots(t),
			Special:         t.Special,
		}

		if t.Special != "" {
			files, size, err := e.provider.QuerySpecial(ctx, t)
			if err != nil {
				res.Error = err.Error()
			} else {
				res.Files = files
				res.Size = size
				snap.TotalFiles += files
				snap.TotalSize += size
			}
			snap.Targets = append(snap.Targets, res)
			continue
		}

		var entries []FileEntry
		var validRoots []string
		cutoff := time.Time{}
		if t.MinAge > 0 {
			cutoff = cutoffBase.Add(-t.MinAge)
		}

		for _, rawRoot := range t.Roots {
			if err := ctx.Err(); err != nil {
				return snap, err
			}
			root, ok := safeRoot(rawRoot)
			if !ok {
				continue
			}
			info, err := os.Lstat(root)
			if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			validRoots = append(validRoots, root)
			found, locked := scanRoot(ctx, root, t.ExcludeNames, t.OnlyCurrentUID, cutoff)
			entries = append(entries, found...)
			res.Locked += locked
			for _, f := range found {
				res.Files++
				res.Size += f.Size
			}
		}

		snap.Entries[t.ID] = entries
		snap.Roots[t.ID] = validRoots
		snap.TotalFiles += res.Files
		snap.TotalSize += res.Size
		snap.Targets = append(snap.Targets, res)
	}

	return snap, nil
}

func (e *engine) Clean(ctx context.Context, snap *ScanSnapshot, selected map[string]bool, onProgress func(Progress)) (*CleanReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	report := &CleanReport{
		Results:    make([]CleanItemResult, 0),
		FinishedAt: e.now(),
	}
	if snap == nil {
		return report, nil
	}

	targetMap := make(map[string]Target, len(e.provider.Targets()))
	for _, t := range e.provider.Targets() {
		targetMap[t.ID] = t
	}

	var chosen []TargetResult
	for _, tr := range snap.Targets {
		if selected[tr.TargetID] {
			chosen = append(chosen, tr)
		}
	}

	for i, tr := range chosen {
		if err := ctx.Err(); err != nil {
			report.FinishedAt = e.now()
			return report, err
		}
		if onProgress != nil {
			onProgress(Progress{
				Stage:   "正在清理：" + tr.Name,
				Current: i + 1,
				Total:   len(chosen),
				Files:   report.DeletedFiles,
				Size:    report.FreedBytes,
			})
		}

		item := CleanItemResult{
			TargetID: tr.TargetID,
			Name:     tr.Name,
		}

		if tr.Special != "" {
			t, ok := targetMap[tr.TargetID]
			if !ok {
				item.Error = "未找到对应的系统清理适配器"
				report.Results = append(report.Results, item)
				continue
			}
			if tr.Files == 0 && tr.Size == 0 {
				report.Results = append(report.Results, item)
				continue
			}
			deleted, freed, err := e.provider.CleanSpecial(ctx, t)
			if err != nil {
				item.Error = err.Error()
				item.FailedFiles = tr.Files
			} else {
				item.DeletedFiles = deleted
				item.FreedBytes = freed
			}
			report.DeletedFiles += item.DeletedFiles
			report.FreedBytes += item.FreedBytes
			report.FailedFiles += item.FailedFiles
			report.Results = append(report.Results, item)
			continue
		}

		entries := snap.Entries[tr.TargetID]
		roots := snap.Roots[tr.TargetID]
		dirs := make(map[string]struct{})
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				report.FinishedAt = e.now()
				return report, err
			}
			if !isStrictlyWithinAny(entry.Path, roots) {
				item.SkippedFiles++
				continue
			}
			fi, err := os.Lstat(entry.Path)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				item.SkippedFiles++
				continue
			}
			if fi.Mode()&os.ModeSymlink != 0 || fi.IsDir() {
				item.SkippedFiles++
				continue
			}
			if err := os.Remove(entry.Path); err != nil {
				if isPermissionOrLocked(err) {
					item.SkippedFiles++
				} else {
					item.FailedFiles++
				}
				continue
			}
			item.DeletedFiles++
			item.FreedBytes += entry.Size
			dir := filepath.Dir(entry.Path)
			for isStrictlyWithinAny(dir, roots) {
				dirs[dir] = struct{}{}
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				dir = parent
			}
		}

		pruneEmptyDirs(dirs, roots)

		report.DeletedFiles += item.DeletedFiles
		report.FreedBytes += item.FreedBytes
		report.SkippedFiles += item.SkippedFiles
		report.FailedFiles += item.FailedFiles
		report.Results = append(report.Results, item)
	}

	report.FinishedAt = e.now()
	return report, nil
}

func scanRoot(ctx context.Context, root string, excludeNames []string, onlyCurrentUID bool, cutoff time.Time) (entries []FileEntry, locked int) {
	exclude := make(map[string]struct{}, len(excludeNames))
	for _, name := range excludeNames {
		exclude[normName(name)] = struct{}{}
	}

	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			locked++
			return nil
		}
		if path == root {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if len(exclude) > 0 && filepath.Dir(path) == root {
			if _, skip := exclude[normName(d.Name())]; skip {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if d.IsDir() {
			return nil
		}
		if !isStrictlyWithin(path, root) {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			locked++
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			return nil
		}
		if onlyCurrentUID && !ownedByCurrentUser(info) {
			return nil
		}
		if !cutoff.IsZero() && info.ModTime().After(cutoff) {
			return nil
		}
		entries = append(entries, FileEntry{
			Path: path,
			Root: root,
			Size: info.Size(),
		})
		return nil
	})
	return entries, locked
}

func pruneEmptyDirs(dirs map[string]struct{}, roots []string) {
	list := make([]string, 0, len(dirs))
	for d := range dirs {
		list = append(list, d)
	}
	// Remove deepest directories first so newly emptied parents can also be removed.
	slices.SortFunc(list, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(b, a)
	})
	for _, d := range list {
		if !isStrictlyWithinAny(d, roots) {
			continue
		}
		// os.Remove succeeds only when the directory is completely empty.
		_ = os.Remove(d)
	}
}

func safeRoot(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return "", false
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", false
	}
	abs = filepath.Clean(abs)
	// Refuse filesystem roots ("/", "C:\").
	if filepath.Dir(abs) == abs {
		return "", false
	}
	// Refuse deleting directly inside the user's home root.
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if samePath(abs, filepath.Clean(home)) {
			return "", false
		}
	}
	return abs, true
}

func dedupePaths(paths []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		clean, ok := safeRoot(raw)
		if !ok {
			continue
		}
		key := normPathKey(clean)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func isStrictlyWithinAny(path string, roots []string) bool {
	for _, r := range roots {
		if isStrictlyWithin(path, r) {
			return true
		}
	}
	return false
}

func isStrictlyWithin(path, root string) bool {
	absPath, err1 := filepath.Abs(path)
	absRoot, err2 := filepath.Abs(root)
	if err1 != nil || err2 != nil {
		return false
	}
	p := normPathKey(filepath.Clean(absPath))
	r := normPathKey(filepath.Clean(absRoot))
	if p == r {
		return false
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(r, sep) {
		r += sep
	}
	return strings.HasPrefix(p, r)
}

func samePath(a, b string) bool {
	return normPathKey(a) == normPathKey(b)
}

func normPathKey(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(filepath.Clean(p))
	}
	return filepath.Clean(p)
}

func normName(n string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(n)
	}
	return n
}

func isPermissionOrLocked(err error) bool {
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "used by another process") ||
		strings.Contains(msg, "access is denied") ||
		strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "busy")
}

func summarizeRoots(t Target) string {
	if t.Special == SpecialRecycleBin {
		return "系统回收站"
	}
	if len(t.Roots) == 0 {
		return "无可用目录"
	}
	if len(t.Roots) == 1 {
		return t.Roots[0]
	}
	return fmt.Sprintf("%s 等 %d 处", t.Roots[0], len(t.Roots))
}

// FormatBytes renders byte counts in human-readable binary units.
func FormatBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	const unit = 1024.0
	f := float64(n)
	switch {
	case f < unit:
		return fmt.Sprintf("%d B", n)
	case f < unit*unit:
		return fmt.Sprintf("%.1f KB", f/unit)
	case f < unit*unit*unit:
		return fmt.Sprintf("%.1f MB", f/(unit*unit))
	case f < unit*unit*unit*unit:
		return fmt.Sprintf("%.2f GB", f/(unit*unit*unit))
	default:
		return fmt.Sprintf("%.2f TB", f/(unit*unit*unit*unit))
	}
}
