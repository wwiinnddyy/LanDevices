package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/auth"
)

func (a *App) settingsPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16)).Style(fillW, s.MaxWidth(840), s.AlignSelf(s.Center)).Children(func() {
		floatCard().Style(fillW).Children(func() {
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
					cleanSwitch("交互音效开关", a.soundEnabled, a.ApplySound)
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

		floatCard().Style(fillW).Children(func() {
			kit.CardHead("user-round-key", "Logto 账户（OIDC 接口已预留）", func() {
				ui.DynamicOn(a.authState.Get, func(st string) {
					switch auth.State(st) {
					case auth.StateSignedOut:
						kit.Chip("配置已就绪 · 待接回调", s.Palette.Accent)
					case auth.StateSignedIn:
						kit.Chip("已登录", s.Palette.Success)
					default:
						kit.Chip("未配置", s.Palette.TextMuted)
					}
				})
			})
			ui.Column().BaseStyle(colBase, s.Gap(14), s.Padding(16)).Style(fillW).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(200), noShrink).Children(func() {
						ui.Text("Logto 域名").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("HTTPS 地址（本机调试支持 localhost）").Style(s.FontSize(kit.Rem(0.78)))
					})
					ui.TextInput(a.logtoEndpoint).Placeholder("https://auth.example.com").Label("Logto 域名").Style(flexGrow)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(200), noShrink).Children(func() {
						ui.Text("App ID").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("Logto Native App 客户端标识").Style(s.FontSize(kit.Rem(0.78)))
					})
					ui.TextInput(a.logtoAppID).Placeholder("填入 Logto Native App ID").Label("Logto App ID").Style(flexGrow)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(200), noShrink).Children(func() {
						ui.Text("回调地址").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("桌面端 PKCE 回环或自定义协议").Style(s.FontSize(kit.Rem(0.78)))
					})
					ui.TextInput(a.logtoRedirect).Placeholder(auth.DefaultRedirectURI).Label("Logto 回调地址").Style(flexGrow)
				})

				ui.Show(func() bool { return a.logtoStatusMsg.Get() != "" }, func() {
					kit.Muted(a.logtoStatusMsg.Get).Style(s.FontSize(kit.Rem(0.78)))
				})

				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Justify(s.End)).Style(fillW).Children(func() {
					button.Outline("校验配置", a.ApplyLogtoConfig)
					button.Solid("登录 Logto", a.SignInLogto)
				})
			})
		})

		floatCard().Style(fillW).Children(func() {
			kit.CardHead("globe", "集控服务端接入（客户端预留）", nil)
			ui.Column().BaseStyle(colBase, s.Gap(14), s.Padding(16)).Style(fillW).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(200), noShrink).Children(func() {
						ui.Text("设备备注名").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("接入集控后展示的名称").Style(s.FontSize(kit.Rem(0.78)))
					})
					ui.TextInput(a.deviceAlias).Placeholder("例如：教室-A301-主控台").Label("设备备注名").Style(flexGrow)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(200), noShrink).Children(func() {
						ui.Text("集控服务地址").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("留空时保持本地独立模式").Style(s.FontSize(kit.Rem(0.78)))
					})
					ui.TextInput(a.serverURL).Placeholder("https://console.example.com").Label("集控服务地址").Style(flexGrow)
					button.Outline("申请接入", func() {
						a.showNotice(LogInfo, "集控服务端尚未上线，当前保持本地独立客户端模式")
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("状态上报间隔").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("接入集控后的心跳上报周期（秒）。").Style(s.FontSize(kit.Rem(0.8)))
					})
					ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
						choice.ValueSlider("状态上报间隔", a.heartbeatSec, 5, 120, choice.ValueSliderOptions{Step: 5, Format: "%.0fs"})
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("启动时自动体检").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("启动客户端后自动检测本机空间与防护项。").Style(s.FontSize(kit.Rem(0.8)))
					})
					cleanSwitch("启动时自动体检", a.autoScan, nil)
				})
			})
		})

		floatCard().Style(fillW).Children(func() {
			kit.CardHead("info", "关于阑山设备客户端", func() {
				button.Ghost("软件与更新", func() { a.activePage.Set(PageUpdates) })
				button.CopyButton("复制环境信息", func() string {
					d := a.hostInfo.Get()
					return fmt.Sprintf("LanDevices 0.1.0 | %s | %s | %s", d.Hostname, d.PlatformName, d.GoVersion)
				}, button.CopyButtonOptions{
					OnCopy: func() { a.showNotice(LogInfo, "已复制客户端环境信息") },
				})
			})
			ui.Box().BaseStyle(s.Padding(14, 16)).Style(fillW).Children(func() {
				display.DescriptionList(func() []display.KeyValuePair {
					d := a.hostInfo.Get()
					return []display.KeyValuePair{
						{ID: "name", Key: "应用名称", Value: "阑山设备 (LanDevices) 客户端"},
						{ID: "ver", Key: "当前版本", Value: "0.1.0"},
						{ID: "os", Key: "当前平台", Value: d.PlatformName},
						{ID: "fw", Key: "桌面框架", Value: "MyGo v1.0.0-beta.15 (Pure Go)"},
						{ID: "ui", Key: "组件库", Value: "ELY-Open-Source/CrychicUI v1.1.1"},
						{ID: "mode", Key: "运行模式", Value: "本地独立模式（垃圾清理与本机信息为真实实现）"},
					}
				})
			})
		})
	})
}
