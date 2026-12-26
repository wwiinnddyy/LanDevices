package app

import (
	"fmt"
	"slices"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/dashboard"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) overviewPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		a.overviewHero()
		a.overviewKPIs()
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(16)).Style(s.Grow(3), s.MinWidth(0)).Children(func() {
				a.overviewChecksCard()
			})
			ui.Column().BaseStyle(colBase, s.Gap(16)).Style(s.Grow(2), s.MinWidth(280)).Children(func() {
				a.overviewDeviceShare()
				a.overviewRecentLogs()
			})
		})
	})
}

func (a *App) overviewHero() {
	kit.Card().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(20), s.Padding(20)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(s.Width(272)).Style(noShrink).Children(func() {
			dashboard.HealthRing(func() float64 { return float64(a.healthScore.Get()) }, dashboard.HealthRingOptions{
				Label: "集群健康评分",
				Good:  "状态良好",
				Fair:  "需要关注",
				Poor:  "存在风险",
				Note: func() string {
					if a.scanning.Get() {
						return a.scanStage.Get()
					}
					if n := a.issueCount.Get(); n > 0 {
						return fmt.Sprintf("发现 %d 项待修复风险", n)
					}
					return "上次体检：" + a.lastScan.Get()
				},
			})
		})

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Text(func() string {
				if a.scanning.Get() {
					return "正在全面体检终端安全…"
				}
				if a.issueCount.Get() > 0 {
					return "发现待处理风险，建议立即优化"
				}
				return "终端集群安全受控，防护已就绪"
			}).Style(bold, s.FontSize(kit.Rem(1.3)))

			kit.Muted(func() string {
				total := len(a.devices.Get())
				return fmt.Sprintf("当前受控 %d 台终端 · 在线 %d · 告警 %d · 离线 %d（本地模拟演示集群）",
					total, a.onlineCount.Get(), a.warningCount.Get(), a.offlineCount.Get())
			}).Style(s.FontSize(kit.Rem(0.88)))

			ui.Show(a.scanning.Get, func() {
				ui.Column().BaseStyle(colBase, s.Gap(6)).Style(fillW, s.MaxWidth(460)).Children(func() {
					feedback.ProgressBar("安全体检进度", a.scanProgress.Get)
					kit.Muted(a.scanStage.Get).Style(s.FontSize(kit.Rem(0.8)))
				})
			})

			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
				button.Solid(func() string {
					if a.scanning.Get() {
						return "停止体检"
					}
					return "一键体检"
				}, a.StartScan)
				ui.Show(func() bool { return !a.scanning.Get() && a.issueCount.Get() > 0 }, func() {
					button.Soft("一键修复全部", a.FixAllChecks)
				})
				button.Outline("查看设备终端", func() {
					a.activePage.Set(PageDevices)
				})
			})
		})
	})
}

func (a *App) overviewKPIs() {
	ui.Box().BaseStyle(rowBase, s.Gap(14)).Style(fillW).Children(func() {
		kpiCard("monitor", "在线终端", func() string {
			return fmt.Sprintf("%d/%d", a.onlineCount.Get(), len(a.devices.Get()))
		}, func() string {
			return fmt.Sprintf("%d 台离线等待心跳", a.offlineCount.Get())
		}, s.Palette.Success)

		kpiCard("shield-alert", "风险告警", func() string {
			return fmt.Sprintf("%d", a.warningCount.Get())
		}, func() string {
			if n := a.issueCount.Get(); n > 0 {
				return fmt.Sprintf("%d 项体检项待处理", n)
			}
			return "所有基线均已达标"
		}, s.Palette.Warning)

		kpiCard("package", "待装补丁", func() string {
			return fmt.Sprintf("%d", a.pendingPatches.Get())
		}, func() string {
			if a.pendingPatches.Get() > 0 {
				return "建议维护窗口集中推送"
			}
			return "终端补丁已是最新"
		}, s.Palette.Accent)

		kpiCard("sliders-horizontal", "策略启用", func() string {
			return fmt.Sprintf("%d/%d", a.enabledPolicies.Get(), len(a.policies.Get()))
		}, func() string {
			if a.policiesDirty.Get() {
				return "有未下发的策略变更"
			}
			return "已与全网终端基线同步"
		}, s.Palette.Accent)
	})
}

func (a *App) overviewChecksCard() {
	kit.Card().Style(fillW).Children(func() {
		kit.CardHead("shield-check", "安全体检项", func() {
			kit.Chip(func() string {
				if n := a.issueCount.Get(); n > 0 {
					return fmt.Sprintf("%d 项待修复", n)
				}
				return "全部通过"
			}, func() s.Color {
				if a.issueCount.Get() > 0 {
					return s.Palette.Warning
				}
				return s.Palette.Success
			})
		})
		ui.Column().BaseStyle(colBase, s.Padding(8)).Style(fillW).Children(func() {
			arrive := kit.Stagger()
			ui.For(a.checks.Get, func(c CheckItem) string { return c.ID }, func(c CheckItem) {
				row := ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(12)).Style(
					fillW,
					s.Radius(kit.Radius(1)),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				)
				arrive(row).Children(func() {
					iconTile(c.Icon, checkStatusColor(c.Status))
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text(c.Title).Style(bold, s.FontSize(kit.Rem(0.92)), single)
						kit.Muted(c.Detail).Style(s.FontSize(kit.Rem(0.8)), single)
					})
					kit.Chip(checkStatusLabel(c.Status), checkStatusColor(c.Status))
					if c.Status == CheckIssue {
						id := c.ID
						button.Soft(c.FixLabel, func() { a.FixCheck(id) })
					}
				})
			})
		})
	})
}

func (a *App) overviewDeviceShare() {
	shares := func() []dashboard.DeviceShare {
		all := a.devices.Get()
		if len(all) == 0 {
			return []dashboard.DeviceShare{{ID: "none", Kind: "暂无", Icon: "monitor", Share: 0}}
		}
		counts := map[string]int{}
		for _, d := range all {
			counts[d.Kind]++
		}
		total := float64(len(all))
		defs := []struct {
			id, label, icon string
		}{
			{"desktop", "桌面终端", "monitor"},
			{"laptop", "便携笔电", "laptop"},
			{"server", "机房服务器", "server"},
			{"tablet", "交互大屏/平板", "tablet"},
		}
		var out []dashboard.DeviceShare
		for _, d := range defs {
			if n := counts[d.id]; n > 0 {
				out = append(out, dashboard.DeviceShare{
					ID:    d.id,
					Kind:  d.label,
					Icon:  d.icon,
					Share: float64(n) / total,
				})
			}
		}
		return out
	}
	dashboard.Devices(shares, dashboard.DevicesOptions{Title: "终端类型分布"})
}

func (a *App) overviewRecentLogs() {
	kit.Card().Style(fillW).Children(func() {
		kit.CardHead("activity", "最近动态", func() {
			button.Ghost("查看全部", func() { a.activePage.Set(PageLogs) })
		})
		ui.Column().BaseStyle(colBase, s.Gap(2), s.Padding(8)).Style(fillW).Children(func() {
			ui.For(func() []LogEntry {
				all := a.logs.Get()
				if len(all) > 4 {
					return slices.Clone(all[:4])
				}
				return all
			}, func(l LogEntry) string { return l.ID }, func(l LogEntry) {
				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(8, 10)).Style(
					fillW,
					s.Radius(kit.Radius(1)),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				).Children(func() {
					ui.Box().BaseStyle(dotBase).Style(s.Radius(999), s.Background(logLevelColor(l.Level)))
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text(l.Message).Style(s.FontSize(kit.Rem(0.84)), single)
						kit.Muted(l.Target+" · "+l.Time).Style(s.FontSize(kit.Rem(0.75)), single)
					})
					ui.Icon(icon.Must("chevron-right")).Style(iconXs, s.TextColor(s.Palette.TextMuted))
				})
			})
		})
	})
}
