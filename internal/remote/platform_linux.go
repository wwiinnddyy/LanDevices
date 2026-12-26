//go:build linux

package remote

// PlatformSupport reports built-in capture/input readiness on Linux.
func PlatformSupport() (bool, string) {
	return false, "Linux 端待接入 X11/PipeWire 原生采集与注入（可作为控制端直连 Windows）"
}

func newPlatformCapturer() (Capturer, error) {
	return nil, ErrPlatformUnsupported
}

func newPlatformInjector() Injector {
	return unsupportedInjector{}
}

type unsupportedInjector struct{}

func (unsupportedInjector) Inject(InputEvent) error { return ErrPlatformUnsupported }
