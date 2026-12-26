//go:build windows

package remote

import (
	"os"
	"path/filepath"
)

func platformBinaryNames() []string {
	return []string{"CrossDesk.exe", "crossdesk.exe"}
}

func platformBinaryCandidates(exeDir string) []pathCandidate {
	var out []pathCandidate
	if exeDir != "" {
		out = append(out,
			pathCandidate{path: filepath.Join(exeDir, "sidecar", "crossdesk", "CrossDesk.exe"), source: "sidecar"},
			pathCandidate{path: filepath.Join(exeDir, "CrossDesk.exe"), source: "sidecar"},
		)
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		out = append(out, pathCandidate{
			path:   filepath.Join(local, "Programs", "CrossDesk", "CrossDesk.exe"),
			source: "installed",
		})
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		out = append(out, pathCandidate{
			path:   filepath.Join(pf, "CrossDesk", "CrossDesk.exe"),
			source: "installed",
		})
	}
	if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
		out = append(out, pathCandidate{
			path:   filepath.Join(pf86, "CrossDesk", "CrossDesk.exe"),
			source: "installed",
		})
	}
	return out
}

func platformServicePath(binPath string) string {
	svc := filepath.Join(filepath.Dir(binPath), "crossdesk_service.exe")
	if fileExists(svc) {
		return svc
	}
	return ""
}

func platformConfigCandidates(binPath string) []string {
	var out []string
	// Portable CrossDesk stores config beside the executable under data\config.ini.
	if binPath != "" {
		out = append(out, filepath.Join(filepath.Dir(binPath), "data", "config.ini"))
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		out = append(out, filepath.Join(local, "CrossDesk", "cache", "config.ini"))
	}
	return out
}
