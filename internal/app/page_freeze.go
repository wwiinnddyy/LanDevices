package app

import (
	"fmt"
	"runtime"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/overlay"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/freeze"
)

func (a *App) freezePage() {
	overlay.DangerDialog(
		"确认立即还原至基准快照？",
		"受保护目录内的新增文件将被移除，被修改或删除的文件将恢复到基准快照状态（排除目录不受影响）。",
		a.freezeRestoreConfirm,
		overlay.DangerDialogOptions{
			Cancel:   "取消",
			Confirm:  "立即还原",
			OnAction: func(_ string) { a.ConfirmRestoreFreezeSnapshot() },
		},
	)

	ui.Column().BaseStyle(colBase, s.Gap(22), s.Padding(14, 0, 8, 0)).Style(fillW).Children(func() {
		// Open Hero directly on the architectural backdrop.
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(26), s.Padding(10, 8)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(88, 88), noShrink).Style(
				s.Radius(999),
				s.Background(func() s.Color {
					if a.freezeMode.Get() == "frozen" {
						return s.Palette.Accent.Alpha(0.14)
					}
					return s.Palette.SurfaceHover
				}),
				s.BorderWidth(1),
				s.BorderColor(func() s.Color {
					if a.freezeMode.Get() == "frozen" {
						return s.Palette.Accent.Alpha(0.36)
					}
					return s.Palette.BorderStrong
				}),
				s.TextColor(func() s.Color {
					if a.freezeMode.Get() == "frozen" {
						return s.Palette.Accent
					}
					return s.Palette.TextMuted
				}),
			).Children(func() {
				ui.DynamicOn(a.freezeMode.Get, func(mode string) {
					if mode == "frozen" {
						ui.Icon(icon.Must("snowflake")).Style(s.Size(38, 38))
					} else if mode == "once" {
						ui.Icon(icon.Must("rotate-ccw")).Style(s.Size(34, 34))
					} else {
						ui.Icon(icon.Must("unlock")).Style(s.Size(34, 34))
					}
				})
			})

			ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
					ui.Text(func() string {
						st := a.freezeStatus.Get()
						switch a.freezeMode.Get() {
						case "frozen":
							if st.Backend == freeze.BackendWorkspace && st.SnapshotCount == 0 {
								return "冰点还原 · 待创建快照"
							}
							return "冰点还原 · 保护已开启"
						case "once":
							return "下次启动将临时跳过还原"
						default:
							return "冰点还原 · 已解冻"
						}
					}).Style(bold, s.FontSize(kit.Rem(1.55)))

					ui.DynamicOn(func() string {
						st := a.freezeStatus.Get()
						return string(st.Backend) + "|" + st.Edition
					}, func(_ string) {
						st := a.freezeStatus.Peek()
						kit.Chip(st.BackendLabel, s.Palette.Accent)
						if st.Edition != "" {
							kit.Chip(st.Edition, s.Palette.TextMuted)
						}
					})
				})

				kit.Muted(func() string {
					st := a.freezeStatus.Get()
					if st.Backend == freeze.BackendWorkspace && st.LastSnapshotAt != "" {
						return fmt.Sprintf("基准快照：%s（%d 个文件 · %s）", st.LastSnapshotAt, st.SnapshotCount, cleaner.FormatBytes(st.SnapshotBytes))
					}
					return st.Detail
				}).Style(s.FontSize(kit.Rem(0.88)))

				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0), s.Wrap(true)).Children(func() {
					ui.DynamicOn(func() string {
						st := a.freezeStatus.Get()
						return fmt.Sprintf("%s|%v|%d", st.Backend, a.freezeBusy.Get(), st.SnapshotCount)
					}, func(_ string) {
						st := a.freezeStatus.Peek()
						busy := a.freezeBusy.Peek()
						if st.Backend == freeze.BackendWorkspace {
							snapLabel := "创建基准快照"
							if busy {
								snapLabel = "正在处理…"
							}
							button.Solid(snapLabel, a.CreateFreezeSnapshot)
							if st.SnapshotCount > 0 {
								button.Outline("立即还原", func() { a.freezeRestoreConfirm.Set(true) })
							}
						} else {
							label := "开启冻结"
							nextMode := "frozen"
							if a.freezeMode.Peek() == "frozen" {
								label = "解除冻结"
								nextMode = "thawed"
							}
							button.Solid(label, func() { a.SetFreezeMode(nextMode) })
							button.Outline("下次重启解冻", func() { a.SetFreezeMode("once") })
						}
						button.Outline("导出整盘部署脚本", a.ExportFreezeScript)
						button.Ghost("刷新状态", a.RefreshFreezeStatus)
					})
				})
			})
		})

		// 3 clean mode selector cards.
		arrive := kit.Stagger()
		ui.Box().BaseStyle(rowBase, s.Gap(14), s.Align(s.Stretch)).Style(fillW).Children(func() {
			arrive(a.freezeModeCard("frozen", "snowflake", "自动还原保护", "开启后自动恢复至基准状态，无需任何签名证书或测试模式。"))
			arrive(a.freezeModeCard("once", "rotate-ccw", "下次临时跳过", "仅下一次启动或维护期保留修改，随后自动恢复保护。"))
			arrive(a.freezeModeCard("thawed", "unlock", "持续解冻", "暂停自动还原，允许永久保存更新与新安装软件。"))
		})

		// Two clean balanced frosted panels: protected directories/volumes & exclusions.
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16)).Style(fillW).Children(func() {
			floatCard().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.DynamicOn(func() string {
					return string(a.freezeStatus.Get().Backend)
				}, func(_ string) {
					st := a.freezeStatus.Peek()
					if st.Backend != freeze.BackendWorkspace {
						kit.CardHead("hard-drive", "受保护系统分区", nil)
						ui.Column().BaseStyle(colBase, s.Gap(8), s.Padding(14, 16)).Style(fillW).Children(func() {
							vols := st.ProtectedVolumes
							if len(vols) == 0 {
								vols = []string{a.freezeSysVolLabel()}
							}
							for _, v := range vols {
								a.freezeInfoRow("hard-drive", v, "整盘只读保护（免证书原生内核能力）", "已配置")
							}
							if st.NeedsAdmin {
								kit.Muted("提示：修改系统级保护状态需要以管理员权限运行本客户端。").Style(s.FontSize(kit.Rem(0.76)))
							}
							if st.OverlayMaxMB > 0 {
								kit.Muted(fmt.Sprintf("临时缓存占用：%d / %d MB", st.OverlayUsedMB, st.OverlayMaxMB)).Style(s.FontSize(kit.Rem(0.76)))
							}
						})
						return
					}

					kit.CardHead("folder", "受保护工作区目录", nil)
					ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(16)).Style(fillW).Children(func() {
						ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
							ui.TextInput(a.freezeNewDir).Placeholder(a.freezeDefaultDirPlaceholder()).Label("新增受保护目录").Style(flexGrow)
							button.Solid("添加", func() { a.AddFreezeDir("") })
						})
						if sug := a.freezeProv.SuggestedWorkspaceDirs(); len(sug) > 0 {
							ui.Box().BaseStyle(rowBase, s.Gap(8), s.Wrap(true)).Style(fillW).Children(func() {
								kit.Muted("快捷添加：").Style(s.FontSize(kit.Rem(0.76)))
								for _, item := range sug {
									it := item
									button.Soft("+ "+it.Label, func() { a.AddFreezeDir(it.Path) })
								}
							})
						}
						ui.DynamicOn(func() string {
							items := a.freezeDirs.Get()
							return fmt.Sprintf("%d|%v", len(items), items)
						}, func(_ string) {
							items := a.freezeDirs.Peek()
							if len(items) == 0 {
								kit.Muted("尚未添加目录。添加桌面、下载或指定教学目录后，点击上方“创建基准快照”即可启用免证书还原。").Style(s.FontSize(kit.Rem(0.78)))
								return
							}
							ui.Column().BaseStyle(colBase, s.Gap(6)).Style(fillW).Children(func() {
								for _, d := range items {
									dirPath := d
									a.freezePathItem("folder", dirPath, "还原时恢复至基准并移除新增文件", "保护中", s.Palette.Accent, func() {
										a.RemoveFreezeDir(dirPath)
									})
								}
							})
						})
					})
				})
			})

			floatCard().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				kit.CardHead("folder-plus", "还原排除目录", nil)
				ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(16)).Style(fillW).Children(func() {
					ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
						ui.TextInput(a.freezeNewExclusion).Placeholder(a.freezeDefaultExclusion()).Label("新增排除目录").Style(flexGrow)
						button.Solid("添加", a.AddFreezeExclusion)
					})
					ui.DynamicOn(func() string {
						items := a.freezeExclusions.Get()
						return fmt.Sprintf("%d|%v", len(items), items)
					}, func(_ string) {
						items := a.freezeExclusions.Peek()
						if len(items) == 0 {
							kit.Muted("暂未配置排除目录。排除列表内的文件在快照和还原时始终保留。").Style(s.FontSize(kit.Rem(0.8)))
							return
						}
						ui.Column().BaseStyle(colBase, s.Gap(6)).Style(fillW).Children(func() {
							for _, ex := range items {
								path := ex
								a.freezePathItem("layers", path, "还原时始终保留该目录数据", "保留", s.Palette.Success, func() {
									a.RemoveFreezeExclusion(path)
								})
							}
						})
					})
					kit.Muted("已自动支持排除子目录；若需对家庭版/专业版做整盘还原，可点击上方“导出整盘部署脚本”。").Style(s.FontSize(kit.Rem(0.76)))
				})
			})
		})
	})
}

func (a *App) freezeModeCard(mode, iconName, title, desc string) ui.Element {
	active := func() bool { return a.freezeMode.Get() == mode }
	card := kit.Lift(floatCard()).BaseStyle(colBase, s.Gap(8), s.Padding(16)).Style(
		flexGrow,
		s.BorderColor(func() s.Color {
			if active() {
				return s.Palette.Accent
			}
			return frostedCardBorder
		}),
		s.Background(func() s.Color {
			if active() {
				return s.Palette.Accent.Alpha(0.06)
			}
			return frostedCardBg
		}),
	).OnClick(func() {
		a.SetFreezeMode(mode)
	})
	return card.Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
			iconTile(iconName, s.Palette.Accent)
			ui.Text(title).Style(bold, s.FontSize(kit.Rem(0.96)), flexGrow, single)
			ui.Show(active, func() {
				kit.Chip("当前", s.Palette.Accent)
			})
		})
		kit.Muted(desc).Style(s.FontSize(kit.Rem(0.8)))
	})
}

func (a *App) freezeInfoRow(iconName, name, desc, badge string) {
	ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 12)).Style(
		fillW,
		s.Radius(kit.Radius(1)),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		iconTile(iconName, s.Palette.Accent)
		ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
			ui.Text(name).Style(bold, s.FontSize(kit.Rem(0.9)), single)
			kit.Muted(desc).Style(s.FontSize(kit.Rem(0.76)), single)
		})
		kit.Chip(badge, s.Palette.Success)
	})
}

func (a *App) freezePathItem(iconName, path, note, badge string, tone s.Color, onRemove func()) {
	ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(10, 12)).Style(
		fillW,
		s.Radius(kit.Radius(1)),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Icon(icon.Must(iconName)).Style(iconSm, s.TextColor(tone))
		ui.Column().BaseStyle(colBase, s.Gap(1)).Style(flexGrow, s.MinWidth(0)).Children(func() {
			ui.Text(path).Style(bold, s.FontSize(kit.Rem(0.86)), single)
			kit.Muted(note).Style(s.FontSize(kit.Rem(0.74)), single)
		})
		kit.Chip(badge, tone)
		button.Ghost("移除", onRemove)
	})
}

func (a *App) freezeSysVolLabel() string {
	if runtime.GOOS == "windows" {
		return `C:\（系统盘）`
	}
	return "/（根分区）"
}

func (a *App) freezeDefaultDirPlaceholder() string {
	if runtime.GOOS == "windows" {
		return `例如：C:\Users\Public\Desktop`
	}
	return "例如：/home/student/Desktop"
}

func (a *App) freezeDefaultExclusion() string {
	if runtime.GOOS == "windows" {
		return `例如：D:\LanDevicesData`
	}
	return "例如：/var/lib/landevices"
}
