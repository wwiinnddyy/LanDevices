package remote

import (
	"errors"
	"image"
)

// ErrPlatformUnsupported indicates native capture/input is not yet implemented on this OS.
var ErrPlatformUnsupported = errors.New("当前平台暂未接入内置屏幕采集与键鼠注入")

// Capturer grabs desktop frames into an RGBA image buffer.
type Capturer interface {
	Capture() (*image.RGBA, error)
	Bounds() image.Rectangle
	Close()
}

// Injector replays normalized remote pointer/keyboard events on the local OS.
type Injector interface {
	Inject(ev InputEvent) error
}
