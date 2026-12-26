package app

import (
	"fmt"
	"net"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/display"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/auth"
	"github.com/wwiinnddyy/LanDevices/internal/remote"
)

func (a *App) localDirectEndpoint() string {
	ip := a.hostInfo.Get().LocalIP
	if ip == "" {
		ip = "127.0.0.1"
	}
	port := strings.TrimSpace(a.rcHostPort.Get())
	if port == "" {
		port = fmt.Sprintf("%d", remote.DefaultPort)
	}
	return net.JoinHostPort(ip, port)
}

func (a *App) remotePage() {
	ui.DynamicOn(a.rcConnected.Get, func(connected bool) {
		if connected {
			a.remoteViewerPane()
			return
		}
		ui.Column().BaseStyle(colBase, s.Gap(22), s.Padding(14, 0, 8, 0)).Style(fillW).Children(func() {
			a.remoteHero()
			a.remoteSummaryCards()
			a.remoteWorkspaceCard()
		})
	})
}

func (a *App) remoteHero() {
	_, supportDesc := remote.PlatformSupport()
	ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(26), s.Padding(10, 8)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(88, 88), noShrink).Style(
			s.Radius(999),
			s.Background(func() s.Color {
				if a.rcHostRunning.Get() {
					return s.Palette.Success.Alpha(0.14)
				}
				return s.Palette.Accent.Alpha(0.1)
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if a.rcHostRunning.Get() {
					return s.Palette.Success.Alpha(0.36)
				}
				return s.Palette.Accent.Alpha(0.28)
			}),
			s.TextColor(func() s.Color {
				if a.rcHostRunning.Get() {
					return s.Palette.Success
				}
				return s.Palette.Accent
			}),
		).Children(func() {
			ui.Icon(icon.Must("tv-minimal-play")).Style(s.Size(36, 36))
		})

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Text("远程协助").Style(bold, s.FontSize(kit.Rem(1.55)))
				ui.DynamicOn(a.rcHostRunning.Get, func(running bool) {
					if running {
						kit.Chip("被控服务运行中", s.Palette.Success)
					} else {
						kit.Chip("内置 QUIC · 待开启被控", s.Palette.TextMuted)
					}
				})
				kit.Chip("直连无中转", s.Palette.Accent)
			})

			kit.Muted(func() string {
				if a.rcHostRunning.Get() {
					if peer := a.rcHostPeer.Get(); peer != "" {
						return "主控端已连接：" + peer + " · TLS 1.3 加密直连"
					}
					return "正在监听 UDP " + a.rcHostAddr.Get() + " · 无需安装第三方软件"
				}
				return supportDesc + " · 单程序内置，无 Rust / 无中转"
			}).Style(s.FontSize(kit.Rem(0.88)))

			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
				button.Solid(func() string {
					if a.rcHostRunning.Get() {
						return "停止被控"
					}
					return "开启被控"
				}, a.ToggleRemoteHost)
				button.Outline("刷新验证码", a.RotateRemotePassword)
				button.CopyButton("复制直连地址", a.localDirectEndpoint, button.CopyButtonOptions{
					OnCopy: func() { a.showNotice(LogInfo, "已复制本机直连地址："+a.localDirectEndpoint()) },
				})
			})
		})
	})
}

func (a *App) remoteSummaryCards() {
	arrive := kit.Stagger()
	ui.Box().BaseStyle(rowBase, s.Gap(16)).Style(fillW).Children(func() {
		arrive(kpiCard("wifi", "本机直连地址", a.localDirectEndpoint, func() string {
			if a.rcHostRunning.Get() {
				return "QUIC / UDP 正在监听"
			}
			return "开启被控后允许直连"
		}, s.Palette.Accent))
		arrive(kpiCard("shield-check", "访问验证码", func() string {
			if !a.rcHostShowPwd.Get() {
				return "••••••"
			}
			return a.rcHostPassword.Get()
		}, func() string {
			return "6 位随机码，TLS 1.3 常量时间校验"
		}, s.Palette.Success))
		arrive(kpiCard("waypoints", "设备指纹", func() string {
			if fp := a.rcHostFP.Get(); fp != "" {
				return fp
			}
			return "待开启生成"
		}, func() string {
			return "SHA-256 证书指纹（防中间人）"
		}, s.Palette.TextMuted))
	})
}

func (a *App) remoteWorkspaceCard() {
	floatCard().Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Padding(12, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(frostedCardBorder)).Style(fillW).Children(func() {
			choice.Segments("远程协助模式", []string{"发起远控", "被控设置", "账号与说明"}, a.rcTab)
			ui.Show(func() bool { return a.rcHostRunning.Get() }, func() {
				button.CopyButton("复制验证码", func() string { return a.rcHostPassword.Get() }, button.CopyButtonOptions{
					OnCopy: func() { a.showNotice(LogInfo, "已复制本机访问验证码") },
				})
			})
		})

		ui.DynamicOn(a.rcTab.Get, func(tab string) {
			switch tab {
			case "被控设置":
				a.remoteHostSettingsPanel()
			case "账号与说明":
				a.remoteInfoPanel()
			default:
				a.remoteConnectPanel()
			}
		})
	})
}

func (a *App) remoteConnectPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(15), s.Padding(16)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("目标设备地址").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("支持 IPv4、[IPv6]:端口 或主机名").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.rcTargetAddr).Placeholder("例如：192.168.1.25 或 192.168.1.25:52888").Label("目标设备地址").Style(flexGrow)
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("访问验证码").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("对方客户端显示的 6 位验证码").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.rcTargetPwd).Placeholder("例如：Ab12Cd").Label("目标访问验证码").Style(flexGrow)
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("指纹校验（可选）").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("首次连接自动记录，填入后严格校验").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.rcTargetFP).Placeholder("XXXX-XXXX-XXXX-XXXX").Label("目标设备指纹").Style(flexGrow)
		})

		ui.Show(func() bool { return a.rcErrorMsg.Get() != "" }, func() {
			feedback.Alert(feedback.ToneWarning, "连接提示", a.rcErrorMsg.Get)
		})

		ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Padding(4, 0, 0, 0)).Style(fillW).Children(func() {
			kit.Muted("连接后直接在当前窗口内显示对方桌面并同步键鼠，全程 QUIC + TLS 1.3 直连。").Style(s.FontSize(kit.Rem(0.8)))
			ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
				ui.Show(a.rcConnecting.Get, func() {
					feedback.OrbitLoader("正在直连").Style(s.Size(18, 18))
				})
				button.Solid(func() string {
					if a.rcConnecting.Get() {
						return "连接中…"
					}
					return "立即连接"
				}, a.ConnectRemote)
			})
		})
	})
}

func (a *App) remoteHostSettingsPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(16)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("监听端口").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("UDP / QUIC 直连端口（重启被控生效）").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.rcHostPort).Placeholder("52888").Label("监听端口").Style(s.Width(140))
			ui.Box().Style(flexGrow)
			kit.Muted("显示验证码").Style(s.FontSize(kit.Rem(0.82)))
			cleanSwitch("显示验证码", a.rcHostShowPwd, nil)
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text("允许远程键鼠控制").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("关闭时对方仅可观看画面（实时生效）。").Style(s.FontSize(kit.Rem(0.78)))
			})
			cleanSwitch("允许远程键鼠控制", a.rcHostAllowCtl, a.SetRemoteAllowControl)
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text("目标帧率").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("画面静止时不占用带宽，动态时按此帧率推送。").Style(s.FontSize(kit.Rem(0.78)))
			})
			ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
				choice.ValueSlider("目标帧率", a.rcHostFPS, 8, 30, choice.ValueSliderOptions{Step: 2, Format: "%.0f FPS"})
			})
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text("画面质量").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("局域网可拉高清晰度，弱网或 VPN 建议 60–75%。").Style(s.FontSize(kit.Rem(0.78)))
			})
			ui.Box().BaseStyle(s.Width(220)).Style(noShrink).Children(func() {
				choice.ValueSlider("画面质量", a.rcHostQuality, 40, 90, choice.ValueSliderOptions{Step: 5, Format: "%.0f%%"})
			})
		})
	})
}

func (a *App) remoteInfoPanel() {
	_, supportDesc := remote.PlatformSupport()
	ui.Column().BaseStyle(colBase, s.Gap(14), s.Padding(16)).Style(fillW).Children(func() {
		display.DescriptionList(func() []display.KeyValuePair {
			authText := "未配置（本地独立直连模式）"
			switch auth.State(a.authState.Get()) {
			case auth.StateSignedOut:
				authText = "已接入 auth.lincube.top（未登录）"
			case auth.StateSigningIn:
				authText = "正在等待浏览器登录…"
			case auth.StateSignedIn:
				u := a.authUser.Get()
				name := u.Name
				if name == "" {
					name = u.Username
				}
				if name == "" {
					name = u.Email
				}
				authText = "已登录：" + name
			}
			return []display.KeyValuePair{
				{ID: "engine", Key: "远控架构", Value: "单程序内置纯 Go 引擎（无需安装第三方远控）"},
				{ID: "proto", Key: "传输与加密", Value: "QUIC + TLS 1.3 (quic-go v0.67.0) · SHA-256 指纹校验"},
				{ID: "relay", Key: "中继策略", Value: "直连无中转（局域网 / VPN / 异地组网直达）"},
				{ID: "oscap", Key: "本平台能力", Value: supportDesc},
				{ID: "codec", Key: "当前编码", Value: "JPEG 帧流（静止零流量）；后续可扩展硬件 H.264/HEVC"},
				{ID: "logto", Key: "Logto 账户", Value: authText},
			}
		})

		ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
			button.Solid("配置 Logto 账户", func() { a.activePage.Set(PageSettings) })
		})
	})
}

func (a *App) remoteViewerPane() {
	ui.Column().BaseStyle(colBase, s.Gap(12), s.Padding(8, 0, 8, 0)).Style(fillW).Children(func() {
		// Compact session toolbar
		floatCard().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Gap(12), s.Padding(10, 14)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
				kit.Chip("已连接", s.Palette.Success)
				ui.Text(func() string {
					st := a.rcStats.Get()
					if st.HostName != "" {
						return st.HostName + " · " + st.PeerAddr
					}
					return st.PeerAddr
				}).Style(bold, s.FontSize(kit.Rem(0.9)))
			})
			ui.Box().BaseStyle(rowBase, s.Gap(14)).Children(func() {
				kit.Muted(func() string {
					st := a.rcStats.Get()
					return fmt.Sprintf("%d×%d · %.1f FPS · %d ms · %.0f KB/s", st.RemoteWidth, st.RemoteHeight, st.FPS, st.RTTMs, st.KBytesPerSec)
				}).Style(s.FontSize(kit.Rem(0.8)))
				ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
					kit.Muted("控制").Style(s.FontSize(kit.Rem(0.8)))
					cleanSwitch("发送键鼠控制", a.rcSendControl, nil)
				})
				button.Outline("断开连接", a.DisconnectRemote)
			})
		})

		// Native built-in remote desktop viewport (no WebView, no external window).
		viewport := ui.Box().Focusable().Label("远程桌面画面").BaseStyle(colBase, s.Align(s.Center), s.Justify(s.Center)).Style(
			fillW,
			s.Height(560),
			s.Radius(kit.Radius(1.2)),
			s.Background(s.Hex("#0A0A0B")),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.BorderStrong),
			s.Overflow(s.Clip),
		)
		viewport.OnPointer(func(ev ui.PointerEvent) {
			b := viewport.Bounds()
			if b.W <= 0 || b.H <= 0 {
				return
			}
			nx := float64(ev.X / b.W)
			ny := float64(ev.Y / b.H)
			switch ev.Kind {
			case ui.PointerMove:
				a.SendRemoteInput(remote.InputEvent{Kind: remote.InputMove, NX: nx, NY: ny})
			case ui.PointerPress:
				a.SendRemoteInput(remote.InputEvent{Kind: remote.InputDown, NX: nx, NY: ny, Button: ev.Button})
			case ui.PointerRelease:
				a.SendRemoteInput(remote.InputEvent{Kind: remote.InputUp, NX: nx, NY: ny, Button: ev.Button})
			}
		}).OnScroll(func(ev ui.ScrollEvent) bool {
			a.SendRemoteInput(remote.InputEvent{Kind: remote.InputWheel, DX: float64(ev.DX), DY: float64(-ev.DY)})
			return true
		}).OnKey(func(ev ui.KeyEvent) bool {
			if ev.Code == ui.CodeUnknown {
				return false
			}
			a.SendRemoteInput(remote.InputEvent{Kind: remote.InputKeyDown, HIDCode: uint16(ev.Code)})
			return true
		}).OnKeyUp(func(ev ui.KeyEvent) bool {
			if ev.Code == ui.CodeUnknown {
				return false
			}
			a.SendRemoteInput(remote.InputEvent{Kind: remote.InputKeyUp, HIDCode: uint16(ev.Code)})
			return true
		}).Children(func() {
			ui.DynamicOn(func() bool { return a.rcFrame.Get() != nil }, func(has bool) {
				if !has {
					ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(8)).Children(func() {
						feedback.OrbitLoader("等待首帧画面").Style(s.Size(22, 22))
						kit.Muted("已建立直连通道，等待被控端推送首帧…").Style(s.FontSize(kit.Rem(0.84)))
					})
					return
				}
				ui.Image(func() ui.ImageSource { return a.rcFrame.Get() }).Style(filled)
			})
		})
	})
}
