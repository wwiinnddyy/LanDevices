//go:build !windows && !linux

package freeze

import (
	"os"
	"path/filepath"
	"runtime"
)

type otherProvider struct {
	ws *WorkspaceStore
}

func newPlatformProvider(baseDir string) Provider {
	return &otherProvider{ws: NewWorkspaceStore(baseDir)}
}

func (p *otherProvider) Detect() Status {
	cfg := p.ws.Config()
	mode := cfg.Mode
	if mode == "" {
		mode = "thawed"
	}
	return Status{
		Backend:        BackendWorkspace,
		BackendLabel:   "工作区快照还原",
		Edition:        runtime.GOOS,
		Active:         mode == "frozen" && cfg.SnapshotCount > 0,
		NextBootActive: mode == "frozen" && cfg.AutoRestore,
		Mode:           mode,
		AutoRestore:    cfg.AutoRestore,
		ProtectedDirs:  cfg.ProtectedDirs,
		Exclusions:     cfg.Exclusions,
		LastSnapshotAt: cfg.LastSnapshot,
		SnapshotCount:  cfg.SnapshotCount,
		SnapshotBytes:  cfg.SnapshotBytes,
		Detail:         "当前平台支持免证书「工作区快照还原」。",
	}
}

func (p *otherProvider) SetMode(mode string, exclusions []string) (Status, error) {
	if err := p.ws.SetExclusions(exclusions); err != nil {
		return p.Detect(), err
	}
	if err := p.ws.SetMode(mode, mode == "frozen" || mode == "once"); err != nil {
		return p.Detect(), err
	}
	return p.Detect(), nil
}

func (p *otherProvider) SetProtectedDirs(dirs []string) error   { return p.ws.SetProtectedDirs(dirs) }
func (p *otherProvider) SetExclusions(exclusions []string) error { return p.ws.SetExclusions(exclusions) }
func (p *otherProvider) CreateSnapshot() (SnapshotInfo, error)   { return p.ws.CreateSnapshot() }
func (p *otherProvider) RestoreSnapshot() (RestoreResult, error) { return p.ws.RestoreSnapshot() }

func (p *otherProvider) SuggestedWorkspaceDirs() []struct{ Label, Path string } {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []struct{ Label, Path string }{
		{"桌面", filepath.Join(home, "Desktop")},
		{"下载", filepath.Join(home, "Downloads")},
		{"文档", filepath.Join(home, "Documents")},
	}
}

func (p *otherProvider) ExportSetupScript([]string) (string, string) {
	return "landevices-freeze-readme.txt", "当前平台请使用工作区快照还原功能。\n"
}
