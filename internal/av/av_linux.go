//go:build linux

package av

func newPlatformEngine() Engine {
	return NewZav()
}

func platformEngines() []EngineOption {
	return []EngineOption{
		{ID: "zav", Label: "内置 ZAV"},
	}
}

func newPlatformEngineByID(string) Engine {
	return NewZav()
}
