package app

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/input"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/overlay"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
	"github.com/wwiinnddyy/LanDevices/internal/sysops"
)

func (a *App) devicePage() {
	info := a.hostInfo.Get
	overlay.DangerDialog(
		"确认结束进程？",
		func() string {
			return fmt.Sprintf("即将强制结束 %s（PID %d），未保存的工作可能丢失。", a.killTargetName.Get(), a.killTargetPID.Get())
		},
		a.killConfirmOpen,
		overlay.DangerDialogOptions{
			Cancel:   "取消",
			Confirm:  "结束进程",
			OnAction: func(_ string) { a.ConfirmKillProcess() },
		},
	)

	ui.Column().BaseStyle(colBase, s.Gap(18), s.Padding(12, 0, 8, 0)).Style(fillW).Children(func() {
		// Clean open header
		ui.Box().BaseStyle(rowBase, s.Gap(16), s.Padding(6, 6, 4, 6)).Style(fillW).Children(func() {
			iconTile("activity", s.Palette.Accent)
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
					ui.Text("性能看板").Style(bold, s.FontSize(kit.Rem(1.38)), single)
					ui.DynamicOn(a.perfRunning.Get, func(on bool) {
						if on {
							kit.Chip("实时采样中", s.Palette.Success)
						} else {
							kit.Chip("已暂停", s.Palette.TextMuted)
						}
					})
				})
				kit.Muted(func() string {
					d := info()
					return fmt.Sprintf("%s · %s · %d 核 · 运行 %s", d.Hostname, d.PlatformName, d.CPUCount, sysinfo.FormatUptime(d.Uptime))
				}).Style(s.FontSize(kit.Rem(0.84)))
			})
			seg := choice.Segments("设备运维视图", []string{"实时监控", "启动项管理", "已安装软件"}, a.devTab)
			seg.OnChange(func() { a.EnsureDevTabData(a.devTab.Peek()) })
			button.RefreshButton("刷新", a.refreshingInfo.Get, func() {
				switch a.devTab.Peek() {
				case "启动项管理":
					a.RefreshStartupItems()
				case "已安装软件":
					a.RefreshSoftware()
				default:
					a.RefreshHostInfo()
				}
			})
		})

		ui.DynamicOn(a.devTab.Get, func(tab string) {
			switch tab {
			case "启动项管理":
				a.deviceStartupPanel()
			case "已安装软件":
				a.deviceSoftwarePanel()
			default:
				a.deviceMonitorPanel()
			}
		})
	})
}

func (a *App) deviceMonitorPanel() {
	info := a.hostInfo.Get
	ui.Column().BaseStyle(colBase, s.Gap(18)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.End), s.Gap(10)).Style(fillW).Children(func() {
			button.Outline(func() string {
				if a.perfRunning.Get() {
					return "暂停采样"
				}
				return "继续采样"
			}, a.TogglePerfSampling)
			button.Solid("垃圾清理", func() { a.activePage.Set(PageCleaner) })
		})

		// 3 live KPI cards
		arrive := kit.Stagger()
		ui.Box().BaseStyle(rowBase, s.Gap(16)).Style(fillW).Children(func() {
			arrive(kpiCard("cpu", "CPU 占用", func() string {
				return fmt.Sprintf("%.1f%%", clampPct(info().UsedCPUPct))
			}, func() string {
				return fmt.Sprintf("%d 逻辑核心 · 峰值 %.0f%%", info().CPUCount, seriesMax(a.cpuHistory.Get()))
			}, s.Palette.Accent))
			arrive(kpiCard("layers", "内存占用", func() string {
				return fmt.Sprintf("%.1f%%", clampPct(info().UsedMemPct))
			}, func() string {
				d := info()
				if d.TotalMem == 0 {
					return "暂不可用"
				}
				used := float64(d.TotalMem-d.FreeMem) / (1024 * 1024 * 1024)
				tot := float64(d.TotalMem) / (1024 * 1024 * 1024)
				return fmt.Sprintf("%.1f / %.1f GB", used, tot)
			}, s.Palette.Success))
			arrive(kpiCard("hard-drive", "系统盘占用", func() string {
				return fmt.Sprintf("%.1f%%", clampPct(info().UsedDiskPct))
			}, func() string {
				d := info()
				return fmt.Sprintf("%s · 可用 %s", d.DiskPath, cleaner.FormatBytes(int64(d.FreeDisk)))
			}, s.Palette.Warning))
		})

		// 2 real-time smooth area trend charts
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Gap(16)).Style(fillW).Children(func() {
			a.perfChartCard("CPU 使用率趋势", a.cpuHistory, s.Palette.Accent)
			a.perfChartCard("内存使用率趋势", a.memHistory, s.Palette.Success)
		})

		// Live network & disk throughput strip
		ui.Box().BaseStyle(rowBase, s.Gap(16)).Style(fillW).Children(func() {
			a.perfRateCard("wifi", "网络下行", func() string {
				return formatRateBps(info().NetDownBps)
			}, "实时接收速率", s.Palette.Accent)
			a.perfRateCard("upload", "网络上行", func() string {
				return formatRateBps(info().NetUpBps)
			}, "实时发送速率", s.Palette.Success)
			a.perfRateCard("hard-drive", "磁盘读取", func() string {
				d := info()
				if !d.DiskIOAvailable {
					return "暂不可用"
				}
				return formatRateBps(d.DiskReadBps)
			}, "系统盘读速率", s.Palette.Accent)
			a.perfRateCard("save", "磁盘写入", func() string {
				d := info()
				if !d.DiskIOAvailable {
					return "暂不可用"
				}
				return formatRateBps(d.DiskWriteBps)
			}, "系统盘写速率", s.Palette.Warning)
		})

		// Top processes card
		a.perfProcessCard()

		// Hardware & Storage + Enrollment summary row
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16)).Style(fillW).Children(func() {
			floatCard().Style(s.Grow(3), s.MinWidth(0)).Children(func() {
				kit.CardHead("laptop", "设备概览", func() {
					button.CopyButton("复制 IP", func() string { return info().LocalIP }, button.CopyButtonOptions{
						OnCopy: func() { a.showNotice(LogInfo, "已复制本机 IP 地址") },
					})
				})
				ui.Box().BaseStyle(s.Padding(14, 16)).Style(fillW).Children(func() {
					display.DescriptionList(func() []display.KeyValuePair {
						d := info()
						return []display.KeyValuePair{
							{ID: "host", Key: "主机名", Value: d.Hostname},
							{ID: "os", Key: "系统", Value: d.PlatformName},
							{ID: "ip", Key: "本机 IP", Value: d.LocalIP},
							{ID: "uptime", Key: "运行时长", Value: sysinfo.FormatUptime(d.Uptime)},
						}
					})
				})
			})

			ui.Column().BaseStyle(colBase, s.Gap(16)).Style(s.Grow(2), s.MinWidth(300)).Children(func() {
				floatCard().Style(fillW).Children(func() {
					kit.CardHead("hard-drive", "系统盘空间", nil)
					ui.Box().BaseStyle(s.Padding(16)).Style(fillW).Children(func() {
						ui.Show(func() bool { return info().TotalDisk > 0 }, func() {
							totalGB := float64(a.hostInfo.Peek().TotalDisk) / (1024 * 1024 * 1024)
							if totalGB < 1 {
								totalGB = 1
							}
							feedback.StorageBar("系统盘空间分布", func() []feedback.StoragePart {
								d := info()
								used := float64(d.TotalDisk-d.FreeDisk) / (1024 * 1024 * 1024)
								free := float64(d.FreeDisk) / (1024 * 1024 * 1024)
								return []feedback.StoragePart{
									{ID: "used", Name: "已用", Size: used, Color: s.Palette.Accent},
									{ID: "free", Name: "可用", Size: free, Color: s.Palette.BorderStrong},
								}
							}, totalGB*1.001, feedback.StorageBarOptions{Format: "%.1f GB"})
						})
					})
				})

				floatCard().Style(fillW).Children(func() {
					kit.CardHead("globe", "集控服务", nil)
					ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(14, 16)).Style(fillW).Children(func() {
						kit.Muted(func() string {
							if a.agentConnected.Get() {
								return "已连接集控平台：" + a.agentServerURL.Get()
							}
							return "当前尚未接入集控平台，前往系统设置填写服务地址与接入令牌。"
						}).Style(s.FontSize(kit.Rem(0.82)))
						button.Outline("前往设置", func() { a.activePage.Set(PageSettings) }).Style(s.AlignSelf(s.Start))
					})
				})
			})
		})
	})
}

func (a *App) perfChartCard(title string, series *ui.Signal[[]float64], color s.Color) {
	floatCard().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Padding(12, 16, 4, 16)).Style(fillW).Children(func() {
			ui.Text(title).Style(bold, s.FontSize(kit.Rem(0.9)))
			kit.Muted(func() string {
				vals := series.Get()
				if len(vals) == 0 {
					return "采样中…"
				}
				return fmt.Sprintf("当前 %.1f%% · 平均 %.1f%%", vals[len(vals)-1], seriesAvg(vals))
			}).Style(s.FontSize(kit.Rem(0.76)))
		})

		ui.Box().BaseStyle(s.Padding(4, 14, 12, 14)).Style(fillW).Children(func() {
			ui.Box().Style(fillW, s.Height(128)).Children(func() {
				// Crisp Y-axis labels aligned to the 100%, 50%, 0% grid lines.
				ui.Column().BaseStyle(colBase, s.Justify(s.SpaceBetween)).Style(
					s.Position(s.Absolute),
					s.Left(0),
					s.Top(0),
					s.Bottom(6),
					s.Width(32),
				).Children(func() {
					kit.Muted("100%").Style(s.FontSize(kit.Rem(0.68)))
					kit.Muted("50%").Style(s.FontSize(kit.Rem(0.68)))
					kit.Muted("0%").Style(s.FontSize(kit.Rem(0.68)))
				})

				canvas := ui.Box().Style(filled)
				canvas.Draw(func(p *ui.Painter, r ui.Rect) {
					padL, padR, padT, padB := float32(36), float32(4), float32(8), float32(12)
					cw := r.W - padL - padR
					ch := r.H - padT - padB
					if cw <= 10 || ch <= 10 {
						return
					}
					// Subtle grid lines at 0%, 50%, 100%
					gridCol := s.Palette.Border.Alpha(0.75)
					for _, pct := range []float32{0, 0.5, 1} {
						y := r.Y + padT + ch*(1-pct)
						var line ui.Path
						line.MoveTo(r.X+padL, y)
						line.LineTo(r.X+padL+cw, y)
						p.StrokePath(&line, 1, gridCol)
					}

					vals := series.Peek()
					if len(vals) < 2 {
						return
					}
					const maxPts = 60
					stepX := cw / float32(maxPts-1)
					offset := maxPts - len(vals)
					if offset < 0 {
						vals = vals[len(vals)-maxPts:]
						offset = 0
					}

					var strokePath, fillPath ui.Path
					for i, v := range vals {
						x := r.X + padL + float32(offset+i)*stepX
						y := r.Y + padT + ch*(1-float32(math.Max(0, math.Min(100, v))/100.0))
						if i == 0 {
							strokePath.MoveTo(x, y)
							fillPath.MoveTo(x, r.Y+padT+ch)
							fillPath.LineTo(x, y)
						} else {
							strokePath.LineTo(x, y)
							fillPath.LineTo(x, y)
						}
						if i == len(vals)-1 {
							fillPath.LineTo(x, r.Y+padT+ch)
							fillPath.Close()
						}
					}
					p.FillPath(&fillPath, color.Alpha(0.16))
					p.StrokePath(&strokePath, 2.2, color)
				})
				ui.Effect(func() {
					series.Get()
					canvas.Repaint()
				})
			})
		})
	})
}

func (a *App) perfRateCard(iconName, label string, valFn func() string, sub string, tone s.Color) {
	floatCard().BaseStyle(rowBase, s.Gap(12), s.Padding(12, 16)).Style(flexGrow, s.MinWidth(0)).Children(func() {
		iconTile(iconName, tone)
		ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
			kit.Muted(label).Style(s.FontSize(kit.Rem(0.76)), single)
			kit.Numeric(valFn).Style(bold, s.FontSize(kit.Rem(1.06)), single)
			kit.Muted(sub).Style(s.FontSize(kit.Rem(0.7)), single)
		})
	})
}

func (a *App) perfProcessCard() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("activity", "进程占用排行", func() {
			choice.Segments("排行方式", []string{"按内存", "按 CPU"}, a.perfProcSort)
		})
		ui.DynamicOn(func() string {
			procs := a.hostInfo.Get().TopProcesses
			if len(procs) == 0 {
				return "empty"
			}
			first := procs[0]
			return fmt.Sprintf("%s|%d|%d|%.1f", a.perfProcSort.Get(), len(procs), first.PID, first.CPUPct)
		}, func(_ string) {
			raw := a.hostInfo.Peek().TopProcesses
			if len(raw) == 0 {
				ui.Box().BaseStyle(s.Padding(16)).Children(func() {
					kit.Muted("正在采样进程占用数据…").Style(s.FontSize(kit.Rem(0.82)))
				})
				return
			}
			procs := slices.Clone(raw)
			byCPU := a.perfProcSort.Peek() == "按 CPU"
			if byCPU {
				sort.Slice(procs, func(i, j int) bool {
					if procs[i].CPUPct != procs[j].CPUPct {
						return procs[i].CPUPct > procs[j].CPUPct
					}
					return procs[i].MemBytes > procs[j].MemBytes
				})
			} else {
				sort.Slice(procs, func(i, j int) bool { return procs[i].MemBytes > procs[j].MemBytes })
			}
			if len(procs) > 6 {
				procs = procs[:6]
			}
			totalMem := a.hostInfo.Peek().TotalMem
			ui.Column().BaseStyle(colBase, s.Gap(6), s.Padding(12, 16, 14, 16)).Style(fillW).Children(func() {
				for _, p := range procs {
					share := 0.0
					if byCPU {
						share = math.Min(1, p.CPUPct/100.0)
					} else if totalMem > 0 {
						share = math.Min(1, float64(p.MemBytes)/float64(totalMem))
					}
					ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(6, 8)).Style(
						fillW,
						s.Radius(kit.Radius(0.8)),
						s.Background(s.Palette.Surface.Alpha(0.55)),
					).Children(func() {
						ui.Text(p.Name).Style(bold, s.FontSize(kit.Rem(0.86)), s.Width(210), single)
						kit.Muted(fmt.Sprintf("PID %d", p.PID)).Style(s.FontSize(kit.Rem(0.74)), s.Width(76), noShrink)
						ui.Box().Style(flexGrow, s.MaxWidth(280)).Children(func() {
							v := share
							feedback.ProgressBar(p.Name, func() float64 { return v })
						})
						ui.Box().Style(flexGrow)
						kit.Numeric(fmt.Sprintf("CPU %.1f%%", p.CPUPct)).Style(s.FontSize(kit.Rem(0.8)), s.Width(86), noShrink)
						kit.Numeric(cleaner.FormatBytes(int64(p.MemBytes))).Style(bold, s.FontSize(kit.Rem(0.82)), s.Width(82), noShrink)
						if !sysops.IsProtectedProcess(int(p.PID), p.Name) {
							proc := p
							button.Ghost("结束", func() { a.RequestKillProcess(int(proc.PID), proc.Name) }).Label("结束进程 " + proc.Name)
						} else {
							kit.Muted("保护").Style(s.FontSize(kit.Rem(0.72)), s.Width(48), noShrink)
						}
					})
				}
			})
		})
	})
}

func (a *App) deviceStartupPanel() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("zap", "开机启动项管理", func() {
			ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
				input.SearchInput(a.startupQuery, input.SearchInputOptions{Placeholder: "搜索名称或命令…"})
			})
			kit.Muted(func() string {
				return fmt.Sprintf("共 %d 项", len(a.startupItems.Get()))
			}).Style(s.FontSize(kit.Rem(0.78)), noShrink)
		})
		ui.DynamicOn(func() string {
			items := a.startupItems.Get()
			return fmt.Sprintf("%s|%d|%v", a.startupQuery.Get(), len(items), items)
		}, func(_ string) {
			q := strings.ToLower(strings.TrimSpace(a.startupQuery.Peek()))
			var shown []sysops.StartupItem
			for _, it := range a.startupItems.Peek() {
				if q != "" && !strings.Contains(strings.ToLower(it.Name), q) && !strings.Contains(strings.ToLower(it.Command), q) {
					continue
				}
				shown = append(shown, it)
			}
			if len(shown) == 0 {
				ui.Box().BaseStyle(s.Padding(20)).Style(fillW).Children(func() {
					kit.Muted("暂未发现匹配的开机启动项。").Style(s.FontSize(kit.Rem(0.84)))
				})
				return
			}
			ui.Column().BaseStyle(colBase, s.Gap(8), s.Padding(12, 16, 16, 16)).Style(fillW).Children(func() {
				for _, it := range shown {
					item := it
					on := ui.NewSignal(item.Enabled)
					ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 12)).Style(
						fillW,
						s.Radius(kit.Radius(0.9)),
						s.Background(s.Palette.Surface.Alpha(0.6)),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border),
					).Children(func() {
						ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow, s.MinWidth(0)).Children(func() {
							ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
								ui.Text(item.Name).Style(bold, s.FontSize(kit.Rem(0.9)), single)
								kit.Chip(item.Location, func() s.Color {
									if item.Writable {
										return s.Palette.Accent
									}
									return s.Palette.TextMuted
								}())
								if !item.Enabled {
									kit.Chip("已禁用", s.Palette.Warning)
								}
							})
							kit.Muted(item.Command).Style(s.FontSize(kit.Rem(0.74)), single)
						})
						if item.Writable {
							cleanSwitch("开关启动项 "+item.Name, on, func() {
								a.ToggleStartupItem(item, on.Peek())
							})
						} else {
							kit.Muted("全局只读").Style(s.FontSize(kit.Rem(0.76)), noShrink)
						}
					})
				}
			})
		})
	})
}

func (a *App) deviceSoftwarePanel() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("package", "已安装软件清单", func() {
			ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
				input.SearchInput(a.softwareQuery, input.SearchInputOptions{Placeholder: "搜索软件或发布者…"})
			})
			kit.Muted(func() string {
				return fmt.Sprintf("共 %d 款", len(a.softwareItems.Get()))
			}).Style(s.FontSize(kit.Rem(0.78)), noShrink)
			button.Outline("导出清单", a.ExportSoftware)
		})
		ui.DynamicOn(func() string {
			items := a.softwareItems.Get()
			return fmt.Sprintf("%s|%d", a.softwareQuery.Get(), len(items))
		}, func(_ string) {
			q := strings.ToLower(strings.TrimSpace(a.softwareQuery.Peek()))
			var shown []sysops.SoftwareItem
			for _, it := range a.softwareItems.Peek() {
				if q != "" && !strings.Contains(strings.ToLower(it.Name), q) && !strings.Contains(strings.ToLower(it.Publisher), q) {
					continue
				}
				shown = append(shown, it)
			}
			if len(shown) == 0 {
				ui.Box().BaseStyle(s.Padding(20)).Style(fillW).Children(func() {
					kit.Muted("暂未发现匹配的已安装软件。").Style(s.FontSize(kit.Rem(0.84)))
				})
				return
			}
			if len(shown) > 120 {
				shown = shown[:120]
			}
			ui.Column().BaseStyle(colBase, s.Gap(6), s.Padding(12, 16, 16, 16)).Style(fillW).Children(func() {
				for _, it := range shown {
					ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(8, 12)).Style(
						fillW,
						s.Radius(kit.Radius(0.8)),
						s.Background(s.Palette.Surface.Alpha(0.55)),
					).Children(func() {
						ui.Text(it.Name).Style(bold, s.FontSize(kit.Rem(0.86)), s.Grow(3), s.MinWidth(0), single)
						kit.Muted(it.Version).Style(s.FontSize(kit.Rem(0.78)), s.Width(130), noShrink, single)
						kit.Muted(it.Publisher).Style(s.FontSize(kit.Rem(0.78)), s.Grow(2), s.MinWidth(0), single)
						kit.Muted(it.InstallDate).Style(s.FontSize(kit.Rem(0.74)), s.Width(90), noShrink, single)
					})
				}
			})
		})
	})
}

func seriesMax(vals []float64) float64 {
	var m float64
	for _, v := range vals {
		if v > m {
			m = v
		}
	}
	return m
}

func seriesAvg(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}
