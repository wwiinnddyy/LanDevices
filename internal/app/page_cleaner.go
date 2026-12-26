package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
)

func (a *App) cleanerPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		a.cleanerHero()
		a.cleanerToolbar()
		a.cleanerList()
	})
}

func (a *App) cleanerHero() {
	kit.Card().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(24), s.Padding(22)).Style(fillW).Children(func() {
		ui.Column().BaseStyle(colBase, s.Gap(4)).Style(s.Width(210), noShrink).Children(func() {
			kit.Muted(func() string {
				switch a.cleanPhase.Get() {
				case "done":
					return "本次已释放空间"
				case "scanned":
					return "已勾选可释放"
				default:
					return "可清理空间"
				}
			}).Style(s.FontSize(kit.Rem(0.84)))
			kit.Numeric(func() string {
				if a.cleanPhase.Get() == "done" {
					return cleaner.FormatBytes(a.cleanLastFreed.Get())
				}
				if a.cleanPhase.Get() == "idle" {
					return "待扫描"
				}
				return cleaner.FormatBytes(a.cleanSelSize.Get())
			}).Style(bold, s.FontSize(kit.Rem(2.0)), s.TextColor(func() s.Color {
				if a.cleanPhase.Get() == "done" {
					return s.Palette.Success
				}
				if a.cleanCautionSel.Get() {
					return s.Palette.Warning
				}
				return s.Palette.Accent
			}))
			ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
				kit.Chip("本机真实扫描", s.Palette.Success)
				kit.Chip(a.cleaner.PlatformName(), s.Palette.Accent)
			})
		})

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Text(func() string {
				switch a.cleanPhase.Get() {
				case "scanning":
					return "正在扫描本机临时文件与缓存…"
				case "cleaning":
					return "正在安全清理选中项目…"
				case "scanned":
					if a.cleanTotalFiles.Get() == 0 {
						return "未发现可清理的垃圾文件，系统很干净"
					}
					return fmt.Sprintf("共发现 %d 个可清理文件（%s）",
						a.cleanTotalFiles.Get(), cleaner.FormatBytes(a.cleanTotalSize.Get()))
				case "done":
					return fmt.Sprintf("清理完成：删除 %d 个文件，跳过 %d 个占用/无权限文件",
						a.cleanLastFiles.Get(), a.cleanLastSkip.Get())
				default:
					return "扫描并安全清理当前设备的临时文件与缓存"
				}
			}).Style(bold, s.FontSize(kit.Rem(1.18)))

			kit.Muted("安全策略：不跟随符号链接、不删根目录、临时目录跳过 1 小时内活跃文件，开发缓存与回收站默认不勾选。").Style(s.FontSize(kit.Rem(0.82)))

			ui.Show(func() bool {
				p := a.cleanPhase.Get()
				return p == "scanning" || p == "cleaning"
			}, func() {
				ui.Column().BaseStyle(colBase, s.Gap(6)).Style(fillW, s.MaxWidth(480)).Children(func() {
					feedback.ProgressBar("垃圾清理进度", a.cleanProgress.Get)
					kit.Muted(a.cleanStage.Get).Style(s.FontSize(kit.Rem(0.8)))
				})
			})

			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
				button.Solid(func() string {
					switch a.cleanPhase.Get() {
					case "scanning":
						return "停止扫描"
					case "cleaning":
						return "停止清理"
					case "scanned":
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
					button.Destructive(label, a.StartJunkClean)
				})
			})
		})
	})
}

func (a *App) cleanerToolbar() {
	kit.Card().BaseStyle(rowBase, s.Gap(10), s.Padding(10, 16)).Style(fillW).Children(func() {
		kit.Muted(func() string {
			return fmt.Sprintf("已勾选 %d / %d 类清理项", a.cleanSelCount.Get(), len(a.cleanItems.Get()))
		}).Style(s.FontSize(kit.Rem(0.84)), flexGrow)
		button.Ghost("仅选安全项", func() { a.SelectCleanPreset("safe") })
		button.Ghost("全选", func() { a.SelectCleanPreset("all") })
		button.Ghost("取消全选", func() { a.SelectCleanPreset("none") })
	})
}

func (a *App) cleanerList() {
	kit.Card().Style(fillW).Children(func() {
		kit.CardHead("trash-2", "平台适配清理项（"+a.cleaner.PlatformName()+"）", func() {
			kit.Chip("安全防误删", s.Palette.Success)
		})
		ui.Column().BaseStyle(colBase, s.Gap(2), s.Padding(8)).Style(fillW).Children(func() {
			ui.For(func() []CleanTargetView { return a.cleanItems.Get() }, func(it CleanTargetView) string { return it.TargetID }, func(it CleanTargetView) {
				a.cleanTargetRow(it)
			})
		})
	})
}

func (a *App) cleanTargetRow(initial CleanTargetView) {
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

	ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(12, 14)).Style(
		fillW,
		s.Radius(kit.Radius(1)),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	).Children(func() {
		chk := choice.Check("选择"+initial.Name, checked)
		chk.OnChange(func() {
			a.ToggleCleanTarget(id, checked.Peek())
		})

		iconTile(initial.Icon, riskInk)

		ui.Column().BaseStyle(colBase, s.Gap(3)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
				ui.Text(initial.Name).Style(bold, s.FontSize(kit.Rem(0.94)), single)
				kit.Chip(riskLabel, riskInk)
				if initial.Special == cleaner.SpecialRecycleBin {
					kit.Chip("系统原生", s.Palette.Accent)
				}
			})
			kit.Muted(initial.Description).Style(s.FontSize(kit.Rem(0.8)), single)
			kit.Muted("路径：" + initial.PathSummary).Style(s.FontSize(kit.Rem(0.74)), single)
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
				ui.Text(msg).Style(s.FontSize(kit.Rem(0.76)), s.TextColor(func() s.Color {
					if initial.CleanError != "" {
						return s.Palette.Danger
					}
					return s.Palette.Success
				}))
			}
		})

		ui.Column().BaseStyle(colBase, s.Align(s.End), s.Gap(2)).Style(s.Width(120), noShrink).Children(func() {
			kit.Numeric(func() string {
				if a.cleanPhase.Get() == "idle" {
					return "—"
				}
				return cleaner.FormatBytes(initial.Size)
			}).Style(bold, s.FontSize(kit.Rem(0.95)))
			kit.Muted(func() string {
				if a.cleanPhase.Get() == "idle" {
					return "等待扫描"
				}
				if initial.Locked > 0 {
					return fmt.Sprintf("%d 个 · %d 锁定", initial.Files, initial.Locked)
				}
				return fmt.Sprintf("%d 个文件", initial.Files)
			}).Style(s.FontSize(kit.Rem(0.74)))
		})
	})
}
