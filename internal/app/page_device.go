package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
)

func (a *App) devicePage() {
	info := a.hostInfo.Get
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		kit.Card().BaseStyle(rowBase, s.Gap(16), s.Padding(18, 20)).Style(fillW).Children(func() {
			iconTile("laptop", s.Palette.Accent)
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
					ui.Text(func() string { return info().Hostname }).Style(bold, s.FontSize(kit.Rem(1.18)), single)
					kit.Chip("本机", s.Palette.Accent)
					kit.Chip("本地独立模式", s.Palette.TextMuted)
				})
				kit.Muted(func() string {
					return fmt.Sprintf("%s · %d 核心 · 运行时长 %s", info().PlatformName, info().CPUCount, sysinfo.FormatUptime(info().Uptime))
				}).Style(s.FontSize(kit.Rem(0.82)))
			})
			button.Outline("刷新本机信息", a.RefreshHostInfo)
			button.Soft("前往垃圾清理", func() { a.activePage.Set(PageCleaner) })
		})

		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16)).Style(fillW).Children(func() {
			kit.Card().Style(s.Grow(3), s.MinWidth(0)).Children(func() {
				kit.CardHead("cpu", "硬件与系统信息", nil)
				ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(16)).Style(fillW).Children(func() {
					display.KeyValue("设备主机名", func() string { return info().Hostname })
					display.KeyValue("操作系统", func() string { return info().PlatformName })
					display.KeyValue("CPU 逻辑核心", func() string { return fmt.Sprintf("%d 核", info().CPUCount) })
					display.KeyValue("本机 IP 地址", func() string { return info().LocalIP })
					display.KeyValue("连续运行时长", func() string { return sysinfo.FormatUptime(info().Uptime) })
					display.KeyValue("用户主目录", func() string { return info().HomeDir })
					display.KeyValue("临时目录", func() string { return info().TempDir })
					display.KeyValue("Go 运行时", func() string { return info().GoVersion })
				})
			})

			ui.Column().BaseStyle(colBase, s.Gap(16)).Style(s.Grow(2), s.MinWidth(290)).Children(func() {
				kit.Card().Style(fillW).Children(func() {
					kit.CardHead("hard-drive", "实时资源概况", nil)
					ui.Column().BaseStyle(colBase, s.Gap(14), s.Padding(16)).Style(fillW).Children(func() {
						ui.Show(func() bool { return info().TotalMem > 0 }, func() {
							ui.Column().BaseStyle(colBase, s.Gap(4)).Style(fillW).Children(func() {
								ui.Show(func() bool { return info().FreeMem > 0 }, func() {
									usageRow("物理内存", func() float64 { return info().UsedMemPct })
								})
								kit.Muted(func() string {
									if info().FreeMem > 0 {
										used := info().TotalMem - info().FreeMem
										return fmt.Sprintf("已用 %s / 总计 %s", cleaner.FormatBytes(int64(used)), cleaner.FormatBytes(int64(info().TotalMem)))
									}
									return "总内存 " + cleaner.FormatBytes(int64(info().TotalMem))
								}).Style(s.FontSize(kit.Rem(0.76)))
							})
						})

						ui.Show(func() bool { return info().TotalDisk > 0 }, func() {
							ui.Column().BaseStyle(colBase, s.Gap(4)).Style(fillW).Children(func() {
								diskLabel := "系统盘 " + a.hostInfo.Peek().DiskPath
								usageRow(diskLabel, func() float64 { return info().UsedDiskPct })
								kit.Muted(func() string {
									used := info().TotalDisk - info().FreeDisk
									return fmt.Sprintf("已用 %s / 可用 %s / 总计 %s",
										cleaner.FormatBytes(int64(used)),
										cleaner.FormatBytes(int64(info().FreeDisk)),
										cleaner.FormatBytes(int64(info().TotalDisk)))
								}).Style(s.FontSize(kit.Rem(0.76)))
							})
						})
					})
				})

				kit.Card().Style(fillW).Children(func() {
					kit.CardHead("globe", "集控服务端接入", nil)
					ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(16)).Style(fillW).Children(func() {
						kit.Chip("未连接集控平台", s.Palette.Warning)
						kit.Muted("当前作为独立客户端运行；后续服务端上线后，可在“系统设置”中填写集控地址完成设备纳管、策略下发与远程体检上报。").Style(s.FontSize(kit.Rem(0.82)))
						button.Outline("前往接入设置", func() { a.activePage.Set(PageSettings) }).Style(s.AlignSelf(s.Start))
					})
				})
			})
		})
	})
}
