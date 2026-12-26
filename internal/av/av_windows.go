//go:build windows

package av

import (
	"os"
	"path/filepath"
)

func newPlatformEngine() Engine {
	return NewZav()
}

func platformEngines() []EngineOption {
	return []EngineOption{
		{ID: "zav", Label: "内置 ZAV"},
		{ID: "defender", Label: "Defender"},
	}
}

func newPlatformEngineByID(id string) Engine {
	if id == "defender" {
		return newDefenderEngine(findMpCmdRun(), execRunner{})
	}
	return NewZav()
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
