package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/overlay"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
)

func (a *App) cleanerPage() {
	// Safety confirmation dialog when caution categories (recycle bin, browser/dev cache) are selected.
	overlay.DangerDialog(
		"确认清理谨慎项",
		func() string {
			return fmt.Sprintf("已勾选 %d 类项目（含浏览器缓存、开发缓存或回收站），共 %d 个文件 / %s。删除后部分操作不可撤销。",
				a.cleanSelCount.Get(), a.cleanSelFiles.Get(), cleaner.FormatBytes(a.cleanSelSize.Get()))
		},
		a.cleanConfirmOpen,
		overlay.DangerDialogOptions{
			Cancel:  "取消",
			Confirm: "确认清理",
			OnAction: func(_ string) {
				a.StartJunkClean()
			},
		},
	)

	ui.Column().BaseStyle(colBase, s.Gap(18), s.Padding(10, 0, 8, 0)).Style(fillW).Children(func() {
		a.cleanerHero()
		a.cleanerToolbar()
		a.cleanerList()
	})
}

func (a *App) cleanerHero() {
	// Open hero sitting directly on the architectural canvas like modern security cleaners.
	ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(26), s.Padding(10, 8, 10, 8)).Style(fillW).Children(func() {
		// Left visual centerpiece driven by current cleaner phase.
		ui.Box().BaseStyle(colBase, s.Align(s.Center), s.Justify(s.Center), s.Size(104, 104), noShrink).Children(func() {
			ui.DynamicOn(a.cleanPhase.Get, func(phase string) {
				switch phase {
				case "scanning", "cleaning":
					ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(6)).Children(func() {
						feedback.ProgressRing("垃圾处理进度", a.cleanProgress.Get, feedback.ProgressRingOptions{Format: "%.0f%%"}).Style(s.Size(76, 76))
						ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
							feedback.OrbitLoader("正在处理").Style(s.Size(14, 14))
							kit.Muted("处理中").Style(s.FontSize(kit.Rem(0.74)))
						})
					})
				case "done":
					ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(74, 74)).Style(
							s.Radius(999),
							s.Background(s.Palette.Success.Alpha(0.12)),
							s.TextColor(s.Palette.Success),
						).Children(func() {
							ui.Icon(icon.Must("circle-check")).Style(s.Size(34, 34))
						})
						kit.Muted("已完成").Style(s.FontSize(kit.Rem(0.74)))
					})
				case "scanned":
					ratio := func() float64 {
						total := a.cleanTotalSize.Get()
						if total <= 0 {
							return 0
						}
						r := float64(a.cleanSelSize.Get()) / float64(total)
						if r < 0 {
							return 0
						}
						if r > 1 {
							return 1
						}
						return r
					}
					ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(6)).Children(func() {
						feedback.ProgressRing("选中占比", ratio, feedback.ProgressRingOptions{Format: "%.0f%%"}).Style(s.Size(76, 76))
						kit.Muted("已选占比").Style(s.FontSize(kit.Rem(0.74)))
					})
				default:
					ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(80, 80)).Style(
						s.Radius(999),
						s.Background(s.Palette.Accent.Alpha(0.1)),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Accent.Alpha(0.26)),
						s.TextColor(s.Palette.Accent),
					).Children(func() {
						ui.Icon(icon.Must("trash-2")).Style(s.Size(34, 34))
					})
				}
			})
		})

		// Right readout, breakdown bar, and primary actions.
		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
				kit.Numeric(func() string {
					switch a.cleanPhase.Get() {
					case "done":
						return "已释放 " + cleaner.FormatBytes(a.cleanLastFreed.Get())
					case "idle":
						return "待扫描本机垃圾"
					case "scanning":
						return "正在扫描本机…"
					case "cleaning":
						return "正在安全清理…"
					default:
						return cleaner.FormatBytes(a.cleanSelSize.Get())
					}
				}).Style(bold, s.FontSize(kit.Rem(1.5)), s.TextColor(func() s.Color {
					if a.cleanPhase.Get() == "done" {
						return s.Palette.Success
					}
					if a.cleanCautionSel.Get() && a.cleanPhase.Get() == "scanned" {
						return s.Palette.Warning
					}
					return s.Palette.Text
				}))
				kit.Chip("本机真实扫描", s.Palette.Success)
				kit.Chip(a.cleaner.PlatformName(), s.Palette.Accent)
			})

			kit.Muted(func() string {
				switch a.cleanPhase.Get() {
				case "scanning", "cleaning":
					return a.cleanStage.Get()
				case "scanned":
					if a.cleanTotalFiles.Get() == 0 {
						return "未发现可清理的垃圾文件，系统非常干净。"
					}
					stamp := a.cleanLastScanAt.Get()
					prefix := ""
					if stamp != "" {
						prefix = "上次扫描 " + stamp + " · "
					}
					return fmt.Sprintf("%s共发现 %d 个文件（%s），已选中 %d 个（%s）。",
						prefix, a.cleanTotalFiles.Get(), cleaner.FormatBytes(a.cleanTotalSize.Get()),
						a.cleanSelFiles.Get(), cleaner.FormatBytes(a.cleanSelSize.Get()))
				case "done":
					return fmt.Sprintf("本次共删除 %d 个文件，跳过 %d 个占用或无权限文件。",
						a.cleanLastFiles.Get(), a.cleanLastSkip.Get())
				default:
					return "跳过 1 小时内活跃文件与符号链接 · 开发缓存和回收站默认不勾选"
				}
			}).Style(s.FontSize(kit.Rem(0.86)))

			// Progress bar during active scan/clean.
			ui.Show(func() bool {
				p := a.cleanPhase.Get()
				return p == "scanning" || p == "cleaning"
			}, func() {
				ui.Box().Style(fillW, s.MaxWidth(520)).Children(func() {
					feedback.ProgressBar("垃圾清理总进度", a.cleanProgress.Get)
				})
			})

			// Proportional storage breakdown bar once scanned.
			ui.Show(func() bool {
				return a.cleanPhase.Get() == "scanned" && a.cleanTotalSize.Get() > 0
			}, func() {
				totalMB := func() float64 {
					t := float64(a.cleanTotalSize.Get()) / (1024 * 1024)
					if t < 0.01 {
						return 0.01
					}
					return t
				}
				parts := func() []feedback.StoragePart {
					safe := float64(a.cleanSafeSelSize.Get()) / (1024 * 1024)
					caut := float64(a.cleanCautSelSize.Get()) / (1024 * 1024)
					unselected := totalMB() - safe - caut
					if unselected < 0 {
						unselected = 0
					}
					return []feedback.StoragePart{
						{ID: "safe", Name: "已选安全项", Size: safe, Color: s.Palette.Accent},
						{ID: "caution", Name: "已选谨慎项", Size: caut, Color: s.Palette.Warning},
						{ID: "rest", Name: "暂未勾选", Size: unselected, Color: s.Palette.BorderStrong},
					}
				}
				ui.DynamicOn(func() bool { return a.cleanTotalSize.Get() > 0 }, func(_ bool) {
					total := float64(a.cleanTotalSize.Peek()) / (1024 * 1024)
					if total < 0.01 {
						total = 0.01
					}
					ui.Box().Style(fillW, s.MaxWidth(560)).Children(func() {
						feedback.StorageBar("垃圾构成分布", parts, total*1.001, feedback.StorageBarOptions{Format: "%.1f MB"})
					})
				})
			})

			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
				button.Solid(func() string {
					switch a.cleanPhase.Get() {
					case "scanning":
						return "停止扫描"
					case "cleaning":
						return "停止清理"
					case "scanned", "done":
						return "重新扫描"
					default:
						return "开始扫描"
					}
				}, a.StartJunkScan)

				ui.Show(func() bool {
					return a.cleanPhase.Get() == "scanned" && a.cleanSelFiles.Get() > 0
				}, func() {
					label := func() string {
						return fmt.Sprintf("立即清理 (%s)", cleaner.FormatBytes(a.cleanSelSize.Get()))
					}
					button.Destructive(label, a.RequestJunkClean)
				})
			})
		})
	})
}

func (a *App) cleanerToolbar() {
	ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(0, 4), s.Wrap(true)).Style(fillW).Children(func() {
		choice.Segments("清理项筛选", []string{"全部", "安全", "谨慎", "有垃圾"}, a.cleanFilter)
		ui.TextInput(a.cleanQuery).Placeholder("搜索类别或路径…").Label("搜索清理项").Style(s.Width(190))
		ui.Box().Style(flexGrow)
		kit.Muted(func() string {
			return fmt.Sprintf("已勾选 %d / %d 类", a.cleanSelCount.Get(), len(a.cleanItems.Get()))
		}).Style(s.FontSize(kit.Rem(0.82)), noShrink)
		button.Ghost("仅选安全项", func() { a.SelectCleanPreset("safe") })
		button.Ghost("全选", func() { a.SelectCleanPreset("all") })
		button.Ghost("取消全选", func() { a.SelectCleanPreset("none") })
	})
}

func (a *App) cleanerList() {
	ui.Show(func() bool {
		return a.cleanPhase.Get() == "done" && a.cleanLastFiles.Get() == 0 && a.cleanLastSkip.Get() == 0
	}, func() {
		floatCard().BaseStyle(s.Padding(20)).Style(fillW).Children(func() {
			feedback.SuccessState("本机很干净", "当前没有需要释放的垃圾文件，可随时重新扫描。", "重新扫描", a.StartJunkScan)
		})
	})

	ui.Show(func() bool { return len(a.filteredClean.Get()) == 0 }, func() {
		floatCard().Style(fillW).Children(func() {
			feedback.EmptyState("sparkles", "当前筛选无匹配项", "可以切换回“全部”查看所有平台清理类别。", "查看全部", func() {
				a.cleanFilter.Set("全部")
			})
		})
	}, func() {
		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(fillW).Children(func() {
			arrive := kit.Stagger()
			ui.For(a.filteredClean.Get, func(it CleanTargetView) string { return it.TargetID }, func(it CleanTargetView) {
				card := a.cleanTargetCard(it)
				arrive(card)
			})
		})
	})
}

func (a *App) cleanTargetCard(initial CleanTargetView) ui.Element {
	id := initial.TargetID
	checked := ui.NewSignal(initial.Selected)
	ui.Watch(func() bool {
		for _, it := range a.cleanItems.Get() {
			if it.TargetID == id {
				return it.Selected
			}
		}
		return false
	}, func(now, _ bool) {
		if checked.Peek() != now {
			checked.Set(now)
		}
	})

	riskLabel := "安全"
	riskInk := s.Palette.Success
	if initial.Risk == cleaner.RiskCaution {
		riskLabel = "谨慎"
		riskInk = s.Palette.Warning
	}

	card := kit.Lift(floatCard()).BaseStyle(rowBase, s.Gap(12), s.Padding(12, 18)).Style(
		fillW,
		s.BorderColor(func() s.Color {
			if checked.Get() {
				return s.Palette.Accent.Alpha(0.45)
			}
			return s.Palette.Border.Alpha(0.85)
		}),
		s.Background(func() s.Color {
			if checked.Get() {
				return s.Palette.Accent.Alpha(0.06)
			}
			return frostedCardBg
		}),
	)

	return card.Children(func() {
		cleanCheckbox("选择"+initial.Name, checked, func() {
			a.ToggleCleanTarget(id, checked.Peek())
		})

		iconTile(initial.Icon, riskInk)

		ui.Column().BaseStyle(colBase, s.Gap(4)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Text(initial.Name).Style(bold, s.FontSize(kit.Rem(0.95)), single)
				kit.Chip(riskLabel, riskInk)
				if initial.Special == cleaner.SpecialRecycleBin {
					kit.Chip("系统原生", s.Palette.Accent)
				}
				if initial.Locked > 0 {
					kit.Chip(fmt.Sprintf("%d 项占用", initial.Locked), s.Palette.Warning)
				}
			})
			kit.Muted(initial.Description).Style(s.FontSize(kit.Rem(0.81)), single)
			kit.Muted("路径：" + initial.PathSummary).Style(s.FontSize(kit.Rem(0.74)), single)

			// Proportional share bar once scanned with non-zero junk.
			ui.Show(func() bool {
				return a.cleanPhase.Get() != "idle" && initial.Size > 0 && a.cleanTotalSize.Get() > 0
			}, func() {
				share := func() float64 {
					tot := a.cleanTotalSize.Get()
					if tot <= 0 {
						return 0
					}
					return float64(initial.Size) / float64(tot)
				}
				ui.Box().Style(fillW, s.MaxWidth(320), s.Padding(2, 0, 0, 0)).Children(func() {
					feedback.ProgressBar(initial.Name+"占比", share)
				})
			})

			if initial.Error != "" {
				ui.Text("扫描提示："+initial.Error).Style(s.FontSize(kit.Rem(0.76)), s.TextColor(s.Palette.Warning))
			}
			if initial.Cleaned {
				msg := fmt.Sprintf("已删除 %d 个文件，释放 %s", initial.DeletedFiles, cleaner.FormatBytes(initial.FreedBytes))
				if initial.SkippedFiles > 0 || initial.FailedFiles > 0 {
					msg += fmt.Sprintf("（跳过 %d 个占用/无权限）", initial.SkippedFiles+initial.FailedFiles)
				}
				if initial.CleanError != "" {
					msg = "清理失败：" + initial.CleanError
				}
				ui.Text(msg).Style(s.FontSize(kit.Rem(0.78)), bold, s.TextColor(func() s.Color {
					if initial.CleanError != "" {
						return s.Palette.Danger
					}
					return s.Palette.Success
				}))
			}
		})

		ui.Column().BaseStyle(colBase, s.Align(s.End), s.Gap(2)).Style(s.Width(116), noShrink).Children(func() {
			kit.Numeric(func() string {
				if a.cleanPhase.Get() == "idle" {
					return "—"
				}
				return cleaner.FormatBytes(initial.Size)
			}).Style(bold, s.FontSize(kit.Rem(1.04)), s.TextColor(func() s.Color {
				if a.cleanPhase.Get() != "idle" && initial.Size > 0 {
					return s.Palette.Text
				}
				return s.Palette.TextMuted
			}))
			kit.Muted(func() string {
				if a.cleanPhase.Get() == "idle" {
					return "等待扫描"
				}
				return fmt.Sprintf("%d 个文件", initial.Files)
			}).Style(s.FontSize(kit.Rem(0.76)))
			button.Ghost("打开目录", func() {
				a.OpenCleanPath(initial.PathSummary)
			})
		})
	})
}
