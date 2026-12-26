//go:build darwin

package remote

import (
	"os"
	"path/filepath"
)

func platformBinaryNames() []string {
	return []string{"CrossDesk", "crossdesk"}
}

func platformBinaryCandidates(exeDir string) []pathCandidate {
	var out []pathCandidate
	if exeDir != "" {
		out = append(out, pathCandidate{
			path:   filepath.Join(exeDir, "sidecar", "crossdesk", "CrossDesk"),
			source: "sidecar",
		})
	}
	out = append(out, pathCandidate{
		path:   "/Applications/CrossDesk.app/Contents/MacOS/CrossDesk",
		source: "installed",
	})
	return out
}

func platformServicePath(string) string {
	return ""
}

func platformConfigCandidates(string) []string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return []string{filepath.Join(home, "Library", "Caches", "CrossDesk", "config.ini")}
	}
	return nil
}
