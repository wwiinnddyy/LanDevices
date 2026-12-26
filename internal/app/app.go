package app

import (
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/resources"
)

type tabItem struct {
	ID    string
	Label string
	Icon  string
}

var navItems = []tabItem{
	{ID: PageOverview, Label: "安全体检", Icon: "shield-check"},
	{ID: PageAntivirus, Label: "病毒查杀", Icon: "scan-search"},
	{ID: PageCleaner, Label: "垃圾清理", Icon: "trash-2"},
	{ID: PageFreeze, Label: "冰点还原", Icon: "snowflake"},
	{ID: PageRemote, Label: "远程协助", Icon: "tv-minimal-play"},
	{ID: PageDevice, Label: "性能看板", Icon: "activity"},
	{ID: PagePolicies, Label: "防护", Icon: "sliders-horizontal"},
	{ID: PageLogs, Label: "日志", Icon: "file-text"},
	{ID: PageSettings, Label: "设置", Icon: "settings"},
}

var (
	svgWinMin     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round"><line x1="2" y1="6" x2="10" y2="6"/></svg>`))
	svgWinMax     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="2" y="2" width="8" height="8" rx="1.5"/></svg>`))
	svgWinRestore = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linejoin="round"><path d="M4 3.5V2.6c0-.6.5-1.1 1.1-1.1h4.3c.6 0 1.1.5 1.1 1.1v4.3c0 .6-.5 1.1-1.1 1.1H8.5"/><rect x="1.5" y="4" width="6.5" height="6.5" rx="1.2"/></svg>`))
	svgWinClose   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round"><path d="M2.5 2.5L9.5 9.5M9.5 2.5L2.5 9.5"/></svg>`))
	iconWinCtl    = s.Of(s.Size(12, 12), s.NoShrink(true))
)

type tabMatch struct{ of *int }

// View builds the floating, card-based LanDevices client shell with integrated
// custom window controls at the top and a floating dock tab bar at the bottom.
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
	).Draw(drawArchitecturalBackdrop).Children(func() {
		// Scrollable card workspace fills the window so content passes cleanly behind floating bars.
		layout.ScrollArea(func() {
			ui.Column().BaseStyle(colBase, s.Align(s.Center)).Style(fillW, s.Padding(72, 24, 96, 24)).Children(func() {
				ui.Column().BaseStyle(colBase, s.Gap(16)).Style(fillW, s.MaxWidth(1160)).Children(func() {
					ui.DynamicOn(a.activePage.Get, func(page string) {
						wrap := ui.Column().BaseStyle(colBase).Style(fillW)
						kit.Arrive(wrap, kit.From{Y: 8, Fade: 1}, 0).Children(func() {
							switch page {
							case PageAntivirus:
								a.antivirusPage()
							case PageCleaner:
								a.cleanerPage()
							case PageFreeze:
								a.freezePage()
							case PageRemote:
								a.remotePage()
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
			})
		}).Style(filled)

		// Integrated draggable top title bar with brand pill and custom-drawn window controls.
		a.floatingTitleBar(pillLook)

		// Floating toast pill hovering above the bottom dock (never shifts page layout).
		a.floatingToast()

		// Floating bottom pill dock (navigation tabs).
		a.floatingBottomDock(pillLook)
	})
}

func (a *App) floatingTitleBar(pillLook s.Attr) {
	ctlBtn := s.Of(
		s.Radius(999),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	closeBtn := s.Of(
		s.Radius(999),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#FFFFFF"))),
		s.Pressed(s.Background(s.Palette.Danger.Alpha(0.85)), s.TextColor(s.Hex("#FFFFFF"))),
	)

	// The full top strip drags the window (double-click toggles maximize via native titlebar hook).
	ui.Box().DragWindow().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Padding(12, 16, 0, 16)).Style(
		s.Position(s.Absolute),
		s.Top(0),
		s.Left(0),
		s.Right(0),
		s.Height(56),
	).Children(func() {
		// Left floating brand pill
		ui.Box().BaseStyle(rowBase, s.Gap(8), s.Padding(6, 14, 6, 10)).Style(pillLook, noShrink).Children(func() {
			if bmp := resources.BrandBitmap(); bmp != nil {
				ui.Image(bmp).Style(s.Size(22, 22), noShrink)
			}
			ui.Text("阑山设备").Style(bold, s.FontSize(kit.Rem(0.9)), single)
			kit.Muted("LanDevices").Style(s.FontSize(kit.Rem(0.75)), single)
		})

		// Right integrated window controls pill
		ui.Box().BaseStyle(rowBase, s.Gap(2), s.Padding(4)).Style(pillLook, noShrink).Children(func() {
			ui.ButtonBase().Label("最小化").Tooltip("最小化").BaseStyle(rowBase, s.Justify(s.Center), s.Size(30, 28)).Style(ctlBtn).
				OnClick(a.MinimizeWindow).Children(func() {
				ui.Icon(svgWinMin).Style(iconWinCtl)
			})

			ui.ButtonBase().Label(func() string {
				if a.maximized.Get() {
					return "还原窗口"
				}
				return "最大化"
			}).Tooltip(func() string {
				if a.maximized.Get() {
					return "还原"
				}
				return "最大化"
			}).BaseStyle(rowBase, s.Justify(s.Center), s.Size(30, 28)).Style(ctlBtn).
				OnClick(a.ToggleMaximizeWindow).Children(func() {
				ui.DynamicOn(a.maximized.Get, func(maxed bool) {
					if maxed {
						ui.Icon(svgWinRestore).Style(iconWinCtl)
					} else {
						ui.Icon(svgWinMax).Style(iconWinCtl)
					}
				})
			})

			ui.ButtonBase().Label("关闭窗口").Tooltip("关闭").BaseStyle(rowBase, s.Justify(s.Center), s.Size(30, 28)).Style(closeBtn).
				OnClick(a.CloseWindow).Children(func() {
				ui.Icon(svgWinClose).Style(iconWinCtl)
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
						if id == PageAntivirus {
							a.EnsureAVStatus()
						}
					}
				}).Children(func() {
					ui.Show(on, func() {
						ui.Box().Style(cover, slide, s.Radius(999), s.Background(s.Palette.Accent.Alpha(0.14)))
					})
					ui.Box().BaseStyle(rowBase, s.Gap(5), s.Padding(8, 12)).Children(func() {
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

func (a *App) floatingToast() {
	ui.Box().PassThrough(true).BaseStyle(rowBase, s.Justify(s.Center), s.Padding(0, 24)).Style(
		s.Position(s.Absolute),
		s.Bottom(80),
		s.Left(0),
		s.Right(0),
	).Children(func() {
		ui.DynamicOn(func() string {
			if a.notice.Get() == "" {
				return ""
			}
			return string(a.noticeKind.Get())
		}, func(kind string) {
			if kind == "" {
				return
			}
			iconName := "info"
			toneInk := s.Palette.Accent
			switch LogLevel(kind) {
			case LogOK:
				iconName = "circle-check"
				toneInk = s.Palette.Success
			case LogWarn:
				iconName = "triangle-alert"
				toneInk = s.Palette.Warning
			case LogErr:
				iconName = "circle-alert"
				toneInk = s.Palette.Danger
			}
			pill := ui.Box().BaseStyle(rowBase, s.Gap(9), s.Padding(7, 8, 7, 12)).Style(
				s.MaxWidth(640),
				s.Radius(999),
				s.Background(floatBarBg),
				s.BorderWidth(1),
				s.BorderColor(toneInk.Alpha(0.32)),
				s.Shadow(floatBarShadow),
				s.Exit(s.Y(10), s.Opacity(0)),
			)
			kit.Arrive(pill, kit.From{Y: 12, Fade: 1}, 0).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(22, 22), noShrink).Style(
					s.Radius(999),
					s.Background(toneInk.Alpha(0.14)),
					s.TextColor(toneInk),
				).Children(func() {
					ui.Icon(icon.Must(iconName)).Style(s.Size(13, 13), noShrink)
				})
				ui.Text(a.notice.Get).Style(s.FontSize(kit.Rem(0.84)), s.SingleLine(true), s.MinWidth(0))
				ui.ButtonBase().Label("关闭").Tooltip("关闭").BaseStyle(rowBase, s.Justify(s.Center), s.Size(22, 22), noShrink).Style(
					s.Radius(999),
					s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
				).OnClick(func() { a.notice.Set("") }).Children(func() {
					ui.Icon(svgWinClose).Style(s.Size(10, 10), noShrink)
				})
			})
		})
	})
}
