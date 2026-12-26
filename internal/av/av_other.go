//go:build !windows && !linux

package av

import "context"

func newPlatformEngine() Engine { return stubEngine{} }

func platformEngines() []EngineOption {
	return []EngineOption{{ID: "stub", Label: "待适配"}}
}

func newPlatformEngineByID(string) Engine { return stubEngine{} }

type stubEngine struct{}

func (stubEngine) Name() string { return "待平台适配" }
func (stubEngine) Status(context.Context) Status {
	return Status{
		EngineName: "待平台适配",
		Available:  false,
		Enabled:    false,
		Detail:     "当前平台暂未适配内置查杀引擎",
	}
}
func (stubEngine) Scan(context.Context, ScanType, string) (ScanResult, error) {
	return ScanResult{}, ErrNotAvailable
}
func (stubEngine) UpdateSignatures(context.Context) (string, error) {
	return "", ErrNotAvailable
}
func (stubEngine) ListThreats(context.Context) ([]Threat, error) {
	return nil, nil
}
