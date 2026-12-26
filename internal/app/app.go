package app

import (
	"fmt"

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
	{ID: PageDevices, Label: "设备终端", Icon: "monitor"},
	{ID: PagePolicies, Label: "防护策略", Icon: "sliders-horizontal"},
	{ID: PagePatches, Label: "软件与补丁", Icon: "package"},
	{ID: PageLogs, Label: "操作日志", Icon: "file-text"},
	{ID: PageSettings, Label: "系统设置", Icon: "settings"},
}

func pageMeta(id string) (title, desc string) {
	switch id {
	case PageDevices:
		return "设备终端", "查看受控设备运行状态并执行远程管控动作"
	case PagePolicies:
		return "防护策略", "统一编排安全基线、外设管控与审计规则"
	case PagePatches:
		return "软件与补丁", "向受影响终端推送系统安全更新与组件升级"
	case PageLogs:
		return "操作日志", "追踪集控指令、策略变更与安全告警历史"
	case PageSettings:
		return "系统设置", "调整外观主题、音效提示与集控连接参数"
	default:
		return "安全体检", "系统管家与集控总览，快速检测并修复终端风险"
	}
}

// View builds the full LanDevices desktop shell.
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
					case PageDevices:
						a.devicesPage()
					case PagePolicies:
						a.policiesPage()
					case PagePatches:
						a.patchesPage()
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
		// Brand header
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
				kit.Muted("LanDevices 集控").Style(s.FontSize(kit.Rem(0.72)), single)
			})
		})

		// Navigation list
		ui.ScrollView().Style(flexGrow, fillW).Children(func() {
			navigation.SideNav("主导航", navItems, a.activePage)
		})

		// Footer status & quick toggles
		ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(12, 16)).Style(
			fillW,
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
				kit.Muted(func() string {
					return fmt.Sprintf("在线 %d/%d", a.onlineCount.Get(), len(a.devices.Get()))
				}).Style(s.FontSize(kit.Rem(0.78)), flexGrow)
				kit.Chip("模拟集群", s.Palette.Accent)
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
		display.StatusBadge("本地模拟运行", true)
		ui.Show(func() bool { return a.activePage.Get() != PageOverview }, func() {
			button.Soft("一键体检", a.StartScan)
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
