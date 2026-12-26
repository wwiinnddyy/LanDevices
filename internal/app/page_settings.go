package app

import (
	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) settingsPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW, s.MaxWidth(820)).Children(func() {
		// Appearance & Sound
		kit.Card().Style(fillW).Children(func() {
			kit.CardHead("settings", "外观与交互", nil)
			ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(16)).Style(fillW).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("外观主题").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("切换浅色、深色或跟随系统外观。").Style(s.FontSize(kit.Rem(0.8)))
					})
					seg := choice.Segments("外观主题", []string{"跟随系统", "浅色", "深色"}, a.themeMode)
					seg.OnChange(func() {
						a.SetThemeMode(a.themeMode.Peek())
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("交互音效").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("由 CrychicUI 实时合成，不依赖本地音频文件。").Style(s.FontSize(kit.Rem(0.8)))
					})
					sw := choice.LabeledSwitch("交互音效开关", a.soundEnabled, choice.LabeledSwitchOptions{On: "开", Off: "关"})
					sw.OnChange(a.ApplySound)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("提示音量").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("调节按钮与切换操作反馈音量。").Style(s.FontSize(kit.Rem(0.8)))
					})
					ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
						sl := choice.ValueSlider("提示音量", a.soundVolume, 0, 100, choice.ValueSliderOptions{Step: 5, Format: "%.0f%%"})
						sl.OnChange(a.ApplySound)
					})
				})
			})
		})

		// Controller connection placeholder
		kit.Card().Style(fillW).Children(func() {
			kit.CardHead("globe", "集控服务端（占位配置）", nil)
			ui.Column().BaseStyle(colBase, s.Gap(14), s.Padding(16)).Style(fillW).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(200), noShrink).Children(func() {
						ui.Text("管理服务地址").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("后续接入真实 API 时使用").Style(s.FontSize(kit.Rem(0.78)))
					})
					ui.TextInput(a.serverURL).Placeholder("https://console.example.com").Label("管理服务地址").Style(flexGrow)
					button.Outline("测试连接", func() {
						a.showNotice(LogInfo, "当前为本地模拟集群模式，尚未接入远端 API")
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("心跳轮询间隔").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("设置终端状态上报周期（秒）。").Style(s.FontSize(kit.Rem(0.8)))
					})
					ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
						choice.ValueSlider("心跳轮询间隔", a.heartbeatSec, 5, 120, choice.ValueSliderOptions{Step: 5, Format: "%.0fs"})
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("启动时自动体检").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("打开控制台后自动检查风险项与离线设备。").Style(s.FontSize(kit.Rem(0.8)))
					})
					choice.Toggle("启动时自动体检", a.autoScan)
				})
			})
		})

		// About
		kit.Card().Style(fillW).Children(func() {
			kit.CardHead("info", "关于阑山设备", nil)
			ui.Column().BaseStyle(colBase, s.Gap(8), s.Padding(16)).Style(fillW).Children(func() {
				display.KeyValue("应用名称", "阑山设备 (LanDevices)")
				display.KeyValue("当前版本", "0.1.0")
				display.KeyValue("桌面框架", "MyGo v1.0.0-beta.15 (Pure Go)")
				display.KeyValue("组件库", "ELY-Open-Source/CrychicUI v1.1.1")
				display.KeyValue("当前模式", "本地模拟集群（首条为真实本机信息）")
			})
		})
	})
}
