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
			kit.CardHead("user-round-key", "灵方账号", func() {
				ui.DynamicOn(a.authState.Get, func(st string) {
					switch auth.State(st) {
					case auth.StateSignedIn:
						kit.Chip("已登录", s.Palette.Success)
					case auth.StateSigningIn:
						kit.Chip("正在登录…", s.Palette.Accent)
					case auth.StateSignedOut:
						kit.Chip("未登录", s.Palette.TextMuted)
					case auth.StateError:
						kit.Chip("登录异常", s.Palette.Warning)
					default:
						kit.Chip("未配置", s.Palette.TextMuted)
					}
				})
			})
			ui.Column().BaseStyle(colBase, s.Gap(14), s.Padding(16)).Style(fillW).Children(func() {
				ui.DynamicOn(func() string {
					u := a.authUser.Get()
					return a.authState.Get() + "|" + u.ID + "|" + u.Name + "|" + u.Email
				}, func(_ string) {
					st := a.authState.Peek()
					if auth.State(st) == auth.StateSignedIn {
						u := a.authUser.Peek()
						displayName := u.Name
						if displayName == "" {
							displayName = u.Username
						}
						if displayName == "" {
							displayName = u.Email
						}
						if displayName == "" {
							displayName = u.ID
						}
						initial := "?"
						for _, r := range displayName {
							initial = string(r)
							break
						}
						ui.Box().BaseStyle(rowBase, s.Gap(14), s.Padding(12, 14)).Style(
							fillW,
							s.Radius(kit.Radius(1.0)),
							s.Background(s.Palette.Surface.Alpha(0.75)),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
						).Children(func() {
							ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(42, 42), noShrink).Style(
								s.Radius(999),
								s.Background(s.Palette.Accent.Alpha(0.16)),
								s.TextColor(s.Palette.Accent),
							).Children(func() {
								ui.Text(initial).Style(bold, s.FontSize(kit.Rem(1.1)))
							})
							ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
								ui.Text(displayName).Style(bold, s.FontSize(kit.Rem(0.96)))
								sub := u.Email
								if sub == "" {
									sub = "ID: " + u.ID
								} else if u.Username != "" && u.Username != displayName {
									sub = u.Username + " · " + u.Email
								}
								kit.Muted(sub).Style(s.FontSize(kit.Rem(0.8)))
							})
							button.Outline("刷新资料", a.RefreshLogtoSession)
							button.Ghost("退出登录", a.SignOutLogto)
						})
						return
					}

					ui.Box().BaseStyle(rowBase, s.Gap(14)).Style(fillW).Children(func() {
						ui.Column().BaseStyle(colBase, s.Gap(3)).Style(flexGrow).Children(func() {
							ui.Text("登录你的灵方账号").Style(bold, s.FontSize(kit.Rem(0.95)))
							kit.Muted("支持邮箱、用户名、Passkey 及第三方快捷登录，登录后同步账号资料。").Style(s.FontSize(kit.Rem(0.8)))
						})
						button.Ghost(func() string {
							if a.authShowAdv.Get() {
								return "收起高级"
							}
							return "高级设置"
						}, func() { a.authShowAdv.Set(!a.authShowAdv.Peek()) })
						button.Solid(func() string {
							if auth.State(a.authState.Get()) == auth.StateSigningIn {
								return "取消登录"
							}
							return "立即登录"
						}, a.SignInLogto)
					})
				})

				ui.Show(func() bool {
					return auth.State(a.authState.Get()) != auth.StateSignedIn && a.authShowAdv.Get()
				}, func() {
					ui.Column().BaseStyle(colBase, s.Gap(12), s.Padding(12, 14)).Style(
						fillW,
						s.Radius(kit.Radius(1.0)),
						s.Background(s.Palette.Surface.Alpha(0.65)),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Border),
					).Children(func() {
						ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
							ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(170), noShrink).Children(func() {
								ui.Text("认证服务地址").Style(bold, s.FontSize(kit.Rem(0.88)))
							})
							ui.TextInput(a.logtoEndpoint).Placeholder(auth.DefaultEndpoint).Label("认证服务地址").Style(flexGrow)
						})

						ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
							ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(170), noShrink).Children(func() {
								ui.Text("应用标识 (App ID)").Style(bold, s.FontSize(kit.Rem(0.88)))
							})
							ui.TextInput(a.logtoAppID).Placeholder(auth.DefaultAppID).Label("应用标识").Style(flexGrow)
						})

						ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
							ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(170), noShrink).Children(func() {
								ui.Text("回调地址").Style(bold, s.FontSize(kit.Rem(0.88)))
							})
							ui.TextInput(a.logtoRedirect).Placeholder(auth.DefaultRedirectURI).Label("回调地址").Style(flexGrow)
						})

						ui.Box().BaseStyle(rowBase, s.Justify(s.End)).Style(fillW).Children(func() {
							button.Outline("校验配置", a.ApplyLogtoConfig)
						})
					})
				})

				ui.Show(func() bool { return a.logtoStatusMsg.Get() != "" }, func() {
					kit.Muted(a.logtoStatusMsg.Get).Style(s.FontSize(kit.Rem(0.78)))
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
