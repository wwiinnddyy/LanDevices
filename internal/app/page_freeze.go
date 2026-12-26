package app

import (
	"fmt"
	"runtime"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func freezeBackendHint() string {
	switch runtime.GOOS {
	case "windows", "linux":
		return "重启后自动恢复至基准状态（功能接入中）"
	default:
		return "系统还原功能接入中"
	}
}

func (a *App) freezePage() {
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
						switch a.freezeMode.Get() {
						case "frozen":
							return "系统已冻结（演示状态）"
						case "once":
							return "下次重启将临时解冻"
						default:
							return "冰点还原 · 已解冻"
						}
					}).Style(bold, s.FontSize(kit.Rem(1.55)))
					kit.Chip("界面预览 · 待接入驱动", s.Palette.TextMuted)
				})

				kit.Muted(freezeBackendHint()).Style(s.FontSize(kit.Rem(0.9)))

				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
					button.Solid(func() string {
						if a.freezeMode.Get() == "frozen" {
							return "解除冻结"
						}
						return "开启冻结"
					}, func() {
						if a.freezeMode.Peek() == "frozen" {
							a.SetFreezeMode("thawed")
						} else {
							a.SetFreezeMode("frozen")
						}
					})
					button.Outline("下次重启解冻", func() { a.SetFreezeMode("once") })
				})
			})
		})

		// 3 clean mode selector cards.
		arrive := kit.Stagger()
		ui.Box().BaseStyle(rowBase, s.Gap(14), s.Align(s.Stretch)).Style(fillW).Children(func() {
			arrive(a.freezeModeCard("frozen", "snowflake", "重启即还原", "每次重启自动丢弃保护分区改动，回到基准状态。"))
			arrive(a.freezeModeCard("once", "rotate-ccw", "下次重启解冻", "仅下一次重启保留系统更新与软件安装，随后恢复冻结。"))
			arrive(a.freezeModeCard("thawed", "unlock", "持续解冻", "暂停还原保护，改动永久写入磁盘（维护期专用）。"))
		})

		// Two clean balanced frosted panels: protected partitions & exclusions.
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16)).Style(fillW).Children(func() {
			floatCard().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				kit.CardHead("hard-drive", "受保护分区（预览）", nil)
				ui.Column().BaseStyle(colBase, s.Gap(4), s.Padding(12, 16)).Style(fillW).Children(func() {
					a.freezeVolumeRow(a.freezeSysVolLabel(), "系统启动与程序目录", a.freezeSysEnabled)
					a.freezeVolumeRow(a.freezeDataVolLabel(), "默认不冻结，保留用户数据", a.freezeDataEnabled)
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
							kit.Muted("暂未配置排除目录。").Style(s.FontSize(kit.Rem(0.8)))
							return
						}
						ui.Column().BaseStyle(colBase, s.Gap(6)).Style(fillW).Children(func() {
							for _, ex := range items {
								path := ex
								a.freezeExclusionItem(path, "重启后仍保留数据")
							}
						})
					})
					kit.Muted("系统还原驱动接入后，将按此列表自动保留数据目录与快照。").Style(s.FontSize(kit.Rem(0.76)))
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

func (a *App) freezeVolumeRow(name, desc string, on *ui.Signal[bool]) {
	ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 4)).Style(fillW).Children(func() {
		iconTile("hard-drive", s.Palette.Accent)
		ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
			ui.Text(name).Style(bold, s.FontSize(kit.Rem(0.92)), single)
			kit.Muted(desc).Style(s.FontSize(kit.Rem(0.78)), single)
		})
		cleanSwitch("保护"+name, on, func() {
			a.showNotice(LogInfo, "已切换分区预览状态（未修改系统真实启动配置）")
		})
	})
}

func (a *App) freezeExclusionItem(path, note string) {
	ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(10, 12)).Style(
		fillW,
		s.Radius(kit.Radius(1)),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Icon(icon.Must("layers")).Style(iconSm, s.TextColor(s.Palette.Accent))
		ui.Column().BaseStyle(colBase, s.Gap(1)).Style(flexGrow).Children(func() {
			ui.Text(path).Style(bold, s.FontSize(kit.Rem(0.86)), single)
			kit.Muted(note).Style(s.FontSize(kit.Rem(0.74)), single)
		})
		kit.Chip("保留", s.Palette.Success)
		button.Ghost("移除", func() { a.RemoveFreezeExclusion(path) })
	})
}

func (a *App) freezeSysVolLabel() string {
	if runtime.GOOS == "windows" {
		return "C:\\（系统盘）"
	}
	return "/（根分区）"
}

func (a *App) freezeDataVolLabel() string {
	if runtime.GOOS == "windows" {
		return "D:\\（数据盘）"
	}
	return "/home（用户目录）"
}

func (a *App) freezeDefaultExclusion() string {
	if runtime.GOOS == "windows" {
		return `D:\LanDevicesData`
	}
	return "/var/lib/landevices"
}
