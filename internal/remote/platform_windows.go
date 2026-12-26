//go:build windows

package remote

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"syscall"
	"unsafe"
)

var (
	modUser32               = syscall.NewLazyDLL("user32.dll")
	modGdi32                = syscall.NewLazyDLL("gdi32.dll")
	procGetSystemMetrics    = modUser32.NewProc("GetSystemMetrics")
	procGetDC               = modUser32.NewProc("GetDC")
	procReleaseDC           = modUser32.NewProc("ReleaseDC")
	procSendInput           = modUser32.NewProc("SendInput")
	procCreateCompatibleDC  = modGdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBmp = modGdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject        = modGdi32.NewProc("SelectObject")
	procDeleteObject        = modGdi32.NewProc("DeleteObject")
	procDeleteDC            = modGdi32.NewProc("DeleteDC")
	procBitBlt              = modGdi32.NewProc("BitBlt")
	procGetDIBits           = modGdi32.NewProc("GetDIBits")
)

const (
	smCxScreen = 0
	smCyScreen = 1
	srcCopy    = 0x00CC0020

	inputMouse    = 0
	inputKeyboard = 1

	mouseEventMove       = 0x0001
	mouseEventLeftDown   = 0x0002
	mouseEventLeftUp     = 0x0004
	mouseEventRightDown  = 0x0008
	mouseEventRightUp    = 0x0010
	mouseEventMiddleDown = 0x0020
	mouseEventMiddleUp   = 0x0040
	mouseEventWheel      = 0x0800
	mouseEventHWheel     = 0x01000
	mouseEventAbsolute   = 0x8000

	keyEventExtendedKey = 0x0001
	keyEventKeyUp       = 0x0002
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

type mouseInput struct {
	DX        int32
	DY        int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type keyboardInput struct {
	VK        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// On 64-bit Windows, INPUT is 40 bytes (uint32 type + 4-byte pad + 32-byte union).
type winInput struct {
	Type uint32
	_    uint32
	Data [32]byte
}

// PlatformSupport reports whether built-in capture & input injection work natively on this OS.
func PlatformSupport() (bool, string) {
	return true, "Windows 原生 GDI 采集 + SendInput 注入（纯 Go 零 CGO）"
}

func newPlatformCapturer() (Capturer, error) {
	return &winCapturer{}, nil
}

func newPlatformInjector() Injector {
	return winInjector{}
}

type winCapturer struct {
	mu      sync.Mutex
	w, h    int
	hdc     uintptr
	memDC   uintptr
	bmp     uintptr
	oldBmp  uintptr
	rawBGRA []byte
	rgba    *image.RGBA
}

func (c *winCapturer) Bounds() image.Rectangle {
	w, _, _ := procGetSystemMetrics.Call(smCxScreen)
	h, _, _ := procGetSystemMetrics.Call(smCyScreen)
	return image.Rect(0, 0, int(w), int(h))
}

func (c *winCapturer) ensureLocked(w, h int) error {
	if c.hdc != 0 && c.w == w && c.h == h {
		return nil
	}
	c.releaseLocked()
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return errors.New("获取桌面 DC 失败")
	}
	memDC, _, _ := procCreateCompatibleDC.Call(hdc)
	if memDC == 0 {
		procReleaseDC.Call(0, hdc)
		return errors.New("创建兼容 DC 失败")
	}
	bmp, _, _ := procCreateCompatibleBmp.Call(hdc, uintptr(w), uintptr(h))
	if bmp == 0 {
		procDeleteDC.Call(memDC)
		procReleaseDC.Call(0, hdc)
		return errors.New("创建屏幕位图失败")
	}
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)
	c.hdc = hdc
	c.memDC = memDC
	c.bmp = bmp
	c.oldBmp = oldBmp
	c.w = w
	c.h = h
	c.rawBGRA = make([]byte, w*h*4)
	c.rgba = image.NewRGBA(image.Rect(0, 0, w, h))
	return nil
}

func (c *winCapturer) releaseLocked() {
	if c.memDC != 0 && c.oldBmp != 0 {
		procSelectObject.Call(c.memDC, c.oldBmp)
	}
	if c.bmp != 0 {
		procDeleteObject.Call(c.bmp)
	}
	if c.memDC != 0 {
		procDeleteDC.Call(c.memDC)
	}
	if c.hdc != 0 {
		procReleaseDC.Call(0, c.hdc)
	}
	c.hdc, c.memDC, c.bmp, c.oldBmp = 0, 0, 0, 0
	c.w, c.h = 0, 0
}

func (c *winCapturer) Capture() (*image.RGBA, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	b := c.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, errors.New("未检测到有效屏幕分辨率")
	}
	if err := c.ensureLocked(w, h); err != nil {
		return nil, err
	}
	ok, _, err := procBitBlt.Call(c.memDC, 0, 0, uintptr(w), uintptr(h), c.hdc, 0, 0, srcCopy)
	if ok == 0 {
		return nil, fmt.Errorf("屏幕抓取 BitBlt 失败：%w", err)
	}
	var bi bitmapInfo
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	bi.Header.Width = int32(w)
	bi.Header.Height = -int32(h) // top-down DIB
	bi.Header.Planes = 1
	bi.Header.BitCount = 32
	rows, _, _ := procGetDIBits.Call(
		c.memDC,
		c.bmp,
		0,
		uintptr(h),
		uintptr(unsafe.Pointer(&c.rawBGRA[0])),
		uintptr(unsafe.Pointer(&bi)),
		0,
	)
	if rows == 0 {
		return nil, errors.New("读取屏幕像素 GetDIBits 失败")
	}
	dst := c.rgba.Pix
	src := c.rawBGRA
	for i := 0; i < len(dst); i += 4 {
		dst[i] = src[i+2]   // R
		dst[i+1] = src[i+1] // G
		dst[i+2] = src[i]   // B
		dst[i+3] = 255      // A
	}
	return c.rgba, nil
}

func (c *winCapturer) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.releaseLocked()
}

type winInjector struct{}

func (winInjector) Inject(ev InputEvent) error {
	var in winInput
	switch ev.Kind {
	case InputMove, InputDown, InputUp, InputWheel:
		in.Type = inputMouse
		var mi mouseInput
		nx := clamp01(ev.NX)
		ny := clamp01(ev.NY)
		mi.DX = int32(nx * 65535)
		mi.DY = int32(ny * 65535)
		mi.Flags = mouseEventMove | mouseEventAbsolute
		switch ev.Kind {
		case InputDown:
			switch ev.Button {
			case 1:
				mi.Flags |= mouseEventRightDown
			case 2:
				mi.Flags |= mouseEventMiddleDown
			default:
				mi.Flags |= mouseEventLeftDown
			}
		case InputUp:
			switch ev.Button {
			case 1:
				mi.Flags |= mouseEventRightUp
			case 2:
				mi.Flags |= mouseEventMiddleUp
			default:
				mi.Flags |= mouseEventLeftUp
			}
		case InputWheel:
			if ev.DY != 0 {
				mi.Flags |= mouseEventWheel
				mi.MouseData = uint32(int32(ev.DY * 3))
			} else if ev.DX != 0 {
				mi.Flags |= mouseEventHWheel
				mi.MouseData = uint32(int32(ev.DX * 3))
			}
		}
		*(*mouseInput)(unsafe.Pointer(&in.Data[0])) = mi
	case InputKeyDown, InputKeyUp:
		vk, ext := hidToWinVK(ev.HIDCode)
		if vk == 0 {
			return nil
		}
		in.Type = inputKeyboard
		ki := keyboardInput{VK: vk}
		if ext {
			ki.Flags |= keyEventExtendedKey
		}
		if ev.Kind == InputKeyUp {
			ki.Flags |= keyEventKeyUp
		}
		*(*keyboardInput)(unsafe.Pointer(&in.Data[0])) = ki
	default:
		return nil
	}
	ret, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if ret == 0 {
		return fmt.Errorf("SendInput 失败：%w", err)
	}
	return nil
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// hidToWinVK converts USB HID Keyboard Usage IDs (page 0x07) to Windows virtual key codes.
func hidToWinVK(code uint16) (vk uint16, extended bool) {
	switch {
	case code >= 0x04 && code <= 0x1D: // A..Z
		return 'A' + (code - 0x04), false
	case code >= 0x1E && code <= 0x26: // 1..9
		return '1' + (code - 0x1E), false
	case code == 0x27:
		return '0', false
	case code >= 0x3A && code <= 0x45: // F1..F12
		return 0x70 + (code - 0x3A), false
	}
	switch code {
	case 0x28:
		return 0x0D, false // Enter
	case 0x29:
		return 0x1B, false // Escape
	case 0x2A:
		return 0x08, false // Backspace
	case 0x2B:
		return 0x09, false // Tab
	case 0x2C:
		return 0x20, false // Space
	case 0x2D:
		return 0xBD, false // Minus
	case 0x2E:
		return 0xBB, false // Equal
	case 0x2F:
		return 0xDB, false // [
	case 0x30:
		return 0xDD, false // ]
	case 0x31:
		return 0xDC, false // \
	case 0x33:
		return 0xBA, false // ;
	case 0x34:
		return 0xDE, false // '
	case 0x35:
		return 0xC0, false // `
	case 0x36:
		return 0xBC, false // ,
	case 0x37:
		return 0xBE, false // .
	case 0x38:
		return 0xBF, false // /
	case 0x39:
		return 0x14, false // CapsLock
	case 0x49:
		return 0x2D, true // Insert
	case 0x4A:
		return 0x24, true // Home
	case 0x4B:
		return 0x21, true // PageUp
	case 0x4C:
		return 0x2E, true // Delete
	case 0x4D:
		return 0x23, true // End
	case 0x4E:
		return 0x22, true // PageDown
	case 0x4F:
		return 0x27, true // Right
	case 0x50:
		return 0x25, true // Left
	case 0x51:
		return 0x28, true // Down
	case 0x52:
		return 0x26, true // Up
	case 0xE0:
		return 0xA2, false // LCtrl
	case 0xE1:
		return 0xA0, false // LShift
	case 0xE2:
		return 0xA4, false // LAlt
	case 0xE3:
		return 0x5B, true // LWin
	case 0xE4:
		return 0xA3, true // RCtrl
	case 0xE5:
		return 0xA1, false // RShift
	case 0xE6:
		return 0xA5, true // RAlt
	case 0xE7:
		return 0x5C, true // RWin
	default:
		return 0, false
	}
}
