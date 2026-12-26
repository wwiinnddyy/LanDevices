package app

import (
	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/ELY-Open-Source/CrychicUI/navigation"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var navItems = []navigation.NavItem{
	{ID: PageOverview, Label: "安全体检", Icon: "shield-check"},
	{ID: PageCleaner, Label: "垃圾清理", Icon: "trash-2"},
	{ID: PageDevice, Label: "本机信息", Icon: "laptop"},
	{ID: PagePolicies, Label: "防护中心", Icon: "sliders-horizontal"},
	{ID: PageUpdates, Label: "软件与更新", Icon: "package"},
	{ID: PageLogs, Label: "操作日志", Icon: "file-text"},
	{ID: PageSettings, Label: "系统设置", Icon: "settings"},
}

func pageMeta(id string) (title, desc string) {
	switch id {
	case PageCleaner:
		return "垃圾清理", "按当前操作系统安全扫描并清理本地临时文件与缓存"
	case PageDevice:
		return "本机信息", "查看当前终端硬件、存储空间与集控接入状态"
	case PagePolicies:
		return "防护中心", "管理本机防护项与预留的集控安全基线规则"
	case PageUpdates:
		return "软件与更新", "检查客户端组件与垃圾识别规则更新"
	case PageLogs:
		return "操作日志", "追踪本机垃圾扫描、清理释放与安全体检记录"
	case PageSettings:
		return "系统设置", "调整外观主题、交互音效与集控服务端接入配置"
	default:
		return "安全体检", "阑山设备客户端 · 一键体检、垃圾清理与本机防护"
	}
}

// View builds the full LanDevices client shell.
func (a *App) View() {
	a.ctx = ui.Current()
	ui.Box().BaseStyle(s.Direction(s.Horizontal)).Style(filled, s.Background(s.Palette.Surface)).Children(func() {
		a.sidebar()
		ui.Column().BaseStyle(colBase).Style(flexGrow, s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
			a.topBar()
			a.noticeStrip()
			layout.ScrollArea(func() {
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
			}).Style(flexGrow, s.Height(s.Fill))
		})
	})
}

func (a *App) sidebar() {
	ui.Column().BaseStyle(colBase, s.Width(228)).Style(
		s.Height(s.Fill),
		noShrink,
		s.Background(s.Palette.Background),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(16, 16, 12, 16)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(34, 34), noShrink).Style(
				s.Radius(kit.Radius(1)),
				s.Background(s.Palette.Accent),
				s.TextColor(s.Palette.AccentText),
			).Children(func() {
				ui.Icon(icon.Must("shield-check")).Style(iconSm)
			})
			ui.Column().BaseStyle(colBase, s.Gap(1)).Style(flexGrow).Children(func() {
				ui.Text("阑山设备").Style(bold, s.FontSize(kit.Rem(0.98)), single)
				kit.Muted("LanDevices 客户端").Style(s.FontSize(kit.Rem(0.72)), single)
			})
		})

		ui.ScrollView().Style(flexGrow, fillW).Children(func() {
			navigation.SideNav("主导航", navItems, a.activePage)
		})

		ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(12, 16)).Style(
			fillW,
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
				kit.Muted(func() string { return a.hostInfo.Get().PlatformName }).Style(s.FontSize(kit.Rem(0.74)), flexGrow, single)
				kit.Chip("未接集控", s.Palette.TextMuted)
			})
			ui.Box().BaseStyle(rowBase, s.Gap(6)).Style(fillW).Children(func() {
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
				ui.Box().Style(flexGrow)
				kit.Muted("v0.1.0").Style(s.FontSize(kit.Rem(0.74)))
			})
		})
	})
}

func (a *App) topBar() {
	ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(0, 24), s.Height(62)).Style(
		fillW,
		noShrink,
		s.Background(s.Palette.Background),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
			ui.Text(func() string {
				t, _ := pageMeta(a.activePage.Get())
				return t
			}).Style(bold, s.FontSize(kit.Rem(1.12)), single)
			kit.Muted(func() string {
				_, d := pageMeta(a.activePage.Get())
				return d
			}).Style(s.FontSize(kit.Rem(0.78)), single)
		})
		display.StatusBadge("本地独立模式", true)
		ui.Show(func() bool { return a.activePage.Get() != PageCleaner }, func() {
			button.Soft("垃圾清理", func() { a.activePage.Set(PageCleaner) })
		})
	})
}

func (a *App) noticeStrip() {
	ui.Show(func() bool { return a.notice.Get() != "" }, func() {
		ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(8, 24)).Style(
			fillW,
			noShrink,
			s.Background(func() s.Color { return logLevelColor(a.noticeKind.Get()).Alpha(0.1) }),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(func() s.Color { return logLevelColor(a.noticeKind.Get()).Alpha(0.3) }),
		).Children(func() {
			ui.Box().BaseStyle(dotBase).Style(s.Radius(999), s.Background(func() s.Color { return logLevelColor(a.noticeKind.Get()) }))
			ui.Text(a.notice.Get).Style(s.FontSize(kit.Rem(0.84)), flexGrow, single)
			button.Ghost("关闭", func() { a.notice.Set("") })
		})
	})
}
