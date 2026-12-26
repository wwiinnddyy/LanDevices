package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/sysinfo"
)

func (a *App) devicePage() {
	info := a.hostInfo.Get
	ui.Column().BaseStyle(colBase, s.Gap(16)).Style(fillW).Children(func() {
		floatHeroCard().BaseStyle(rowBase, s.Gap(16), s.Padding(20, 22)).Style(fillW).Children(func() {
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
			button.CopyButton("复制 IP", func() string { return info().LocalIP }, button.CopyButtonOptions{
				OnCopy: func() { a.showNotice(LogInfo, "已复制本机 IP 地址") },
			})
			button.RefreshButton("刷新信息", a.refreshingInfo.Get, a.RefreshHostInfo)
			button.Solid("垃圾清理", func() { a.activePage.Set(PageCleaner) })
		})

		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(16)).Style(fillW).Children(func() {
			floatCard().Style(s.Grow(3), s.MinWidth(0)).Children(func() {
				kit.CardHead("cpu", "硬件与系统信息", nil)
				ui.Box().BaseStyle(s.Padding(14, 16)).Style(fillW).Children(func() {
					display.DescriptionList(func() []display.KeyValuePair {
						d := info()
						return []display.KeyValuePair{
							{ID: "host", Key: "设备主机名", Value: d.Hostname},
							{ID: "os", Key: "操作系统", Value: d.PlatformName},
							{ID: "cpu", Key: "CPU 逻辑核心", Value: fmt.Sprintf("%d 核", d.CPUCount)},
							{ID: "ip", Key: "本机 IP 地址", Value: d.LocalIP},
							{ID: "uptime", Key: "连续运行时长", Value: sysinfo.FormatUptime(d.Uptime)},
							{ID: "home", Key: "用户主目录", Value: d.HomeDir},
							{ID: "temp", Key: "临时目录", Value: d.TempDir},
							{ID: "go", Key: "Go 运行时", Value: d.GoVersion},
						}
					})
				})
			})

			ui.Column().BaseStyle(colBase, s.Gap(16)).Style(s.Grow(2), s.MinWidth(320)).Children(func() {
				floatCard().Style(fillW).Children(func() {
					kit.CardHead("hard-drive", "实时资源概况", nil)
					ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(16)).Style(fillW).Children(func() {
						ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceAround), s.Gap(8)).Style(fillW).Children(func() {
							ui.Show(func() bool { return info().TotalMem > 0 && info().FreeMem > 0 }, func() {
								ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(2)).Children(func() {
									feedback.Gauge("物理内存占用", func() float64 { return clampPct(info().UsedMemPct) }, 0, 100, feedback.GaugeOptions{Format: "%.0f%%"})
									kit.Muted("物理内存").Style(s.FontSize(kit.Rem(0.78)))
								})
							})
							ui.Show(func() bool { return info().TotalDisk > 0 }, func() {
								ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(2)).Children(func() {
									feedback.Gauge("系统盘占用", func() float64 { return clampPct(info().UsedDiskPct) }, 0, 100, feedback.GaugeOptions{Format: "%.0f%%"})
									kit.Muted(func() string { return "系统盘 " + info().DiskPath }).Style(s.FontSize(kit.Rem(0.78)))
								})
							})
						})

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
									{ID: "used", Name: "已用空间", Size: used, Color: s.Palette.Accent},
									{ID: "free", Name: "可用空间", Size: free, Color: s.Palette.BorderStrong},
								}
							}, totalGB*1.001, feedback.StorageBarOptions{Format: "%.1f GB"})
						})
					})
				})

				floatCard().Style(fillW).Children(func() {
					kit.CardHead("globe", "集控服务端接入", nil)
					ui.Column().BaseStyle(colBase, s.Gap(12), s.Padding(16)).Style(fillW).Children(func() {
						feedback.Alert(
							feedback.ToneInfo,
							"未连接集控平台",
							"当前作为独立客户端运行；后续服务端上线后，可在“系统设置”中填写集控地址完成设备纳管。",
						)
						button.Outline("前往接入设置", func() { a.activePage.Set(PageSettings) }).Style(s.AlignSelf(s.Start))
					})
				})
			})
		})
	})
}
