package remote

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
)

// ErrPlatformUnsupported indicates native capture/input is not yet implemented on this OS.
var ErrPlatformUnsupported = errors.New("当前平台暂未接入屏幕采集与控制")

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

// NewPlatformCapturer creates the OS-native desktop capturer.
func NewPlatformCapturer() (Capturer, error) { return newPlatformCapturer() }

// NewPlatformInjector creates the OS-native mouse/keyboard injector.
func NewPlatformInjector() Injector { return newPlatformInjector() }

// EncodeJPEGFrame optionally downscales src to maxW and encodes it as JPEG.
func EncodeJPEGFrame(src *image.RGBA, maxW, quality int) ([]byte, int, int, error) {
	frame := src
	if maxW > 0 && src.Bounds().Dx() > maxW {
		frame = downscaleRGBA(src, maxW)
	}
	if quality < 20 || quality > 95 {
		quality = 65
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, frame, &jpeg.Options{Quality: quality}); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), frame.Bounds().Dx(), frame.Bounds().Dy(), nil
}
