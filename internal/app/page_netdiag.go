package app

import (
	"fmt"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/input"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/sysops"
)

func (a *App) netDiagPage() {
	ui.Column().BaseStyle(colBase, s.Gap(18), s.Padding(12, 0, 8, 0)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(16), s.Padding(6, 6, 4, 6)).Style(fillW).Children(func() {
			iconTile("wifi", s.Palette.Accent)
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text("网络与服务排障").Style(bold, s.FontSize(kit.Rem(1.38)), single)
				kit.Muted("快速排查域名解析、公网连通、本机监听端口与系统关键服务状态。").Style(s.FontSize(kit.Rem(0.84)))
			})
			seg := choice.Segments("排障视图", []string{"连通诊断", "监听端口", "关键服务"}, a.netTab)
			seg.OnChange(func() { a.EnsureNetDiagTab(a.netTab.Peek()) })
			button.Outline("导出诊断包", a.ExportDiagnosticZip)
			button.Solid(func() string {
				if a.netChecking.Get() {
					return "诊断中…"
				}
				return "立即诊断"
			}, a.RunNetworkDiag)
		})

		ui.DynamicOn(a.netTab.Get, func(tab string) {
			switch tab {
			case "监听端口":
				a.netPortsPanel()
			case "关键服务":
				a.netServicesPanel()
			default:
				a.netChecksPanel()
			}
		})
	})
}

func (a *App) netChecksPanel() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("globe", "连通性与域名诊断", func() {
			ui.Show(a.netChecking.Get, func() {
				feedback.OrbitLoader("正在探测").Style(s.Size(16, 16))
			})
			kit.Muted(func() string {
				if t := a.netLastCheckAt.Get(); t != "" {
					return "上次检测 " + t
				}
				return "尚未执行检测"
			}).Style(s.FontSize(kit.Rem(0.78)))
		})
		ui.DynamicOn(func() string {
			items := a.netChecks.Get()
			return fmt.Sprintf("%v|%d|%v", a.netChecking.Get(), len(items), items)
		}, func(_ string) {
			items := a.netChecks.Peek()
			if len(items) == 0 {
				ui.Box().BaseStyle(s.Padding(20)).Children(func() {
					kit.Muted("点击右上角“立即诊断”，自动检测域名解析、公网节点及已配置的服务地址。").Style(s.FontSize(kit.Rem(0.84)))
				})
				return
			}
			ui.Column().BaseStyle(colBase, s.Gap(8), s.Padding(12, 16, 16, 16)).Style(fillW).Children(func() {
				for _, chk := range items {
					tone := s.Palette.Success
					badge := "正常"
					if !chk.OK {
						tone = s.Palette.Danger
						badge = "异常"
					}
					ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 12)).Style(
						fillW,
						s.Radius(kit.Radius(0.9)),
						s.Background(s.Palette.Surface.Alpha(0.6)),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border),
					).Children(func() {
						iconTile("wifi", tone)
						ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow, s.MinWidth(0)).Children(func() {
							ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
								ui.Text(chk.Title).Style(bold, s.FontSize(kit.Rem(0.9)), single)
								kit.Chip(chk.Target, s.Palette.TextMuted)
							})
							kit.Muted(chk.Detail).Style(s.FontSize(kit.Rem(0.76)), single)
						})
						kit.Numeric(chk.Latency).Style(bold, s.FontSize(kit.Rem(0.82)), s.Width(64), noShrink)
						kit.Chip(badge, tone)
					})
				}
			})
		})
	})
}

func (a *App) netPortsPanel() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("waypoints", "本机监听端口", func() {
			ui.Box().BaseStyle(s.Width(200)).Style(noShrink).Children(func() {
				input.SearchInput(a.portQuery, input.SearchInputOptions{Placeholder: "筛选端口、协议或 PID…"})
			})
			kit.Muted(func() string {
				return fmt.Sprintf("共 %d 个", len(a.netPorts.Get()))
			}).Style(s.FontSize(kit.Rem(0.78)), noShrink)
			button.Outline("刷新端口", a.RefreshListeningPorts)
		})
		ui.DynamicOn(func() string {
			items := a.netPorts.Get()
			return fmt.Sprintf("%s|%d", a.portQuery.Get(), len(items))
		}, func(_ string) {
			q := strings.ToLower(strings.TrimSpace(a.portQuery.Peek()))
			var shown []sysops.ListeningPort
			for _, pt := range a.netPorts.Peek() {
				key := fmt.Sprintf("%s %s %d %d", strings.ToLower(pt.Proto), pt.Addr, pt.Port, pt.PID)
				if q != "" && !strings.Contains(key, q) {
					continue
				}
				shown = append(shown, pt)
			}
			if len(shown) == 0 {
				ui.Box().BaseStyle(s.Padding(20)).Children(func() {
					kit.Muted("暂未发现匹配的监听端口。").Style(s.FontSize(kit.Rem(0.84)))
				})
				return
			}
			if len(shown) > 120 {
				shown = shown[:120]
			}
			ui.Column().BaseStyle(colBase, s.Gap(6), s.Padding(12, 16, 16, 16)).Style(fillW).Children(func() {
				for _, pt := range shown {
					tone := s.Palette.Accent
					if pt.Proto == "UDP" {
						tone = s.Palette.Success
					}
					ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(7, 12)).Style(
						fillW,
						s.Radius(kit.Radius(0.8)),
						s.Background(s.Palette.Surface.Alpha(0.55)),
					).Children(func() {
						kit.Chip(pt.Proto, tone)
						ui.Text(fmt.Sprintf("%d", pt.Port)).Style(bold, s.FontSize(kit.Rem(0.86)), s.Width(72), noShrink)
						kit.Muted(pt.Addr).Style(s.FontSize(kit.Rem(0.8)), flexGrow, single)
						kit.Muted(fmt.Sprintf("PID %d", pt.PID)).Style(s.FontSize(kit.Rem(0.76)), s.Width(86), noShrink)
					})
				}
			})
		})
	})
}

func (a *App) netServicesPanel() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("settings", "系统关键服务状态", func() {
			button.Outline("刷新服务", a.RefreshKeyServices)
		})
		ui.DynamicOn(func() string {
			items := a.netServices.Get()
			return fmt.Sprintf("%d|%v", len(items), items)
		}, func(_ string) {
			items := a.netServices.Peek()
			if len(items) == 0 {
				ui.Box().BaseStyle(s.Padding(20)).Children(func() {
					kit.Muted("暂未获取到系统服务列表。").Style(s.FontSize(kit.Rem(0.84)))
				})
				return
			}
			ui.Column().BaseStyle(colBase, s.Gap(8), s.Padding(12, 16, 16, 16)).Style(fillW).Children(func() {
				for _, svc := range items {
					tone := s.Palette.TextMuted
					switch svc.State {
					case "running":
						tone = s.Palette.Success
					case "stopped":
						tone = s.Palette.Warning
					}
					ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(9, 12)).Style(
						fillW,
						s.Radius(kit.Radius(0.85)),
						s.Background(s.Palette.Surface.Alpha(0.55)),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border),
					).Children(func() {
						ui.Column().BaseStyle(colBase, s.Gap(1)).Style(flexGrow).Children(func() {
							ui.Text(svc.DisplayName).Style(bold, s.FontSize(kit.Rem(0.9)))
							kit.Muted(svc.Name).Style(s.FontSize(kit.Rem(0.74)))
						})
						kit.Chip(svc.Label, tone)
					})
				}
			})
		})
	})
}
