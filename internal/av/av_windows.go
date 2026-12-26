//go:build windows

package av

import (
	"os"
	"path/filepath"
)

func newPlatformEngine() Engine {
	mp := findMpCmdRun()
	return newDefenderEngine(mp, execRunner{})
}

func findMpCmdRun() string {
	candidates := []string{}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "Windows Defender", "MpCmdRun.exe"))
	}
	candidates = append(candidates, `C:\Program Files\Windows Defender\MpCmdRun.exe`)
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}
