// Package resources embeds the LanDevices brand icon assets into the binary.
package resources

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// IconSVG is the vector source of the transparent LanDevices icon.
//
//go:embed icon.svg
var IconSVG []byte

// IconPNG is the 1024x1024 transparent PNG exported from IconSVG.
//
//go:embed icon.png
var IconPNG []byte

// IconICO is the multi-resolution transparent Windows ICO exported from IconPNG.
//
//go:embed icon.ico
var IconICO []byte

var (
	brandOnce sync.Once
	brandBmp  *ui.Bitmap
)

// BrandBitmap returns the lazily decoded transparent application icon bitmap.
func BrandBitmap() *ui.Bitmap {
	brandOnce.Do(func() {
		if bmp, err := ui.DecodeBitmap(IconPNG); err == nil {
			brandBmp = bmp
		}
	})
	return brandBmp
}
