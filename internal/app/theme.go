package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// Frosted translucent card surface so the geometric backdrop breathes gently behind content.
	frostedCardBg     = s.LightDark(s.RGBA(255, 255, 255, 0.84), s.RGBA(22, 26, 33, 0.78))
	frostedCardBorder = s.LightDark(s.RGBA(226, 232, 240, 0.9), s.RGBA(255, 255, 255, 0.08))

	// Neutral monochrome elevation shadows.
	cardShadow     = s.BoxShadow{Y: 3, Blur: 14, Color: s.LightDark(s.RGBA(15, 23, 42, 0.055), s.RGBA(0, 0, 0, 0.36))}
	heroShadow     = s.BoxShadow{Y: 8, Blur: 24, Color: s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(0, 0, 0, 0.42))}
	floatBarShadow = s.BoxShadow{Y: 12, Blur: 32, Color: s.LightDark(s.RGBA(15, 23, 42, 0.12), s.RGBA(0, 0, 0, 0.54))}

	// Translucent white/charcoal floating pills so cards soften behind the dock.
	floatBarBg = s.LightDark(s.RGBA(255, 255, 255, 0.9), s.RGBA(20, 23, 29, 0.86))
)

var (
	lightThemeCache            = buildLightTheme()
	darkThemeCache             = buildDarkTheme()
	transparentLightThemeCache = withTransparentRoot(lightThemeCache)
	transparentDarkThemeCache  = withTransparentRoot(darkThemeCache)
)

func withTransparentRoot(base *ui.Theme) *ui.Theme {
	cp := *base
	// MyGo paints the window's root element with Theme.Background; setting it
	// transparent lets standalone rounded floating panels show the desktop
	// through instead of drawing an opaque rectangle behind the shadow gutter.
	cp.Background = s.Transparent
	return &cp
}

func buildLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Dark = false
	t.Background = s.Hex("#FFFFFF")
	t.Surface = s.Hex("#F4F6F9")
	t.SurfaceHover = s.Hex("#E9EEF3")
	t.SurfacePressed = s.Hex("#DFE6EE")
	t.Border = s.Hex("#E2E8F0")
	t.BorderStrong = s.Hex("#CBD5E1")
	t.Text = s.Hex("#0F172A")
	t.TextMuted = s.Hex("#64748B")
	// Pure sky blue accent with crisp white text contrast.
	t.Accent = s.Hex("#0284C7")
	t.AccentHover = s.Hex("#0369A1")
	t.AccentPressed = s.Hex("#075985")
	t.AccentText = s.Hex("#FFFFFF")
	t.InactiveAccent = s.Hex("#94A3B8")
	t.Selection = s.RGBA(14, 165, 233, 0.22)
	t.Focus = s.RGBA(14, 165, 233, 0.5)
	t.Success = s.Hex("#16A34A")
	t.Warning = s.Hex("#D97706")
	t.Danger = s.Hex("#DC2626")
	t.Scrollbar = s.RGBA(15, 23, 42, 0.22)
	t.Radius = 10
	return t
}

func buildDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = s.Hex("#16181D")
	t.Surface = s.Hex("#1F2229")
	t.SurfaceHover = s.Hex("#282C35")
	t.SurfacePressed = s.Hex("#323742")
	t.Border = s.Hex("#2A2E38")
	t.BorderStrong = s.Hex("#3D4352")
	t.Text = s.Hex("#F8FAFC")
	t.TextMuted = s.Hex("#94A3B8")
	// Luminous sky blue accent on clean obsidian black.
	t.Accent = s.Hex("#38BDF8")
	t.AccentHover = s.Hex("#7DD3FC")
	t.AccentPressed = s.Hex("#0EA5E9")
	t.AccentText = s.Hex("#082F49")
	t.InactiveAccent = s.Hex("#64748B")
	t.Selection = s.RGBA(56, 189, 248, 0.28)
	t.Focus = s.RGBA(56, 189, 248, 0.55)
	t.Success = s.Hex("#22C55E")
	t.Warning = s.Hex("#F59E0B")
	t.Danger = s.Hex("#EF4444")
	t.Scrollbar = s.RGBA(248, 250, 252, 0.24)
	t.Radius = 10
	return t
}

// lanLightTheme returns the monochrome + sky-blue light theme.
func lanLightTheme() *ui.Theme { return lightThemeCache }

// lanDarkTheme returns the monochrome + sky-blue dark theme.
func lanDarkTheme() *ui.Theme { return darkThemeCache }

// usbLightTheme / usbDarkTheme keep the root surface transparent for the standalone floating popup window.
func usbLightTheme() *ui.Theme { return transparentLightThemeCache }
func usbDarkTheme() *ui.Theme  { return transparentDarkThemeCache }
