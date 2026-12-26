package freeze

import (
	"os"
	"path/filepath"
	"strings"
)

// BackendKind identifies the active cert-free freeze/restore engine for this OS.
type BackendKind string

const (
	BackendUWF       BackendKind = "uwf"       // Windows Enterprise / Education / IoT Unified Write Filter
	BackendOverlayFS BackendKind = "overlayfs" // Linux kernel native OverlayFS / overlayroot
	BackendWorkspace BackendKind = "workspace" // Cross-platform zero-cert directory baseline snapshot & restore
	BackendNone      BackendKind = "none"
)

// Status describes the real detected freeze/restore capabilities and current state.
type Status struct {
	Backend          BackendKind `json:"backend"`
	BackendLabel     string      `json:"backend_label"`
	Edition          string      `json:"edition"`
	Active           bool        `json:"active"`
	NextBootActive   bool        `json:"next_boot_active"`
	Mode             string      `json:"mode"` // "thawed" | "frozen" | "once"
	NeedsAdmin       bool        `json:"needs_admin"`
	NeedsReboot      bool        `json:"needs_reboot"`
	OverlayUsedMB    int64       `json:"overlay_used_mb,omitempty"`
	OverlayMaxMB     int64       `json:"overlay_max_mb,omitempty"`
	UWFSupported     bool        `json:"uwf_supported"`
	UWFInstalled     bool        `json:"uwf_installed"`
	Detail           string      `json:"detail"`
	ProtectedVolumes []string    `json:"protected_volumes,omitempty"`
	ProtectedDirs    []string    `json:"protected_dirs,omitempty"`
	Exclusions       []string    `json:"exclusions,omitempty"`
	AutoRestore      bool        `json:"auto_restore"`
	LastSnapshotAt   string      `json:"last_snapshot_at,omitempty"`
	SnapshotCount    int         `json:"snapshot_count"`
	SnapshotBytes    int64       `json:"snapshot_bytes"`
}

// SnapshotInfo summarizes a freshly captured workspace baseline snapshot.
type SnapshotInfo struct {
	CreatedAt string
	FileCount int
	TotalSize int64
	Skipped   int
}

// RestoreResult summarizes a workspace restore execution.
type RestoreResult struct {
	RemovedFiles  int
	RemovedDirs   int
	RestoredFiles int
	RestoredBytes int64
	Skipped       int
}

// Config persists freeze preferences and workspace baseline metadata.
type Config struct {
	Mode          string   `json:"mode"`
	AutoRestore   bool     `json:"auto_restore"`
	ProtectedDirs []string `json:"protected_dirs,omitempty"`
	Exclusions    []string `json:"exclusions,omitempty"`
	LastSnapshot  string   `json:"last_snapshot,omitempty"`
	SnapshotCount int      `json:"snapshot_count"`
	SnapshotBytes int64    `json:"snapshot_bytes"`
}

// Provider abstracts OS-specific cert-free freeze/restore backends.
type Provider interface {
	Detect() Status
	SetMode(mode string, exclusions []string) (Status, error)
	SetProtectedDirs(dirs []string) error
	SetExclusions(exclusions []string) error
	CreateSnapshot() (SnapshotInfo, error)
	RestoreSnapshot() (RestoreResult, error)
	ExportSetupScript(exclusions []string) (filename, content string)
	SuggestedWorkspaceDirs() []struct{ Label, Path string }
}

// New returns the platform freeze/restore provider using the default user config directory.
func New() Provider {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return NewWithBaseDir(filepath.Join(dir, "LanDevices", "freeze"))
}

// NewWithBaseDir creates a platform freeze/restore provider storing config & snapshots under baseDir.
func NewWithBaseDir(baseDir string) Provider {
	return newPlatformProvider(baseDir)
}

func isPathExcluded(candidate string, exclusions []string) bool {
	norm := cleanComparePath(candidate)
	for _, ex := range exclusions {
		exNorm := cleanComparePath(ex)
		if exNorm == "" {
			continue
		}
		if norm == exNorm || strings.HasPrefix(norm, exNorm+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

func cleanComparePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err == nil {
		p = abs
	}
	p = filepath.Clean(p)
	if os.PathSeparator == '\\' {
		p = strings.ToLower(p)
	}
	return p
}

func uniqueCleanPaths(paths []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		key := cleanComparePath(p)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, filepath.Clean(p))
	}
	return out
}
