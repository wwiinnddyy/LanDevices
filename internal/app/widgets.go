package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	filled      = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	fillW       = s.Width(s.Fill)
	flexGrow    = s.Of(s.Grow(1), s.MinWidth(0))
	noShrink    = s.NoShrink(true)
	bold        = s.FontWeight(s.Bold)
	single      = s.Of(s.SingleLine(true), s.MinWidth(0))
	rowBase     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center))
	colBase     = s.Of(s.Direction(s.Vertical))
	cardPadBase = s.Of(s.Direction(s.Vertical), s.Gap(12), s.Padding(16))
	iconSm      = s.Of(s.Size(16, 16), s.NoShrink(true))
	iconXs      = s.Of(s.Size(14, 14), s.NoShrink(true))
	tileBase    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Size(34, 34), s.NoShrink(true))
	dotBase     = s.Of(s.Size(8, 8), s.NoShrink(true))
)

func checkStatusLabel(st CheckStatus) string {
	switch st {
	case CheckOK:
		return "正常"
	case CheckIssue:
		return "待处理"
	case CheckScanning:
		return "检测中"
	case CheckFixed:
		return "已处理"
	default:
		return string(st)
	}
}

func checkStatusColor(st CheckStatus) s.Color {
	switch st {
	case CheckOK, CheckFixed:
		return s.Palette.Success
	case CheckIssue:
		return s.Palette.Warning
	case CheckScanning:
		return s.Palette.Accent
	default:
		return s.Palette.TextMuted
	}
}

func severityColor(sev string) s.Color {
	switch sev {
	case "高危":
		return s.Palette.Danger
	case "重要":
		return s.Palette.Warning
	default:
		return s.Palette.Accent
	}
}

func logLevelColor(lvl LogLevel) s.Color {
	switch lvl {
	case LogOK:
		return s.Palette.Success
	case LogWarn:
		return s.Palette.Warning
	case LogErr:
		return s.Palette.Danger
	default:
		return s.Palette.Accent
	}
}

func iconTile(name string, ink s.Color) ui.Element {
	return ui.Box().BaseStyle(tileBase).Style(
		s.Radius(kit.Radius(1)),
		s.Background(ink.Alpha(0.12)),
		s.TextColor(ink),
	).Children(func() {
		ui.Icon(icon.Must(name)).Style(iconSm)
	})
}

func floatCard() ui.Element {
	return ui.Column().Style(
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.85)),
		s.Radius(kit.Radius(1.25)),
		s.Shadow(cardShadow),
	)
}

func floatHeroCard() ui.Element {
	return ui.Column().Style(
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.75)),
		s.Radius(kit.Radius(1.5)),
		s.Shadow(heroShadow),
	)
}

func kpiCard(iconName, label string, value func() string, sub func() string, ink s.Color) ui.Element {
	card := kit.Lift(floatCard()).BaseStyle(cardPadBase, s.Gap(8)).Style(flexGrow)
	return card.Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
			iconTile(iconName, ink)
			kit.Muted(label).Style(s.FontSize(kit.Rem(0.85)), flexGrow, single)
		})
		kit.Numeric(value).Style(bold, s.FontSize(kit.Rem(1.65)))
		kit.Muted(sub).Style(s.FontSize(kit.Rem(0.78)), single)
	})
}

func usageRow(label string, pct func() float64) ui.Element {
	return ui.Column().BaseStyle(colBase, s.Gap(4)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
			kit.Muted(label).Style(s.FontSize(kit.Rem(0.8)), flexGrow)
			kit.Numeric(func() string { return fmt.Sprintf("%.0f%%", pct()) }).Style(s.FontSize(kit.Rem(0.8)), bold)
		})
		track := ui.Box().BaseStyle(s.Height(6)).Style(fillW, s.Radius(999), s.Background(s.Palette.SurfaceHover), s.Overflow(s.Clip))
		fillAnim := ui.AnimateTo(func() float32 {
			v := pct() / 100
			if v < 0 {
				return 0
			}
			if v > 1 {
				return 1
			}
			return float32(v)
		}, ui.Smooth)
		track.Children(func() {
			ui.Box().Style(
				s.Height(s.Fill),
				s.Width(func() s.Length { return s.Percent(fillAnim.Get() * 100) }),
				s.Radius(999),
				s.Background(func() s.Color {
					v := pct()
					if v >= 80 {
						return s.Palette.Danger
					}
					if v >= 65 {
						return s.Palette.Warning
					}
					return s.Palette.Accent
				}),
			)
		})
	})
}
