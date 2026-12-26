package app

import (
	"time"

	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	svgCheckMark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 6.3L4.8 8.9L9.8 3.2"/></svg>`))
	chkBoxBase   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Size(18, 18), s.NoShrink(true))
	swTrackBase  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Size(44, 24), s.Padding(2), s.NoShrink(true))
	swKnobBase   = s.Of(s.Size(20, 20), s.NoShrink(true))
	ctlEase      = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true, Pose: true})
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
	card := kit.Lift(floatCard()).BaseStyle(colBase, s.Gap(6), s.Padding(14, 16)).Style(flexGrow)
	return card.Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
			iconTile(iconName, ink)
			kit.Muted(label).Style(s.FontSize(kit.Rem(0.84)), flexGrow, single)
		})
		kit.Numeric(value).Style(bold, s.FontSize(kit.Rem(1.5)))
		kit.Muted(sub).Style(s.FontSize(kit.Rem(0.76)), single)
	})
}

// cleanCheckbox renders a crisp standalone checkbox without duplicate visible text.
func cleanCheckbox(a11yLabel string, checked *ui.Signal[bool], onChange func()) ui.Element {
	root := ui.CheckboxBase(checked).Label(a11yLabel).BaseStyle(rowBase, s.Justify(s.Center), s.Size(24, 24), noShrink).
		OnChange(func() {
			sound.Play(sound.Toggle)
			if onChange != nil {
				onChange()
			}
		})
	return root.Children(func() {
		ui.Box().BaseStyle(chkBoxBase).Style(
			ctlEase,
			s.Radius(5),
			s.BorderWidth(1.5),
			s.BorderColor(func() s.Color {
				if checked.Get() {
					return s.Palette.Accent
				}
				return s.Palette.BorderStrong
			}),
			s.Background(func() s.Color {
				if checked.Get() {
					return s.Palette.Accent
				}
				return s.Palette.Background
			}),
			s.TextColor(s.Palette.AccentText),
		).Children(func() {
			ui.Show(checked.Get, func() {
				ui.Icon(svgCheckMark).Style(s.Size(12, 12), noShrink)
			})
		})
	})
}

// cleanSwitch renders a compact pill switch without repeating the adjacent row title.
func cleanSwitch(a11yLabel string, on *ui.Signal[bool], onChange func()) ui.Element {
	root := ui.SwitchBase(on).Label(a11yLabel).BaseStyle(rowBase, noShrink).
		OnChange(func() {
			sound.Play(sound.Toggle)
			if onChange != nil {
				onChange()
			}
		})
	return root.Children(func() {
		ui.Box().BaseStyle(swTrackBase).Style(
			ctlEase,
			s.Radius(999),
			s.Background(func() s.Color {
				if on.Get() {
					return s.Palette.Accent
				}
				return s.Palette.BorderStrong
			}),
		).Children(func() {
			ui.Box().BaseStyle(swKnobBase).Style(
				ctlEase,
				s.Radius(999),
				s.Background(s.Hex("#FFFFFF")),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.22)}),
				s.X(func() float32 {
					if on.Get() {
						return 20
					}
					return 0
				}),
			)
		})
	})
}
