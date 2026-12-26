//go:build linux

package remote

import (
	"os"
	"path/filepath"
)

func platformBinaryNames() []string {
	return []string{"crossdesk"}
}

func platformBinaryCandidates(exeDir string) []pathCandidate {
	var out []pathCandidate
	if exeDir != "" {
		out = append(out,
			pathCandidate{path: filepath.Join(exeDir, "sidecar", "crossdesk", "crossdesk"), source: "sidecar"},
			pathCandidate{path: filepath.Join(exeDir, "crossdesk"), source: "sidecar"},
		)
	}
	out = append(out,
		pathCandidate{path: "/opt/crossdesk/crossdesk", source: "installed"},
		pathCandidate{path: "/usr/local/bin/crossdesk", source: "installed"},
		pathCandidate{path: "/usr/bin/crossdesk", source: "installed"},
	)
	return out
}

func platformServicePath(string) string {
	return ""
}

func platformConfigCandidates(string) []string {
	var out []string
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		out = append(out, filepath.Join(xdg, "CrossDesk", "config.ini"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		out = append(out, filepath.Join(home, ".cache", "CrossDesk", "config.ini"))
	}
	return out
}
