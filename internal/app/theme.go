package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AccentPreset defines a curated light/dark accent palette pair.
type AccentPreset struct {
	ID          string
	Name        string
	LightHex    string
	LightHover  string
	LightPress  string
	DarkHex     string
	DarkHover   string
	DarkPress   string
	DarkTextHex string
}

const defaultAccentID = "blue"

// accentPresets lists the built-in theme colors ordered with the deeper default blue first.
var accentPresets = []AccentPreset{
	{
		ID:          "blue",
		Name:        "深海蓝",
		LightHex:    "#2563EB",
		LightHover:  "#1D4ED8",
		LightPress:  "#1E40AF",
		DarkHex:     "#60A5FA",
		DarkHover:   "#93C5FD",
		DarkPress:   "#3B82F6",
		DarkTextHex: "#0B1B3A",
	},
	{
		ID:          "indigo",
		Name:        "靛青蓝",
		LightHex:    "#4F46E5",
		LightHover:  "#4338CA",
		LightPress:  "#3730A3",
		DarkHex:     "#818CF8",
		DarkHover:   "#A5B4FC",
		DarkPress:   "#6366F1",
		DarkTextHex: "#14123D",
	},
	{
		ID:          "sky",
		Name:        "晴空蓝",
		LightHex:    "#0284C7",
		LightHover:  "#0369A1",
		LightPress:  "#075985",
		DarkHex:     "#38BDF8",
		DarkHover:   "#7DD3FC",
		DarkPress:   "#0EA5E9",
		DarkTextHex: "#082F49",
	},
	{
		ID:          "teal",
		Name:        "松石青",
		LightHex:    "#0F766E",
		LightHover:  "#115E59",
		LightPress:  "#134E4A",
		DarkHex:     "#2DD4BF",
		DarkHover:   "#5EEAD4",
		DarkPress:   "#14B8A6",
		DarkTextHex: "#042F2E",
	},
	{
		ID:          "emerald",
		Name:        "翡翠绿",
		LightHex:    "#15803D",
		LightHover:  "#166534",
		LightPress:  "#14532D",
		DarkHex:     "#4ADE80",
		DarkHover:   "#86EFAC",
		DarkPress:   "#22C55E",
		DarkTextHex: "#052E16",
	},
	{
		ID:          "slate",
		Name:        "石墨灰",
		LightHex:    "#334155",
		LightHover:  "#1E293B",
		LightPress:  "#0F172A",
		DarkHex:     "#CBD5E1",
		DarkHover:   "#E2E8F0",
		DarkPress:   "#94A3B8",
		DarkTextHex: "#0F172A",
	},
}

type uiPrefs struct {
	ThemeMode         string   `json:"theme_mode,omitempty"`
	AccentID          string   `json:"accent_id,omitempty"`
	CustomHex         string   `json:"custom_hex,omitempty"`
	CloseToTray       *bool    `json:"close_to_tray,omitempty"`
	SoundEnabled      *bool    `json:"sound_enabled,omitempty"`
	SoundVolume       *float64 `json:"sound_volume,omitempty"`
	AutoScan          *bool    `json:"auto_scan,omitempty"`
	ScheduleMode      string   `json:"schedule_mode,omitempty"`
	ScheduleAutoClean *bool    `json:"schedule_auto_clean,omitempty"`
	LastScheduleAt    int64    `json:"last_schedule_at,omitempty"`
}

func boolOr(p *bool, fallback bool) bool {
	if p == nil {
		return fallback
	}
	return *p
}

func floatOr(p *float64, fallback float64) float64 {
	if p == nil {
		return fallback
	}
	return *p
}

func boolPtr(v bool) *bool       { return &v }
func floatPtr(v float64) *float64 { return &v }

func defaultUIPrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "LanDevices", "ui_prefs.json")
}

func loadUIPrefs(path string) uiPrefs {
	if path == "" {
		return uiPrefs{ThemeMode: "跟随系统", AccentID: defaultAccentID}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return uiPrefs{ThemeMode: "跟随系统", AccentID: defaultAccentID}
	}
	var p uiPrefs
	if err := json.Unmarshal(data, &p); err != nil {
		return uiPrefs{ThemeMode: "跟随系统", AccentID: defaultAccentID}
	}
	if p.ThemeMode == "" {
		p.ThemeMode = "跟随系统"
	}
	if p.AccentID == "" {
		p.AccentID = defaultAccentID
	}
	return p
}

func saveUIPrefs(path string, p uiPrefs) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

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

func findAccentPreset(id string) AccentPreset {
	for _, p := range accentPresets {
		if p.ID == id {
			return p
		}
	}
	return accentPresets[0]
}

// normalizeHexColor validates "#RRGGBB" or "RRGGBB" and returns uppercase "#RRGGBB" plus RGB bytes.
func normalizeHexColor(raw string) (hex string, r, g, b uint8, err error) {
	v := strings.TrimSpace(raw)
	v = strings.TrimPrefix(v, "#")
	if len(v) != 6 {
		return "", 0, 0, 0, errors.New("请输入 6 位十六进制色值，例如 #2563EB")
	}
	val, pErr := strconv.ParseUint(v, 16, 32)
	if pErr != nil {
		return "", 0, 0, 0, errors.New("色值格式无效，仅支持 0-9 与 A-F")
	}
	r = uint8((val >> 16) & 0xFF)
	g = uint8((val >> 8) & 0xFF)
	b = uint8(val & 0xFF)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b), r, g, b, nil
}

func adjustRGB(r, g, b uint8, factor float64) s.Color {
	clamp := func(v float64) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	if factor < 0 {
		k := 1 + factor
		return s.RGB(clamp(float64(r)*k), clamp(float64(g)*k), clamp(float64(b)*k))
	}
	return s.RGB(
		clamp(float64(r)+(255-float64(r))*factor),
		clamp(float64(g)+(255-float64(g))*factor),
		clamp(float64(b)+(255-float64(b))*factor),
	)
}

func accentTextFor(r, g, b uint8) s.Color {
	// Fast perceptual luminance check for readable button foreground contrast.
	lum := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255.0
	if lum > 0.62 {
		return s.Hex("#0F172A")
	}
	return s.Hex("#FFFFFF")
}

func buildThemePair(accentID, customHex string) (light, dark, usbLight, usbDark *ui.Theme) {
	light = ui.LightTheme()
	light.Dark = false
	light.Background = s.Hex("#FFFFFF")
	light.Surface = s.Hex("#F4F6F9")
	light.SurfaceHover = s.Hex("#E9EEF3")
	light.SurfacePressed = s.Hex("#DFE6EE")
	light.Border = s.Hex("#E2E8F0")
	light.BorderStrong = s.Hex("#CBD5E1")
	light.Text = s.Hex("#0F172A")
	light.TextMuted = s.Hex("#64748B")
	light.InactiveAccent = s.Hex("#94A3B8")
	light.Success = s.Hex("#16A34A")
	light.Warning = s.Hex("#D97706")
	light.Danger = s.Hex("#DC2626")
	light.Scrollbar = s.RGBA(15, 23, 42, 0.22)
	light.Radius = 10

	dark = ui.DarkTheme()
	dark.Dark = true
	dark.Background = s.Hex("#16181D")
	dark.Surface = s.Hex("#1F2229")
	dark.SurfaceHover = s.Hex("#282C35")
	dark.SurfacePressed = s.Hex("#323742")
	dark.Border = s.Hex("#2A2E38")
	dark.BorderStrong = s.Hex("#3D4352")
	dark.Text = s.Hex("#F8FAFC")
	dark.TextMuted = s.Hex("#94A3B8")
	dark.InactiveAccent = s.Hex("#64748B")
	dark.Success = s.Hex("#22C55E")
	dark.Warning = s.Hex("#F59E0B")
	dark.Danger = s.Hex("#EF4444")
	dark.Scrollbar = s.RGBA(248, 250, 252, 0.24)
	dark.Radius = 10

	if accentID == "custom" {
		if _, r, g, b, err := normalizeHexColor(customHex); err == nil {
			light.Accent = s.RGB(r, g, b)
			light.AccentHover = adjustRGB(r, g, b, -0.14)
			light.AccentPressed = adjustRGB(r, g, b, -0.26)
			light.AccentText = accentTextFor(r, g, b)
			light.Selection = s.RGBA(r, g, b, 0.20)
			light.Focus = s.RGBA(r, g, b, 0.48)

			dark.Accent = adjustRGB(r, g, b, 0.22)
			dark.AccentHover = adjustRGB(r, g, b, 0.36)
			dark.AccentPressed = adjustRGB(r, g, b, 0.08)
			// Recompute text contrast against the lightened dark-mode accent.
			dr := uint8(float64(r) + (255-float64(r))*0.22 + 0.5)
			dg := uint8(float64(g) + (255-float64(g))*0.22 + 0.5)
			db := uint8(float64(b) + (255-float64(b))*0.22 + 0.5)
			dark.AccentText = accentTextFor(dr, dg, db)
			dark.Selection = s.RGBA(dr, dg, db, 0.28)
			dark.Focus = s.RGBA(dr, dg, db, 0.54)
		} else {
			applyPresetColors(light, dark, findAccentPreset(defaultAccentID))
		}
	} else {
		applyPresetColors(light, dark, findAccentPreset(accentID))
	}

	usbLight = withTransparentRoot(light)
	usbDark = withTransparentRoot(dark)
	return light, dark, usbLight, usbDark
}

func applyPresetColors(light, dark *ui.Theme, p AccentPreset) {
	light.Accent = s.Hex(p.LightHex)
	light.AccentHover = s.Hex(p.LightHover)
	light.AccentPressed = s.Hex(p.LightPress)
	light.AccentText = s.Hex("#FFFFFF")
	_, lr, lg, lb, _ := normalizeHexColor(p.LightHex)
	light.Selection = s.RGBA(lr, lg, lb, 0.20)
	light.Focus = s.RGBA(lr, lg, lb, 0.48)

	dark.Accent = s.Hex(p.DarkHex)
	dark.AccentHover = s.Hex(p.DarkHover)
	dark.AccentPressed = s.Hex(p.DarkPress)
	dark.AccentText = s.Hex(p.DarkTextHex)
	_, dr, dg, db, _ := normalizeHexColor(p.DarkHex)
	dark.Selection = s.RGBA(dr, dg, db, 0.28)
	dark.Focus = s.RGBA(dr, dg, db, 0.54)
}

func withTransparentRoot(base *ui.Theme) *ui.Theme {
	cp := *base
	// MyGo paints the window's root element with Theme.Background; setting it
	// transparent lets standalone rounded floating panels show the desktop
	// through instead of drawing an opaque rectangle behind the shadow gutter.
	cp.Background = s.Transparent
	return &cp
}
