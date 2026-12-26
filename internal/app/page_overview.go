package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
)

func (a *App) overviewPage() {
	ui.Column().BaseStyle(colBase, s.Gap(24), s.Padding(18, 0, 8, 0)).Style(fillW).Children(func() {
		a.overviewHero()
		a.overviewSummaryCards()
		a.overviewChecksCard()
	})
}

func (a *App) overviewHero() {
	// Minimal open hero matching the geometric backdrop mockup (no outer box, no nested ring card).
	ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(28), s.Padding(12, 8)).Style(fillW).Children(func() {
		a.cleanScoreRing()

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
				ui.Text(func() string {
					if a.scanning.Get() {
						return "正在体检本机状态…"
					}
					if a.issueCount.Get() > 0 {
						return "本机防护已就绪，建议清理缓存"
					}
					return "本机状态良好，暂无待处理项"
				}).Style(bold, s.FontSize(kit.Rem(1.65)))
				ui.Show(a.scanning.Get, func() {
					feedback.OrbitLoader("正在体检").Style(s.Size(20, 20))
				})
			})

			kit.Muted(func() string {
				info := a.hostInfo.Get()
				if a.scanning.Get() {
					return a.scanStage.Get()
				}
				return fmt.Sprintf("%s · %s · %d 核心 · 本地独立模式", info.Hostname, info.PlatformName, info.CPUCount)
			}).Style(s.FontSize(kit.Rem(0.92)))

			ui.Show(a.scanning.Get, func() {
				ui.Box().Style(fillW, s.MaxWidth(420)).Children(func() {
					feedback.ProgressBar("本机体检进度", a.scanProgress.Get)
				})
			})

			ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(6, 0, 0, 0)).Children(func() {
				button.Solid(func() string {
					if a.scanning.Get() {
						return "停止体检"
					}
					return "一键体检"
				}, a.StartScan)
				button.Ghost("垃圾清理", func() {
					a.activePage.Set(PageCleaner)
				})
			})
		})
	})
}

func (a *App) cleanScoreRing() {
	fill := ui.AnimateTo(func() float32 { return float32(a.healthScore.Get()) / 100 }, ui.Smooth)
	ring := ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(116, 116), noShrink).
		Role(ui.RoleMeter).Label("本机健康评分").Range(0, 100, func() float64 { return float64(a.healthScore.Get()) })
	ring.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		rad := min(r.W, r.H)/2 - 8
		var track ui.Path
		track.Circle(cx, cy, rad)
		p.StrokePath(&track, 10, s.Palette.Accent.Alpha(0.18))
		if k := fill.Peek(); k > 0 {
			ink := s.Palette.Accent
			if a.healthScore.Peek() >= 80 && a.issueCount.Peek() == 0 {
				ink = s.Palette.Success
			} else if a.healthScore.Peek() < 60 {
				ink = s.Palette.Warning
			}
			var arc ui.Path
			arc.Circle(cx, cy, rad)
			p.Transform(rotAround(cx, cy, -90), func() {
				p.StrokePath(arc.Trim(0, k), 10, ink)
			})
		}
	})
	ui.Effect(func() {
		fill.Get()
		a.healthScore.Get()
		ring.Repaint()
	})
	ring.Children(func() {
		ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(0)).Children(func() {
			kit.Numeric(func() string { return fmt.Sprintf("%d", a.healthScore.Get()) }).Style(bold, s.FontSize(kit.Rem(2.0)))
			kit.Muted("健康分").Style(s.FontSize(kit.Rem(0.72)))
		})
	})
}

func (a *App) overviewSummaryCards() {
	arrive := kit.Stagger()
	ui.Box().BaseStyle(rowBase, s.Gap(16)).Style(fillW).Children(func() {
		arrive(kpiCard("trash-2", "可清理垃圾", func() string {
			if a.cleanPhase.Get() == "idle" {
				return "待扫描"
			}
			return cleaner.FormatBytes(a.cleanTotalSize.Get())
		}, func() string {
			if freed := a.cleanLastFreed.Get(); freed > 0 {
				return "已释放 " + cleaner.FormatBytes(freed)
			}
			return fmt.Sprintf("%d 类平台清理项", len(a.cleanItems.Get()))
		}, s.Palette.Accent).OnClick(func() {
			a.activePage.Set(PageCleaner)
		}))

		arrive(kpiCard("cpu", "系统资源", func() string {
			info := a.hostInfo.Get()
			if info.TotalDisk == 0 {
				return "—"
			}
			return fmt.Sprintf("磁盘 %.0f%%", info.UsedDiskPct)
		}, func() string {
			info := a.hostInfo.Get()
			if info.TotalMem > 0 && info.FreeMem > 0 {
				return fmt.Sprintf("内存已用 %.0f%% · 可用 %s", info.UsedMemPct, cleaner.FormatBytes(int64(info.FreeDisk)))
			}
			return fmt.Sprintf("可用 %s", cleaner.FormatBytes(int64(info.FreeDisk)))
		}, s.Palette.Accent).OnClick(func() {
			a.activePage.Set(PageDevice)
		}))

		arrive(kpiCard("scan-search", "病毒查杀", func() string {
			switch a.avPhase.Get() {
			case "scanning":
				return "扫描中"
			case "clean":
				return "未发现威胁"
			case "threat":
				return "发现威胁"
			default:
				if st := a.avStatus.Get(); st.Available && !st.Enabled {
					return "未启用"
				}
				return "待查杀"
			}
		}, func() string {
			st := a.avStatus.Get()
			if st.RealTime {
				return st.EngineName + " · 实时防护"
			}
			return st.EngineName
		}, s.Palette.Success).OnClick(func() {
			a.activePage.Set(PageAntivirus)
			a.EnsureAVStatus()
		}))
	})
}

func (a *App) overviewChecksCard() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("shield-check", "体检清单", func() {
			kit.Chip(func() string {
				if n := a.issueCount.Get(); n > 0 {
					return fmt.Sprintf("%d 项待处理", n)
				}
				return "全部正常"
			}, func() s.Color {
				if a.issueCount.Get() > 0 {
					return s.Palette.Warning
				}
				return s.Palette.Success
			})
		})
		ui.Column().BaseStyle(colBase, s.Gap(2), s.Padding(8)).Style(fillW).Children(func() {
			arrive := kit.Stagger()
			ui.For(a.checks.Get, func(c CheckItem) string { return c.ID }, func(c CheckItem) {
				row := ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(11, 14)).Style(
					fillW,
					s.Radius(kit.Radius(1)),
					s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.7))),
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
