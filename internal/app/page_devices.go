package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/input"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) devicesPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		// Filter & action toolbar
		kit.Card().BaseStyle(rowBase, s.Gap(12), s.Padding(12, 16)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(s.Width(280)).Style(noShrink).Children(func() {
				input.SearchInput(a.deviceQuery, input.SearchInputOptions{Placeholder: "搜索设备名、IP、分组或责任人…"})
			})
			choice.Segments("设备状态筛选", []string{"全部", "在线", "告警", "离线"}, a.deviceFilter)
			ui.Box().Style(flexGrow)
			button.Outline("刷新状态", a.RefreshDevices)
			button.Soft("全网体检", a.StartScan)
		})

		// Master-detail layout
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16)).Style(fillW).Children(func() {
			// Left: Device list
			kit.Card().Style(s.Grow(3), s.MinWidth(0)).Children(func() {
				kit.CardHead("monitor", "受控终端列表", func() {
					kit.Muted(func() string {
						return fmt.Sprintf("显示 %d / %d 台", len(a.filteredDevices.Get()), len(a.devices.Get()))
					}).Style(s.FontSize(kit.Rem(0.78)))
				})

				ui.Show(func() bool { return len(a.filteredDevices.Get()) == 0 }, func() {
					feedback.EmptyState("search", "未找到匹配设备", "请调整搜索关键词或切换筛选条件。", "清空筛选", func() {
						a.deviceQuery.Set("")
						a.deviceFilter.Set("全部")
					})
				}, func() {
					ui.Column().BaseStyle(colBase, s.Gap(2), s.Padding(8)).Style(fillW).Children(func() {
						ui.For(a.filteredDevices.Get, func(d Device) string { return d.ID }, func(d Device) {
							id := d.ID
							selected := func() bool { return a.selectedDevice.Get() == id }
							row := ui.ButtonBase().Label(d.Name).BaseStyle(rowBase, s.Gap(12), s.Padding(10, 12), s.Justify(s.Start)).Style(
								fillW,
								s.Radius(kit.Radius(1)),
								s.Background(func() s.Color {
									if selected() {
										return s.Palette.Accent.Alpha(0.11)
									}
									return s.Palette.Background.Alpha(0)
								}),
								s.BorderWidth(1),
								s.BorderColor(func() s.Color {
									if selected() {
										return s.Palette.Accent.Alpha(0.35)
									}
									return s.Palette.Background.Alpha(0)
								}),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							).OnClick(func() {
								a.selectedDevice.Set(id)
							})

							row.Children(func() {
								iconTile(deviceKindIcon(d.Kind), deviceStatusColor(d.Status))
								ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
									ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
										ui.Text(d.Name).Style(bold, s.FontSize(kit.Rem(0.92)), single)
										if d.IsLocal {
											kit.Chip("本机", s.Palette.Accent)
										}
										if d.Pending > 0 {
											kit.Chip(fmt.Sprintf("%d 补丁", d.Pending), s.Palette.Warning)
										}
									})
									kit.Muted(d.Group+" · "+d.IP+" · "+d.Owner).Style(s.FontSize(kit.Rem(0.78)), single)
								})
								if d.Status != StatusOffline {
									kit.Numeric(fmt.Sprintf("CPU %.0f%%", d.CPU)).Style(s.FontSize(kit.Rem(0.78)), s.TextColor(s.Palette.TextMuted), noShrink)
								}
								kit.Chip(deviceStatusLabel(d.Status), deviceStatusColor(d.Status))
							})
						})
					})
				})
			})

			// Right: Device inspector & remote actions
			ui.Column().BaseStyle(colBase, s.Gap(14)).Style(s.Width(340), noShrink).Children(func() {
				a.deviceInspector()
			})
		})
	})
}

func (a *App) deviceInspector() {
	dev := a.selectedDevValue.Get
	kit.Card().BaseStyle(cardPadBase, s.Gap(14)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.DynamicOn(func() string { return dev().ID + ":" + string(dev().Status) }, func(_ string) {
				d := a.selectedDevValue.Peek()
				iconTile(deviceKindIcon(d.Kind), deviceStatusColor(d.Status))
			})
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text(func() string { return dev().Name }).Style(bold, s.FontSize(kit.Rem(1.0)), single)
				kit.Muted(func() string { return dev().Group + " · " + dev().Owner }).Style(s.FontSize(kit.Rem(0.8)), single)
			})
			kit.Chip(func() string { return deviceStatusLabel(dev().Status) }, func() s.Color { return deviceStatusColor(dev().Status) })
		})

		ui.Show(func() bool { return dev().AlertNote != "" }, func() {
			ui.Box().BaseStyle(rowBase, s.Gap(8), s.Padding(8, 10)).Style(
				fillW,
				s.Radius(kit.Radius(1)),
				s.Background(s.Palette.Warning.Alpha(0.1)),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Warning.Alpha(0.35)),
			).Children(func() {
				ui.Text(func() string { return dev().AlertNote }).Style(s.FontSize(kit.Rem(0.8)), s.TextColor(s.Palette.Text))
			})
		})

		// Metadata
		ui.Column().BaseStyle(colBase, s.Gap(8)).Style(
			fillW,
			s.Padding(10, 0),
			s.BorderWidth(1, 0, 1, 0),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			display.KeyValue("IP 地址", func() string { return dev().IP })
			display.KeyValue("操作系统", func() string { return dev().OS })
			display.KeyValue("硬件规格", func() string { return dev().Spec })
			display.KeyValue("最后心跳", func() string { return dev().Heartbeat })
			display.KeyValue("待装补丁", func() string { return fmt.Sprintf("%d 项", dev().Pending) })
		})

		// Resource usage
		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(fillW).Children(func() {
			usageRow("CPU 占用", func() float64 { return dev().CPU })
			usageRow("内存占用", func() float64 { return dev().Memory })
			usageRow("磁盘占用", func() float64 { return dev().Disk })
		})

		// Remote actions
		ui.Column().BaseStyle(colBase, s.Gap(8)).Style(fillW, s.Padding(4, 0, 0, 0)).Children(func() {
			kit.Muted("远程管控指令（本地模拟）").Style(s.FontSize(kit.Rem(0.78)))
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
				button.Solid("立即体检", func() { a.DeviceAction(dev().ID, "scan") }).Style(flexGrow)
				button.Outline(func() string {
					if dev().Status == StatusLocked {
						return "解除锁屏"
					}
					return "锁定屏幕"
				}, func() { a.DeviceAction(dev().ID, "lock") }).Style(flexGrow)
			})
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
				button.Soft("推送补丁", func() { a.DeviceAction(dev().ID, "patch") }).Style(flexGrow)
				button.Ghost("复制 IP", func() { a.DeviceAction(dev().ID, "copy_ip") }).Style(flexGrow)
			})
			button.Destructive("重启设备", func() { a.DeviceAction(dev().ID, "reboot") }).Style(fillW)
		})
	})
}
