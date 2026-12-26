package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// Ambient cool-mist gradient backdrop behind all floating cards and tab bar.
	backdropFrom = s.LightDark(s.Hex("#EDF3F4"), s.Hex("#091114"))
	backdropTo   = s.LightDark(s.Hex("#DCE8EA"), s.Hex("#0E1A1E"))

	// Floating card surfaces and tab bar shadows.
	cardShadow     = s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(12, 34, 40, 0.06)}
	heroShadow     = s.BoxShadow{Y: 10, Blur: 28, Color: s.RGBA(12, 34, 40, 0.09)}
	floatBarShadow = s.BoxShadow{Y: 10, Blur: 30, Color: s.RGBA(12, 34, 40, 0.11)}

	// Translucent floating pill bar tint so scrolling cards soften behind it.
	floatBarBg = s.LightDark(s.RGBA(255, 255, 255, 0.92), s.RGBA(20, 30, 34, 0.92))
)

var (
	lightThemeCache = buildLightTheme()
	darkThemeCache  = buildDarkTheme()
)

func buildLightTheme() *ui.Theme {
	t := ui.LightTheme().WithAccent(s.Hex("#0D9488"))
	t.Background = s.Hex("#FFFFFF")
	t.Surface = s.Hex("#F1F6F7")
	t.SurfaceHover = s.Hex("#E4ECEE")
	t.SurfacePressed = s.Hex("#D6E2E5")
	t.Border = s.Hex("#D8E4E7")
	t.BorderStrong = s.Hex("#B4C8CD")
	t.Text = s.Hex("#0F2024")
	t.TextMuted = s.Hex("#566F75")
	t.Success = s.Hex("#0E9F72")
	t.Warning = s.Hex("#D97706")
	t.Danger = s.Hex("#DC2626")
	t.Scrollbar = s.RGBA(15, 32, 36, 0.24)
	t.Radius = 10
	return t
}

func buildDarkTheme() *ui.Theme {
	t := ui.DarkTheme().WithAccent(s.Hex("#2DD4BF"))
	t.Background = s.Hex("#141F23")
	t.Surface = s.Hex("#1B292E")
	t.SurfaceHover = s.Hex("#23343B")
	t.SurfacePressed = s.Hex("#2B3F47")
	t.Border = s.Hex("#263940")
	t.BorderStrong = s.Hex("#39525C")
	t.Text = s.Hex("#ECF5F6")
	t.TextMuted = s.Hex("#8BA5AC")
	t.Success = s.Hex("#34D399")
	t.Warning = s.Hex("#F59E0B")
	t.Danger = s.Hex("#F87171")
	t.Scrollbar = s.RGBA(236, 245, 246, 0.26)
	t.Radius = 10
	return t
}

// lanLightTheme returns the custom LanMountain jade-teal light theme.
func lanLightTheme() *ui.Theme { return lightThemeCache }

// lanDarkTheme returns the custom LanMountain glacier-teal dark theme.
func lanDarkTheme() *ui.Theme { return darkThemeCache }
