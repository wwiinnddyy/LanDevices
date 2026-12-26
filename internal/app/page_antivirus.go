package app

import (
	"fmt"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/overlay"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/av"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
)

func (a *App) antivirusPage() {
	overlay.DangerDialog(
		"彻底删除隔离文件",
		func() string {
			name := a.avDelTargetName.Get()
			if name == "" {
				name = "所选隔离文件"
			}
			return fmt.Sprintf("确定要彻底删除「%s」吗？删除后无法再还原。", name)
		},
		a.avDelConfirmOpen,
		overlay.DangerDialogOptions{
			Cancel:  "取消",
			Confirm: "彻底删除",
			OnAction: func(_ string) {
				a.ConfirmDeleteQuarantine()
			},
		},
	)

	ui.Column().BaseStyle(colBase, s.Gap(22), s.Padding(14, 0, 8, 0)).Style(fillW).Children(func() {
		a.avHero()
		a.avSummaryCards()
		a.avWorkspaceCard()
	})
}

func (a *App) avHero() {
	ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(26), s.Padding(10, 8)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(colBase, s.Align(s.Center), s.Justify(s.Center), s.Size(96, 96), noShrink).Children(func() {
			ui.DynamicOn(func() string {
				st := a.avStatus.Get()
				return fmt.Sprintf("%s|%v|%v", a.avPhase.Get(), st.Enabled, st.Available)
			}, func(_ string) {
				switch a.avPhase.Peek() {
				case "scanning":
					ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(8)).Children(func() {
						feedback.OrbitLoader("正在查杀").Style(s.Size(36, 36))
						kit.Muted("扫描中").Style(s.FontSize(kit.Rem(0.74)))
					})
				case "clean":
					ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(80, 80)).Style(
						s.Radius(999),
						s.Background(s.Palette.Success.Alpha(0.12)),
						s.TextColor(s.Palette.Success),
					).Children(func() {
						ui.Icon(icon.Must("shield-check")).Style(s.Size(36, 36))
					})
				case "threat":
					ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(80, 80)).Style(
						s.Radius(999),
						s.Background(s.Palette.Danger.Alpha(0.12)),
						s.TextColor(s.Palette.Danger),
					).Children(func() {
						ui.Icon(icon.Must("triangle-alert")).Style(s.Size(36, 36))
					})
				case "error":
					ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(80, 80)).Style(
						s.Radius(999),
						s.Background(s.Palette.Warning.Alpha(0.14)),
						s.TextColor(s.Palette.Warning),
					).Children(func() {
						ui.Icon(icon.Must("shield-alert")).Style(s.Size(36, 36))
					})
				default:
					tone := s.Palette.Accent
					if !a.avStatus.Peek().Enabled && a.avStatus.Peek().Available {
						tone = s.Palette.Warning
					}
					ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(80, 80)).Style(
						s.Radius(999),
						s.Background(tone.Alpha(0.12)),
						s.BorderWidth(1),
						s.BorderColor(tone.Alpha(0.28)),
						s.TextColor(tone),
					).Children(func() {
						ui.Icon(icon.Must("scan-search")).Style(s.Size(34, 34))
					})
				}
			})
		})

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Text(func() string {
					switch a.avPhase.Get() {
					case "scanning":
						return "正在执行病毒查杀…"
					case "clean":
						return "扫描完成，未发现威胁"
					case "threat":
						return "发现潜在威胁，请尽快处理"
					case "error":
						return "查杀未能完成"
					default:
						return "病毒查杀"
					}
				}).Style(bold, s.FontSize(kit.Rem(1.55)))

				ui.DynamicOn(func() string {
					st := a.avStatus.Get()
					if st.Enabled && st.RealTime {
						return "active"
					}
					if st.Enabled {
						return "on"
					}
					if st.Available {
						return "disabled"
					}
					return "missing"
				}, func(state string) {
					switch state {
					case "active":
						kit.Chip("实时防护运行中", s.Palette.Success)
					case "on":
						kit.Chip("引擎已就绪", s.Palette.Success)
					case "disabled":
						kit.Chip("引擎未启用", s.Palette.Warning)
					default:
						kit.Chip("待接入引擎", s.Palette.TextMuted)
					}
				})
				if opts := av.AvailableEngines(); len(opts) > 1 {
					labels := make([]string, len(opts))
					for i, o := range opts {
						labels[i] = o.Label
					}
					seg := choice.Segments("切换杀毒引擎", labels, a.avEngineLabel)
					seg.OnChange(func() { a.SwitchAVEngine(a.avEngineLabel.Peek()) })
				}
			})

			kit.Muted(func() string {
				if a.avPhase.Get() == "scanning" {
					return a.avStage.Get()
				}
				return a.avStatus.Get().Detail
			}).Style(s.FontSize(kit.Rem(0.88)))

			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
				button.Solid(func() string {
					if a.avPhase.Get() == "scanning" {
						return "停止查杀"
					}
					return "快速扫描"
				}, func() { a.StartAVScan(av.ScanQuick, "") })
				button.Outline("全盘扫描", func() { a.StartAVScan(av.ScanFull, "") })
				button.Outline(func() string {
					if a.avUpdating.Get() {
						return "更新中…"
					}
					return "更新病毒库"
				}, a.UpdateAVSignatures)
				button.RefreshButton("刷新状态", a.avRefreshing.Get, func() { a.RefreshAVStatus(true) })
			})
		})
	})
}

func (a *App) avSummaryCards() {
	arrive := kit.Stagger()
	ui.Box().BaseStyle(rowBase, s.Gap(16)).Style(fillW).Children(func() {
		arrive(kpiCard("shield", "杀毒引擎", func() string {
			return a.avStatus.Get().EngineName
		}, func() string {
			st := a.avStatus.Get()
			if st.RealTime {
				return "实时防护开启"
			}
			if st.Enabled {
				return "按需扫描已就绪"
			}
			if st.Available {
				return "已检测到组件，但未启用"
			}
			return "未检测到可用引擎"
		}, s.Palette.Accent))
		arrive(kpiCard("database", "特征库版本", func() string {
			if v := a.avStatus.Get().SignatureVersion; v != "" {
				return v
			}
			return "未获取"
		}, func() string {
			if t := a.avStatus.Get().SignatureUpdated; t != "" {
				if strings.HasPrefix(t, "内置") || strings.HasPrefix(t, "基础") {
					return t
				}
				return "更新于 " + t
			}
			return "点击「更新病毒库」同步"
		}, s.Palette.TextMuted))
		arrive(kpiCard("archive", "威胁 / 隔离", func() string {
			return fmt.Sprintf("%d / %d", len(a.avThreats.Get()), len(a.avQuarantine.Get()))
		}, func() string {
			if t := a.avLastScan.Get(); t != "" {
				return "上次扫描：" + t
			}
			return "暂无历史扫描记录"
		}, s.Palette.Success))
	})
}

func (a *App) avWorkspaceCard() {
	floatCard().Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(12, 16)).Style(
			fillW,
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			choice.Segments("查杀结果分类", []string{"扫描记录", "自定义路径", "威胁记录", "隔离区"}, a.avTab)
			ui.Box().Style(flexGrow)
			kit.Muted(func() string {
				if d := a.avLastDurMs.Get(); d > 0 && a.avPhase.Get() != "scanning" {
					return fmt.Sprintf("上次耗时 %.1fs", float64(d)/1000.0)
				}
				return a.avStatus.Get().EngineName
			}).Style(s.FontSize(kit.Rem(0.78)))
		})

		ui.Box().BaseStyle(s.Padding(20)).Style(fillW).Children(func() {
			ui.DynamicOn(func() string {
				return fmt.Sprintf("%s|%s|%d|%d|%s", a.avTab.Get(), a.avPhase.Get(), len(a.avThreats.Get()), len(a.avQuarantine.Get()), a.avStatus.Get().Detail)
			}, func(_ string) {
				switch a.avTab.Peek() {
				case "自定义路径":
					a.avCustomScanPanel()
				case "威胁记录":
					a.avThreatsPanel()
				case "隔离区":
					a.avQuarantinePanel()
				default:
					a.avRecordsPanel()
				}
			})
		})
	})
}

func (a *App) avRecordsPanel() {
	switch a.avPhase.Peek() {
	case "scanning":
		ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(12), s.Padding(16, 0)).Style(fillW).Children(func() {
			feedback.OrbitLoader("正在扫描").Style(s.Size(26, 26))
			ui.Text(func() string {
				p := a.avScanProg.Get()
				if p.ScannedFiles > 0 {
					return fmt.Sprintf("正在扫描第 %d 个文件（%.1f MB）", p.ScannedFiles, float64(p.BytesScanned)/(1024*1024))
				}
				return "正在初始化本地安全扫描…"
			}).Style(bold, s.FontSize(kit.Rem(0.96)))
			ui.Box().Style(fillW, s.MaxWidth(520)).Children(func() {
				feedback.ProgressBar("查杀进度", a.avProgress.Get)
			})
			kit.Muted(a.avStage.Get).Style(s.FontSize(kit.Rem(0.78)), s.MaxWidth(640), s.SingleLine(true))
		})
	case "clean":
		body := a.avLastOutput.Peek()
		if body == "" {
			body = "本轮真实扫描已顺利完成，未检测到恶意软件或威胁项。"
		}
		feedback.SuccessState("本轮扫描未发现威胁", body, "再次快速扫描", func() {
			a.StartAVScan(av.ScanQuick, "")
		})
	case "threat":
		feedback.Alert(feedback.ToneDanger, "扫描发现潜在威胁", a.avLastOutput.Get)
		ui.Box().BaseStyle(rowBase, s.Padding(12, 0, 0, 0)).Children(func() {
			button.Solid("查看威胁记录", func() { a.avTab.Set("威胁记录") })
		})
	case "error":
		feedback.Alert(feedback.ToneWarning, "查杀未能完成", a.avLastOutput.Get)
	default:
		st := a.avStatus.Peek()
		desc := st.Detail
		if desc == "" {
			desc = "支持快速扫描、全盘扫描、自定义目录扫描与病毒特征库更新。"
		}
		feedback.EmptyState("scan-search", "尚未执行查杀", desc, "快速扫描", func() {
			a.StartAVScan(av.ScanQuick, "")
		})
	}
}

func (a *App) avCustomScanPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(14)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(170), noShrink).Children(func() {
				ui.Text("目标文件或目录").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("调用引擎执行精准扫描").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.avCustomPath).Placeholder(`例如：C:\Users\Downloads`).Label("自定义扫描路径").Style(flexGrow)
			button.Solid("开始扫描", func() {
				a.StartAVScan(av.ScanCustom, a.avCustomPath.Peek())
			})
		})
		kit.Muted("支持扫描单个文件或整个目录，自动跳过快捷链接与超大文件。").Style(s.FontSize(kit.Rem(0.78)))
	})
}

func (a *App) avThreatsPanel() {
	items := a.avThreats.Peek()
	if len(items) == 0 {
		feedback.EmptyState("shield-check", "暂无威胁检测记录", "当前未检测到历史威胁或隔离项。", "", nil)
		return
	}
	ui.Column().BaseStyle(colBase, s.Gap(8)).Style(fillW).Children(func() {
		for _, th := range items {
			resPath := th.Resource
			thName := th.Name
			isolated := th.Status == "已隔离"
			ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 12)).Style(
				fillW,
				s.Radius(kit.Radius(0.9)),
				s.Background(s.Palette.Surface.Alpha(0.7)),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Icon(icon.Must("triangle-alert")).Style(iconSm, s.TextColor(func() s.Color {
					if isolated {
						return s.Palette.Success
					}
					return s.Palette.Danger
				}))
				ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
					ui.Text(thName).Style(bold, s.FontSize(kit.Rem(0.88)))
					if resPath != "" {
						kit.Muted(resPath).Style(s.FontSize(kit.Rem(0.76)), s.SingleLine(true))
					}
				})
				kit.Chip(th.Status, func() s.Color {
					if isolated {
						return s.Palette.Success
					}
					return s.Palette.Warning
				})
				if th.Time != "" {
					kit.Muted(th.Time).Style(s.FontSize(kit.Rem(0.76)), noShrink)
				}
				if resPath != "" && !isolated {
					button.Soft("隔离", func() { a.QuarantineAVThreat(resPath, thName) })
					button.Ghost("定位", func() { a.OpenLocalPath(resPath) })
				}
			})
		}
	})
}

func (a *App) avQuarantinePanel() {
	items := a.avQuarantine.Peek()
	if len(items) == 0 {
		feedback.EmptyState("archive", "隔离区为空", "检出威胁后点击「隔离」，文件会被安全转移至此。", "", nil)
		return
	}
	ui.Column().BaseStyle(colBase, s.Gap(8)).Style(fillW).Children(func() {
		for _, q := range items {
			id := q.ID
			name := q.ThreatName
			ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 12)).Style(
				fillW,
				s.Radius(kit.Radius(0.9)),
				s.Background(s.Palette.Surface.Alpha(0.7)),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Icon(icon.Must("archive")).Style(iconSm, s.TextColor(s.Palette.Accent))
				ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
					ui.Text(name).Style(bold, s.FontSize(kit.Rem(0.88)))
					kit.Muted(q.OrigPath).Style(s.FontSize(kit.Rem(0.76)), s.SingleLine(true))
				})
				kit.Muted(cleaner.FormatBytes(q.SizeBytes)).Style(s.FontSize(kit.Rem(0.76)), noShrink)
				if q.QuarantinedAt != "" {
					kit.Muted(q.QuarantinedAt).Style(s.FontSize(kit.Rem(0.74)), noShrink)
				}
				button.Outline("还原", func() { a.RestoreAVQuarantine(id) })
				button.Ghost("删除", func() { a.RequestDeleteQuarantine(id, name) })
			})
		}
	})
}
