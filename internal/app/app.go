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

// View builds the floating, card-based LanDevices client shell with a top floating tab bar.
func (a *App) View() {
	a.ctx = ui.Current()
	a.applyViewTheme()

	ui.Box().BaseStyle(colBase).Style(
		filled,
		ui.GradientFill(ui.LinearGradient{From: backdropFrom, To: backdropTo, Angle: 140}),
	).Children(func() {
		a.floatingHeader()
		a.noticeStrip()
		layout.ScrollArea(func() {
			ui.Column().BaseStyle(colBase, s.Align(s.Center)).Style(fillW, s.Padding(6, 24, 28, 24)).Children(func() {
				ui.Column().BaseStyle(colBase).Style(fillW, s.MaxWidth(1160)).Children(func() {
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
		}).Style(flexGrow, fillW)
	})
}

func (a *App) floatingHeader() {
	pillLook := s.Of(
		s.Radius(999),
		s.Background(floatBarBg),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.85)),
		s.Shadow(floatBarShadow),
	)

	ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Padding(14, 24, 10, 24)).Style(fillW, noShrink).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW, s.MaxWidth(1160)).Children(func() {
			// Left floating brand pill
			ui.Box().BaseStyle(rowBase, s.Gap(8), s.Padding(5, 14, 5, 6)).Style(pillLook, noShrink).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(30, 30), noShrink).Style(
					s.Radius(999),
					s.Background(s.Palette.Accent),
					s.TextColor(s.Palette.AccentText),
				).Children(func() {
					ui.Icon(icon.Must("shield-check")).Style(iconSm)
				})
				ui.Text("阑山设备").Style(bold, s.FontSize(kit.Rem(0.94)), single)
			})

			ui.Box().Style(flexGrow)

			// Center floating pill tab bar
			a.floatingTabBar(pillLook)

			ui.Box().Style(flexGrow)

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

func (a *App) floatingTabBar(pillLook s.Attr) {
	slide := ui.Animate(&ui.Transition{Animation: ui.Snappy, Match: tabMatch{new(int)}})
	cover := s.Of(s.Position(s.Absolute), s.Insets(0))
	ui.Box().BaseStyle(rowBase, s.Gap(2), s.Padding(4)).Style(pillLook, noShrink).FocusGroup(ui.Horizontal).Label("主导航").Children(func() {
		for _, it := range navItems {
			id := it.ID
			on := func() bool { return a.activePage.Get() == id }
			b := kit.Press(ui.ButtonBase().Label(it.Label).Checked(on).BaseStyle(rowBase, s.Justify(s.Center)).Style(
				s.Radius(999),
				s.TextColor(s.Palette.TextMuted),
				s.Hover(s.TextColor(s.Palette.Text), s.Background(s.Palette.SurfaceHover.Alpha(0.7))),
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
				ui.Box().BaseStyle(rowBase, s.Gap(5), s.Padding(6, 11)).Children(func() {
					ui.Icon(icon.Must(it.Icon)).Style(iconXs)
					ui.Text(it.Label).Style(s.FontSize(kit.Rem(0.84)), s.FontWeight(func() s.Weight {
						if on() {
							return s.Bold
						}
						return s.Regular
					}), single)
				})
			})
		}
	})
}

func (a *App) noticeStrip() {
	ui.Show(func() bool { return a.notice.Get() != "" }, func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Padding(0, 24, 8, 24)).Style(fillW, noShrink).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(8, 16)).Style(
				fillW,
				s.MaxWidth(1160),
				s.Radius(kit.Radius(1.2)),
				s.Background(floatBarBg),
				s.BorderWidth(1),
				s.BorderColor(func() s.Color { return logLevelColor(a.noticeKind.Get()).Alpha(0.35) }),
				s.Shadow(cardShadow),
			).Children(func() {
				ui.Box().BaseStyle(dotBase).Style(s.Radius(999), s.Background(func() s.Color { return logLevelColor(a.noticeKind.Get()) }))
				ui.Text(a.notice.Get).Style(s.FontSize(kit.Rem(0.84)), flexGrow, single)
				button.Ghost("关闭", func() { a.notice.Set("") })
			})
		})
	})
}
