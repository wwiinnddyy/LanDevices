package app

import (
	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type tabItem struct {
	ID    string
	Label string
	Icon  string
}

var navItems = []tabItem{
	{ID: PageOverview, Label: "安全体检", Icon: "shield-check"},
	{ID: PageCleaner, Label: "垃圾清理", Icon: "trash-2"},
	{ID: PageDevice, Label: "本机信息", Icon: "laptop"},
	{ID: PagePolicies, Label: "防护中心", Icon: "sliders-horizontal"},
	{ID: PageUpdates, Label: "软件与更新", Icon: "package"},
	{ID: PageLogs, Label: "操作日志", Icon: "file-text"},
	{ID: PageSettings, Label: "系统设置", Icon: "settings"},
}

type tabMatch struct{ of *int }

// View builds the floating, card-based LanDevices client shell with a bottom floating dock.
func (a *App) View() {
	a.ctx = ui.Current()
	a.applyViewTheme()

	pillLook := s.Of(
		s.Radius(999),
		s.Background(floatBarBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Shadow(floatBarShadow),
	)

	ui.Box().BaseStyle(colBase).Style(
		filled,
		s.Overflow(s.Clip),
		ui.GradientFill(ui.LinearGradient{From: backdropFrom, To: backdropTo, Angle: 180}),
	).Children(func() {
		// Scrollable card workspace fills the window so content passes cleanly behind the bottom dock.
		layout.ScrollArea(func() {
			ui.Column().BaseStyle(colBase, s.Align(s.Center)).Style(fillW, s.Padding(72, 24, 96, 24)).Children(func() {
				ui.Column().BaseStyle(colBase, s.Gap(16)).Style(fillW, s.MaxWidth(1160)).Children(func() {
					a.noticeStrip()
					ui.DynamicOn(a.activePage.Get, func(page string) {
						switch page {
						case PageCleaner:
							a.cleanerPage()
						case PageDevice:
							a.devicePage()
						case PagePolicies:
							a.policiesPage()
						case PageUpdates:
							a.updatesPage()
						case PageLogs:
							a.logsPage()
						case PageSettings:
							a.settingsPage()
						default:
							a.overviewPage()
						}
					})
				})
			})
		}).Style(filled)

		// Floating top brand & utility pills
		a.floatingTopBar(pillLook)

		// Floating bottom pill dock (navigation tabs)
		a.floatingBottomDock(pillLook)
	})
}

func (a *App) floatingTopBar(pillLook s.Attr) {
	ui.Box().PassThrough(true).BaseStyle(rowBase, s.Justify(s.Center), s.Padding(14, 24, 0, 24)).Style(
		s.Position(s.Absolute),
		s.Top(0),
		s.Left(0),
		s.Right(0),
	).Children(func() {
		ui.Box().PassThrough(true).BaseStyle(rowBase, s.Gap(12)).Style(fillW, s.MaxWidth(1160)).Children(func() {
			// Left floating brand pill
			ui.Box().BaseStyle(rowBase, s.Gap(8), s.Padding(5, 14, 5, 6)).Style(pillLook, noShrink).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(28, 28), noShrink).Style(
					s.Radius(999),
					s.Background(s.Palette.Accent),
					s.TextColor(s.Palette.AccentText),
				).Children(func() {
					ui.Icon(icon.Must("shield-check")).Style(iconXs)
				})
				ui.Text("阑山设备").Style(bold, s.FontSize(kit.Rem(0.92)), single)
				kit.Muted("LanDevices").Style(s.FontSize(kit.Rem(0.76)), single)
			})

			ui.Box().PassThrough(true).Style(flexGrow)

			// Right floating utility pill
			ui.Box().BaseStyle(rowBase, s.Gap(4), s.Padding(4, 6)).Style(pillLook, noShrink).Children(func() {
				tg := button.ThemeToggle(a.darkIconState, button.ThemeToggleOptions{Label: "切换明暗主题"})
				tg.OnChange(func() {
					a.ToggleDarkQuick(a.darkIconState.Peek())
				})
				ui.ButtonBase().Label("切换音效").Checked(a.soundEnabled.Get).BaseStyle(rowBase, s.Justify(s.Center), s.Size(32, 32)).Style(
					s.Radius(999),
					s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
				).OnClick(func() {
					next := !a.soundEnabled.Peek()
					a.soundEnabled.Set(next)
					a.ApplySound()
					if next {
						sound.Play(sound.Tap)
					}
				}).Children(func() {
					ui.DynamicOn(a.soundEnabled.Get, func(on bool) {
						if on {
							ui.Icon(icon.Must("volume-2")).Style(iconSm)
						} else {
							ui.Icon(icon.Must("volume-x")).Style(iconSm)
						}
					})
				})
			})
		})
	})
}

func (a *App) floatingBottomDock(pillLook s.Attr) {
	slide := ui.Animate(&ui.Transition{Animation: ui.Snappy, Match: tabMatch{new(int)}})
	cover := s.Of(s.Position(s.Absolute), s.Insets(0))

	ui.Box().PassThrough(true).BaseStyle(rowBase, s.Justify(s.Center), s.Padding(0, 24, 18, 24)).Style(
		s.Position(s.Absolute),
		s.Bottom(0),
		s.Left(0),
		s.Right(0),
	).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(4), s.Padding(5)).Style(pillLook, noShrink).FocusGroup(ui.Horizontal).Label("主导航").Children(func() {
			for _, it := range navItems {
				id := it.ID
				on := func() bool { return a.activePage.Get() == id }
				b := kit.Press(ui.ButtonBase().Label(it.Label).Checked(on).BaseStyle(rowBase, s.Justify(s.Center)).Style(
					s.Radius(999),
					s.TextColor(s.Palette.TextMuted),
					s.Hover(s.TextColor(s.Palette.Text), s.Background(s.Palette.SurfaceHover.Alpha(0.75))),
					s.Checked(s.TextColor(s.Palette.Accent)),
				))
				kit.OnClick(b, sound.Select, func() {
					if a.activePage.Peek() != id {
						a.activePage.Set(id)
					}
				}).Children(func() {
					ui.Show(on, func() {
						ui.Box().Style(cover, slide, s.Radius(999), s.Background(s.Palette.Accent.Alpha(0.14)))
					})
					ui.Box().BaseStyle(rowBase, s.Gap(6), s.Padding(8, 14)).Children(func() {
						ui.Icon(icon.Must(it.Icon)).Style(iconSm)
						ui.Text(it.Label).Style(s.FontSize(kit.Rem(0.86)), s.FontWeight(func() s.Weight {
							if on() {
								return s.Bold
							}
							return s.Regular
						}), single)
					})
				})
			}
		})
	})
}

func (a *App) noticeStrip() {
	ui.Show(func() bool { return a.notice.Get() != "" }, func() {
		ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(10, 16)).Style(
			fillW,
			s.Radius(kit.Radius(1.25)),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color { return logLevelColor(a.noticeKind.Get()).Alpha(0.35) }),
			s.Shadow(cardShadow),
		).Children(func() {
			ui.Box().BaseStyle(dotBase).Style(s.Radius(999), s.Background(func() s.Color { return logLevelColor(a.noticeKind.Get()) }))
			ui.Text(a.notice.Get).Style(s.FontSize(kit.Rem(0.84)), flexGrow, single)
			button.Ghost("关闭", func() { a.notice.Set("") })
		})
	})
}
