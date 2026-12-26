//go:build windows

package av

func newPlatformEngine() Engine {
	return NewZav()
}

func platformEngines() []EngineOption {
	return []EngineOption{
		{ID: "zav", Label: "内置引擎"},
	}
}

func newPlatformEngineByID(string) Engine {
	return NewZav()
}
