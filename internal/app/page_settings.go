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

				ui.Column().BaseStyle(colBase, s.Gap(10)).Style(fillW).Children(func() {
					ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceBetween)).Style(fillW).Children(func() {
						ui.Column().BaseStyle(colBase, s.Gap(2)).Children(func() {
							ui.Text("主题色").Style(bold, s.FontSize(kit.Rem(0.92)))
							kit.Muted("内置多组配色，也可输入自定义色值实时切换。").Style(s.FontSize(kit.Rem(0.8)))
						})
						ui.DynamicOn(func() string {
							return a.accentID.Get() + "|" + a.customAccentHex.Get()
						}, func(_ string) {
							curID := a.accentID.Peek()
							if curID == "custom" {
								kit.Chip("自定义 "+a.customAccentHex.Peek(), s.Palette.Accent)
							} else {
								kit.Chip(findAccentPreset(curID).Name, s.Palette.Accent)
							}
						})
					})

					ui.DynamicOn(func() string {
						return a.accentID.Get() + "|" + a.customAccentHex.Get()
					}, func(_ string) {
						curID := a.accentID.Peek()
						ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Style(fillW).Children(func() {
							for _, preset := range accentPresets {
								pid := preset.ID
								pName := preset.Name
								active := curID == pid
								swatchCol := s.Hex(preset.LightHex)
								borderCol := s.Palette.Border
								bgCol := s.RGBA(0, 0, 0, 0)
								if active {
									borderCol = s.Palette.Accent
									bgCol = s.Palette.Accent.Alpha(0.09)
								}
								ui.ButtonBase().Label("主题色："+pName).BaseStyle(rowBase, s.Gap(7), s.Padding(6, 11, 6, 7)).Style(
									s.Radius(999),
									s.BorderWidth(1),
									s.BorderColor(borderCol),
									s.Background(bgCol),
									s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.7))),
								).OnClick(func() {
									a.SelectAccentPreset(pid)
								}).Children(func() {
									ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(18, 18), noShrink).Style(
										s.Radius(999),
										s.Background(swatchCol),
										s.TextColor(s.Hex("#FFFFFF")),
									).Children(func() {
										if active {
											ui.Icon(svgCheckMark).Style(s.Size(11, 11), noShrink)
										}
									})
									ui.Text(pName).Style(s.FontSize(kit.Rem(0.82)), single)
								})
							}
						})
					})

					ui.Box().BaseStyle(rowBase, s.Gap(10)).Style(fillW).Children(func() {
						kit.Muted("自定义色值").Style(s.FontSize(kit.Rem(0.82)), noShrink)
						ui.DynamicOn(a.accentInput.Get, func(raw string) {
							bg := s.Palette.SurfaceHover
							if _, r, g, b, err := normalizeHexColor(raw); err == nil {
								bg = s.RGB(r, g, b)
							}
							ui.Box().BaseStyle(s.Size(20, 20), noShrink).Style(
								s.Radius(999),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(s.Palette.BorderStrong),
							)
						})
						ui.TextInput(a.accentInput).Placeholder("#2563EB").Label("自定义主题色值").Style(s.Width(132))
						button.Outline("应用", a.ApplyCustomAccent)
						ui.Show(func() bool { return a.accentID.Get() != defaultAccentID }, func() {
							button.Ghost("恢复默认", func() { a.SelectAccentPreset(defaultAccentID) })
						})
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("关闭窗口时最小化到托盘").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("开启后点击关闭仍保持后台监控、外设提醒与远程在线。").Style(s.FontSize(kit.Rem(0.8)))
					})
					cleanSwitch("关闭窗口时最小化到托盘", a.closeToTray, a.SetCloseToTray)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("开机自启").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("登录系统后自动运行阑山设备。").Style(s.FontSize(kit.Rem(0.8)))
					})
					cleanSwitch("开机自启", a.autostartOn, a.SetAutostart)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("交互音效").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("开启后播放操作反馈提示音。").Style(s.FontSize(kit.Rem(0.8)))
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
								ui.Text("应用标识").Style(bold, s.FontSize(kit.Rem(0.88)))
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
			kit.CardHead("globe", "集控服务", func() {
				ui.DynamicOn(a.agentConnected.Get, func(on bool) {
					if on {
						kit.Chip("已接入", s.Palette.Success)
					} else {
						kit.Chip("本地模式", s.Palette.TextMuted)
					}
				})
			})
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
					ui.TextInput(a.agentServerURL).Placeholder("https://console.example.com").Label("集控服务地址").Style(flexGrow)
				})

				ui.DynamicOn(a.agentConnected.Get, func(connected bool) {
					if connected {
						ui.Box().BaseStyle(rowBase, s.Gap(12), s.Justify(s.SpaceBetween)).Style(fillW).Children(func() {
							kit.Muted(func() string {
								return "设备编号：" + a.agentDeviceID.Get()
							}).Style(s.FontSize(kit.Rem(0.8)))
							button.Outline("断开连接", a.DisconnectAgent)
						})
						return
					}
					ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
						ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(200), noShrink).Children(func() {
							ui.Text("接入令牌").Style(bold, s.FontSize(kit.Rem(0.92)))
							kit.Muted("在集控台「组织与权限」中生成").Style(s.FontSize(kit.Rem(0.78)))
						})
						ui.TextInput(a.agentEnrollToken).Placeholder("粘贴一次性或批次接入令牌").Label("接入令牌").Style(flexGrow)
						button.Solid(func() string {
							if a.agentBusy.Get() {
								return "接入中…"
							}
							return "接入集控"
						}, a.EnrollAgent)
					})
				})

				ui.Show(func() bool { return a.agentStatusMsg.Get() != "" }, func() {
					kit.Muted(a.agentStatusMsg.Get).Style(s.FontSize(kit.Rem(0.78)))
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("允许远程巡视").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("开启后，集控台授权成员可在巡视墙查看本机画面。").Style(s.FontSize(kit.Rem(0.8)))
					})
					cleanSwitch("允许远程巡视", a.agentAllowPatrol, a.ApplyAgentPrefs)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("允许远程操控").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("关闭后仅允许观看画面，不响应远程键鼠操作。").Style(s.FontSize(kit.Rem(0.8)))
					})
					cleanSwitch("允许远程操控", a.agentAllowControl, a.ApplyAgentPrefs)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("状态上报间隔").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("接入集控后的心跳上报周期（秒）。").Style(s.FontSize(kit.Rem(0.8)))
					})
					ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
						sl := choice.ValueSlider("状态上报间隔", a.heartbeatSec, 5, 120, choice.ValueSliderOptions{Step: 5, Format: "%.0fs"})
						sl.OnChange(a.ApplyAgentPrefs)
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("启动时自动体检").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("启动客户端后自动检测本机空间与防护项。").Style(s.FontSize(kit.Rem(0.8)))
					})
					cleanSwitch("启动时自动体检", a.autoScan, a.persistUIPrefs)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("定时巡检").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("按周期在后台自动执行本机体检并在异常时发出通知。").Style(s.FontSize(kit.Rem(0.8)))
					})
					seg := choice.Segments("定时巡检周期", []string{"关闭", "每天", "每周"}, a.scheduleMode)
					seg.OnChange(a.persistUIPrefs)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("定时安全清理").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("执行定时巡检时顺带清理安全级临时缓存。").Style(s.FontSize(kit.Rem(0.8)))
					})
					cleanSwitch("定时安全清理", a.scheduleAutoClean, a.persistUIPrefs)
				})

				ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("运维诊断包").Style(bold, s.FontSize(kit.Rem(0.92)))
						kit.Muted("打包系统信息、防火墙、启动项、软件清单、端口与近期日志。").Style(s.FontSize(kit.Rem(0.8)))
					})
					button.Outline("导出诊断包", a.ExportDiagnosticZip)
				})
			})
		})

		floatCard().Style(fillW).Children(func() {
			kit.CardHead("info", "关于阑山设备", func() {
				button.Ghost("软件与更新", func() { a.activePage.Set(PageUpdates) })
				button.CopyButton("复制环境信息", func() string {
					d := a.hostInfo.Get()
					return fmt.Sprintf("LanDevices 0.1.0 | %s | %s", d.Hostname, d.PlatformName)
				}, button.CopyButtonOptions{
					OnCopy: func() { a.showNotice(LogInfo, "已复制环境信息") },
				})
			})
			ui.Box().BaseStyle(s.Padding(14, 16)).Style(fillW).Children(func() {
				display.DescriptionList(func() []display.KeyValuePair {
					d := a.hostInfo.Get()
					mode := "本地模式"
					if a.agentConnected.Get() {
						mode = "已接入集控"
					}
					return []display.KeyValuePair{
						{ID: "name", Key: "应用名称", Value: "阑山设备"},
						{ID: "ver", Key: "当前版本", Value: "0.1.0"},
						{ID: "os", Key: "当前平台", Value: d.PlatformName},
						{ID: "mode", Key: "运行模式", Value: mode},
					}
				})
			})
		})
	})
}
