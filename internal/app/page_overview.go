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
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
)

func (a *App) overviewPage() {
	ui.Column().BaseStyle(colBase, s.Gap(12)).Style(fillW).Children(func() {
		a.overviewHero()
		a.overviewKPIs()
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(14)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(12)).Style(s.Grow(3), s.MinWidth(0)).Children(func() {
				a.overviewChecksCard()
			})
			ui.Column().BaseStyle(colBase, s.Gap(12)).Style(s.Grow(2), s.MinWidth(320)).Children(func() {
				a.overviewLocalCard()
				a.overviewRecentLogs()
			})
		})
	})
}

func (a *App) overviewHero() {
	// Open hero sitting directly over the architectural backdrop (no redundant outer box).
	ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(24), s.Padding(8, 6, 12, 6)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(s.Width(272)).Style(noShrink).Children(func() {
			dashboard.HealthRing(func() float64 { return float64(a.healthScore.Get()) }, dashboard.HealthRingOptions{
				Label: "本机健康评分",
				Good:  "状态良好",
				Fair:  "建议优化",
				Poor:  "存在风险",
				Note: func() string {
					if a.scanning.Get() {
						return a.scanStage.Get()
					}
					if n := a.issueCount.Get(); n > 0 {
						return fmt.Sprintf("发现 %d 项可优化项目", n)
					}
					return "上次体检：" + a.lastScan.Get()
				},
			})
		})

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Text(func() string {
					if a.scanning.Get() {
						return "正在体检本机安全与空间…"
					}
					if a.issueCount.Get() > 0 {
						return "建议清理垃圾并检查待处理项"
					}
					return "当前设备状态良好，防护已就绪"
				}).Style(bold, s.FontSize(kit.Rem(1.3)))
				ui.Show(a.scanning.Get, func() {
					feedback.OrbitLoader("正在体检").Style(s.Size(20, 20))
				})
			})

			kit.Muted(func() string {
				info := a.hostInfo.Get()
				return fmt.Sprintf("设备：%s · %s · %d 核心（未接入集控服务端）",
					info.Hostname, info.PlatformName, info.CPUCount)
			}).Style(s.FontSize(kit.Rem(0.88)))

			ui.Show(a.scanning.Get, func() {
				ui.Column().BaseStyle(colBase, s.Gap(6)).Style(fillW, s.MaxWidth(460)).Children(func() {
					feedback.ProgressBar("本机安全体检进度", a.scanProgress.Get)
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
				button.Soft("垃圾清理", func() {
					a.activePage.Set(PageCleaner)
				})
				button.Outline("本机信息", func() {
					a.activePage.Set(PageDevice)
				})
			})
		})
	})
}

func (a *App) overviewKPIs() {
	arrive := kit.Stagger()
	ui.Box().BaseStyle(rowBase, s.Gap(14)).Style(fillW).Children(func() {
		arrive(kpiCard("trash-2", "已发现垃圾", func() string {
			if a.cleanPhase.Get() == "idle" {
				return "待扫描"
			}
			return cleaner.FormatBytes(a.cleanTotalSize.Get())
		}, func() string {
			if freed := a.cleanLastFreed.Get(); freed > 0 {
				return "上次已释放 " + cleaner.FormatBytes(freed)
			}
			return fmt.Sprintf("当前 %d 类平台清理项", len(a.cleanItems.Get()))
		}, s.Palette.Accent))

		arrive(kpiCard("hard-drive", "系统盘占用", func() string {
			info := a.hostInfo.Get()
			if info.TotalDisk == 0 {
				return "—"
			}
			return fmt.Sprintf("%.0f%%", info.UsedDiskPct)
		}, func() string {
			info := a.hostInfo.Get()
			if info.TotalDisk == 0 {
				return "暂不可用"
			}
			return "可用 " + cleaner.FormatBytes(int64(info.FreeDisk))
		}, s.Palette.Warning))

		arrive(kpiCard("cpu", "内存占用", func() string {
			info := a.hostInfo.Get()
			if info.TotalMem == 0 {
				return "—"
			}
			if info.FreeMem == 0 {
				return cleaner.FormatBytes(int64(info.TotalMem))
			}
			return fmt.Sprintf("%.0f%%", info.UsedMemPct)
		}, func() string {
			info := a.hostInfo.Get()
			if info.TotalMem == 0 {
				return "暂不可用"
			}
			return "总计 " + cleaner.FormatBytes(int64(info.TotalMem))
		}, s.Palette.Success))

		arrive(kpiCard("sliders-horizontal", "防护开关", func() string {
			return fmt.Sprintf("%d/%d", a.enabledPolicies.Get(), len(a.policies.Get()))
		}, func() string {
			if a.policiesDirty.Get() {
				return "有未保存的本地变更"
			}
			return "本地独立模式运行中"
		}, s.Palette.Accent))
	})
}

func (a *App) overviewChecksCard() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("shield-check", "本机体检项目", func() {
			kit.Chip(func() string {
				if n := a.issueCount.Get(); n > 0 {
					return fmt.Sprintf("%d 项建议处理", n)
				}
				return "状态良好"
			}, func() s.Color {
				if a.issueCount.Get() > 0 {
					return s.Palette.Warning
				}
				return s.Palette.Success
			})
		})
		ui.Column().BaseStyle(colBase, s.Gap(2), s.Padding(6, 8)).Style(fillW).Children(func() {
			arrive := kit.Stagger()
			ui.For(a.checks.Get, func(c CheckItem) string { return c.ID }, func(c CheckItem) {
				row := ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(8, 10)).Style(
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
					if c.Status == CheckIssue && c.Action != "" {
						act := c.Action
						button.Soft(c.FixLabel, func() { a.RunCheckAction(act) })
					}
				})
			})
		})
	})
}

func (a *App) overviewLocalCard() {
	info := a.hostInfo.Get
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("laptop", "本机实时仪表", func() {
			button.Ghost("详情", func() { a.activePage.Set(PageDevice) })
		})
		ui.Column().BaseStyle(colBase, s.Gap(12), s.Padding(14, 16)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceAround), s.Gap(8)).Style(fillW).Children(func() {
				ui.Show(func() bool { return info().TotalMem > 0 && info().FreeMem > 0 }, func() {
					ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(2)).Children(func() {
						feedback.Gauge("物理内存占用", func() float64 { return clampPct(info().UsedMemPct) }, 0, 100, feedback.GaugeOptions{Format: "%.0f%%"})
						kit.Muted("物理内存").Style(s.FontSize(kit.Rem(0.76)))
					})
				})
				ui.Show(func() bool { return info().TotalDisk > 0 }, func() {
					ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(2)).Children(func() {
						feedback.Gauge("系统盘占用", func() float64 { return clampPct(info().UsedDiskPct) }, 0, 100, feedback.GaugeOptions{Format: "%.0f%%"})
						kit.Muted("系统盘").Style(s.FontSize(kit.Rem(0.76)))
					})
				})
			})
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Padding(10, 0, 0, 0)).Children(func() {
				kit.Muted(func() string { return info().Hostname + " · " + info().LocalIP }).Style(s.FontSize(kit.Rem(0.78)), flexGrow, single)
				kit.Chip(func() string { return info().PlatformName }, s.Palette.Accent)
			})
		})
	})
}

func (a *App) overviewRecentLogs() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("activity", "最近记录", func() {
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
						kit.Muted(l.Category+" · "+l.Time).Style(s.FontSize(kit.Rem(0.75)), single)
					})
					ui.Icon(icon.Must("chevron-right")).Style(iconXs, s.TextColor(s.Palette.TextMuted))
				})
			})
		})
	})
}

func clampPct(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
