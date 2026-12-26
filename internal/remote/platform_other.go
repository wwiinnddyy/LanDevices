//go:build !windows && !linux

package remote

// PlatformSupport reports built-in capture/input readiness on this platform.
func PlatformSupport() (bool, string) {
	return false, "当前平台待接入原生屏幕采集与输入注入（可作为控制端发起直连）"
}

func newPlatformCapturer() (Capturer, error) {
	return nil, ErrPlatformUnsupported
}

func newPlatformInjector() Injector {
	return unsupportedInjector{}
}

type unsupportedInjector struct{}

func (unsupportedInjector) Inject(InputEvent) error { return ErrPlatformUnsupported }
