package sysops

import (
	"os"
	"strings"
)

// StartupItem represents an OS login startup entry.
type StartupItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Command  string `json:"command"`
	Scope    string `json:"scope"` // "user" | "system"
	Location string `json:"location"`
	Enabled  bool   `json:"enabled"`
	Writable bool   `json:"writable"`
}

// SoftwareItem represents an installed desktop application or system package.
type SoftwareItem struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Publisher   string `json:"publisher"`
	InstallDate string `json:"install_date"`
}

// FirewallStatus reports the local OS firewall state.
type FirewallStatus struct {
	Available bool   `json:"available"`
	Enabled   bool   `json:"enabled"`
	Summary   string `json:"summary"`
}

// Provider abstracts OS-specific endpoint ops capabilities for testability.
type Provider interface {
	AutostartEnabled() bool
	SetAutostart(enabled bool) error
	CheckFirewall() FirewallStatus
	ListStartupItems() ([]StartupItem, error)
	SetStartupEnabled(item StartupItem, enabled bool) error
	ListSoftware() ([]SoftwareItem, error)
	KillProcess(pid int, name string) error
}

// New returns the real platform ops provider.
func New() Provider {
	return platformProvider{}
}

// IsProtectedProcess blocks terminating critical OS processes or the current client process.
func IsProtectedProcess(pid int, name string) bool {
	if pid <= 4 || pid == os.Getpid() {
		return true
	}
	low := strings.ToLower(strings.TrimSpace(name))
	switch low {
	case "system", "idle", "registry", "smss.exe", "csrss.exe", "wininit.exe",
		"services.exe", "lsass.exe", "winlogon.exe", "dwm.exe", "fontdrvhost.exe",
		"systemd", "init", "kthreadd":
		return true
	default:
		return false
	}
}
