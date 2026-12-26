//go:build !windows && !linux

package remote

// PlatformSupport reports built-in capture/input readiness on this platform.
func PlatformSupport() (bool, string) {
	return false, "当前可发起远程连接，本机被控能力待支持"
}

func newPlatformCapturer() (Capturer, error) {
	return nil, ErrPlatformUnsupported
}

func newPlatformInjector() Injector {
	return unsupportedInjector{}
}

type unsupportedInjector struct{}

func (unsupportedInjector) Inject(InputEvent) error { return ErrPlatformUnsupported }
