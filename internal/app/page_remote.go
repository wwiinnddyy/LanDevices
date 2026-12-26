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
	"github.com/wwiinnddyy/LanDevices/internal/p2p"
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
						kit.Chip("未开启被控", s.Palette.TextMuted)
					}
				})
				kit.Chip("加密直连", s.Palette.Accent)
			})

			kit.Muted(func() string {
				if a.rcHostRunning.Get() {
					if peer := a.rcHostPeer.Get(); peer != "" {
						return "已连接：" + peer
					}
					return "等待连接：" + a.rcHostAddr.Get()
				}
				return supportDesc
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
				button.CopyButton("复制邀请信息", a.localRemoteBundle, button.CopyButtonOptions{
					OnCopy: func() { a.showNotice(LogInfo, "已复制地址、验证码与设备指纹") },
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
				return "正在等待连接"
			}
			return "开启被控后允许连接"
		}, s.Palette.Accent))
		arrive(kpiCard("shield-check", "访问验证码", func() string {
			if !a.rcHostShowPwd.Get() {
				return "••••••"
			}
			return a.rcHostPassword.Get()
		}, func() string {
			return "6 位随机验证码"
		}, s.Palette.Success))
		arrive(kpiCard("waypoints", "设备指纹", func() string {
			if fp := a.rcHostFP.Get(); fp != "" {
				return fp
			}
			return "待开启生成"
		}, func() string {
			return "用于核对目标设备身份"
		}, s.Palette.TextMuted))
	})
}

func (a *App) remoteWorkspaceCard() {
	floatCard().Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Padding(12, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(frostedCardBorder)).Style(fillW).Children(func() {
			choice.Segments("远程协助模式", []string{"同账号设备", "手动直连", "被控设置", "账号与说明"}, a.rcTab)
			ui.Show(func() bool { return a.rcHostRunning.Get() }, func() {
				button.CopyButton("复制验证码", func() string { return a.rcHostPassword.Get() }, button.CopyButtonOptions{
					OnCopy: func() { a.showNotice(LogInfo, "已复制本机访问验证码") },
				})
			})
		})

		ui.DynamicOn(a.rcTab.Get, func(tab string) {
			switch tab {
			case "手动直连":
				a.remoteConnectPanel()
			case "被控设置":
				a.remoteHostSettingsPanel()
			case "账号与说明":
				a.remoteInfoPanel()
			default:
				a.remoteAccountPeersPanel()
			}
		})
	})
}

func peerOSLabel(osName string) string {
	switch strings.ToLower(osName) {
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	case "darwin":
		return "macOS"
	default:
		if osName == "" {
			return "未知系统"
		}
		return osName
	}
}

func (a *App) peerNetworkHint(peer p2p.PeerDevice) string {
	myIP := a.hostInfo.Peek().LocalIP
	if myIP != "" {
		myPrefix, _, ok1 := strings.Cut(myIP, ".")
		for _, la := range peer.LANAddrs {
			host, _, err := net.SplitHostPort(la)
			if err != nil {
				continue
			}
			if strings.HasPrefix(host, "192.168.") || strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "172.") {
				pPrefix, _, ok2 := strings.Cut(host, ".")
				if ok1 && ok2 && myPrefix == pPrefix && peer.PublicIP == "" {
					return "局域网直连"
				}
				if i := strings.LastIndex(myIP, "."); i > 0 && strings.HasPrefix(host, myIP[:i+1]) {
					return "局域网直连"
				}
			}
		}
	}
	return "跨网穿透"
}

func (a *App) remoteAccountPeersPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(15), s.Padding(16)).Style(fillW).Children(func() {
		ui.DynamicOn(func() string {
			return a.authState.Get() + "|" + a.authUser.Get().ID
		}, func(_ string) {
			if auth.State(a.authState.Peek()) != auth.StateSignedIn {
				ui.Box().BaseStyle(rowBase, s.Gap(14), s.Padding(14, 16)).Style(
					fillW,
					s.Radius(kit.Radius(1.0)),
					s.Background(s.Palette.Surface.Alpha(0.7)),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
				).Children(func() {
					iconTile("user-round-key", s.Palette.Accent)
					ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
						ui.Text("绑定灵方账号后自动发现设备").Style(bold, s.FontSize(kit.Rem(0.94)))
						kit.Muted("在其他电脑登录同一个灵方账号，即可自动列出在线设备并直接发起远程连接，无需输入地址和验证码。").Style(s.FontSize(kit.Rem(0.8)))
					})
					button.Outline("账号设置", func() { a.activePage.Set(PageSettings) })
					button.Solid("立即登录", a.SignInLogto)
				})
				return
			}

			// Signed-in account binding & discovery server controls
			ui.Column().BaseStyle(colBase, s.Gap(12)).Style(fillW).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Justify(s.SpaceBetween)).Style(fillW).Children(func() {
					ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
						ui.DynamicOn(func() string {
							return fmt.Sprintf("%v|%d", a.p2pConnected.Get(), len(a.p2pPeers.Get()))
						}, func(_ string) {
							if a.p2pConnected.Peek() {
								kit.Chip(fmt.Sprintf("已绑定 · 在线 %d 台", len(a.p2pPeers.Peek())), s.Palette.Success)
							} else {
								kit.Chip("未连接发现服务", s.Palette.TextMuted)
							}
						})
						ui.Show(func() bool { return a.p2pStatusMsg.Get() != "" }, func() {
							kit.Muted(a.p2pStatusMsg.Get).Style(s.FontSize(kit.Rem(0.78)))
						})
					})
					ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
						kit.Muted("允许同账号连接本机").Style(s.FontSize(kit.Rem(0.8)))
						cleanSwitch("允许同账号连接本机", a.p2pAllowRemote, a.ApplyP2PAllowRemote)
						button.Outline("刷新列表", a.RefreshP2PPeers)
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(10)).Style(fillW).Children(func() {
					kit.Muted("发现服务地址").Style(s.FontSize(kit.Rem(0.82)), noShrink)
					ui.TextInput(a.p2pServerURL).Placeholder("例如：https://console.example.com（留空复用集控地址）").Label("设备发现服务地址").Style(flexGrow)
					button.Solid("保存并连接", a.StartP2PDiscovery)
				})

				ui.Show(func() bool { return a.rcErrorMsg.Get() != "" }, func() {
					feedback.Alert(feedback.ToneWarning, "连接提示", a.rcErrorMsg.Get)
				})

				ui.DynamicOn(func() string {
					peers := a.p2pPeers.Get()
					return fmt.Sprintf("%v|%s|%d|%v", a.p2pConnected.Get(), a.p2pDialingID.Get(), len(peers), peers)
				}, func(_ string) {
					peers := a.p2pPeers.Peek()
					dialID := a.p2pDialingID.Peek()
					if !a.p2pConnected.Peek() {
						ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(16)).Style(
							fillW,
							s.Radius(kit.Radius(1.0)),
							s.Background(s.Palette.Surface.Alpha(0.55)),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
						).Children(func() {
							iconTile("waypoints", s.Palette.TextMuted)
							ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
								ui.Text("等待接入设备发现服务").Style(bold, s.FontSize(kit.Rem(0.9)))
								kit.Muted("填写并连接自建的设备发现服务地址后，这里会实时列出同一账号下的在线设备。").Style(s.FontSize(kit.Rem(0.8)))
							})
						})
						return
					}
					if len(peers) == 0 {
						ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(16)).Style(
							fillW,
							s.Radius(kit.Radius(1.0)),
							s.Background(s.Palette.Surface.Alpha(0.55)),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Border),
						).Children(func() {
							iconTile("monitor", s.Palette.Accent)
							ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
								ui.Text("暂未发现其他在线设备").Style(bold, s.FontSize(kit.Rem(0.9)))
								kit.Muted("请在另一台电脑登录同一个灵方账号并接入同一发现服务，设备会自动出现在此处。").Style(s.FontSize(kit.Rem(0.8)))
							})
						})
						return
					}
					ui.Column().BaseStyle(colBase, s.Gap(8)).Style(fillW).Children(func() {
						for _, peer := range peers {
							target := peer
							netHint := a.peerNetworkHint(target)
							ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 14)).Style(
								fillW,
								s.Radius(kit.Radius(0.95)),
								s.Background(s.Palette.Surface.Alpha(0.68)),
								s.BorderWidth(1),
								s.BorderColor(s.Palette.Border),
							).Children(func() {
								iconTile("monitor", s.Palette.Accent)
								ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
									ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
										ui.Text(target.DeviceName).Style(bold, s.FontSize(kit.Rem(0.9)), single)
										kit.Chip(peerOSLabel(target.OS), s.Palette.TextMuted)
										kit.Chip(netHint, s.Palette.Accent)
									})
									sub := "允许同账号免密直连"
									if !target.AllowRemote {
										sub = "对方已关闭同账号免密直连"
									} else if target.PublicIP != "" {
										sub = "在线 · " + target.PublicIP
									}
									kit.Muted(sub).Style(s.FontSize(kit.Rem(0.76)), single)
								})
								btnLabel := "远程连接"
								if dialID == target.DeviceID {
									btnLabel = "正在穿透…"
								}
								if target.AllowRemote {
									button.Solid(btnLabel, func() { a.ConnectP2PPeer(target) })
								} else {
									button.Outline("未开放连接", func() { a.ConnectP2PPeer(target) })
								}
							})
						}
					})
				})
			})
		})

		kit.Muted("画面经加密点对点直连传输，不经服务器中转；若双方均处于严格受限网络下穿透失败，后续可接入中继服务兜底。").Style(s.FontSize(kit.Rem(0.76)))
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
			kit.Muted("连接后可直接查看对方桌面并协同操作，数据全程加密直连。").Style(s.FontSize(kit.Rem(0.8)))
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

		ui.Show(func() bool { return len(a.rcHistory.Get()) > 0 }, func() {
			ui.Column().BaseStyle(colBase, s.Gap(8), s.Padding(12, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Style(fillW).Children(func() {
				kit.Muted("最近连接").Style(bold, s.FontSize(kit.Rem(0.8)))
				ui.DynamicOn(func() string {
					items := a.rcHistory.Get()
					return fmt.Sprintf("%d|%v", len(items), items)
				}, func(_ string) {
					ui.Column().BaseStyle(colBase, s.Gap(6)).Style(fillW).Children(func() {
						for _, h := range a.rcHistory.Peek() {
							entry := h
							ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(8, 12)).Style(
								fillW,
								s.Radius(kit.Radius(0.85)),
								s.Background(s.Palette.Surface.Alpha(0.65)),
								s.BorderWidth(1),
								s.BorderColor(s.Palette.Border),
							).Children(func() {
								ui.Icon(icon.Must("monitor")).Style(iconSm, s.TextColor(s.Palette.Accent))
								ui.Column().BaseStyle(colBase, s.Gap(1)).Style(flexGrow).Children(func() {
									label := entry.Addr
									if entry.HostName != "" {
										label = entry.HostName + " · " + entry.Addr
									}
									ui.Text(label).Style(bold, s.FontSize(kit.Rem(0.84)), single)
									if entry.Fingerprint != "" {
										kit.Muted("指纹：" + entry.Fingerprint).Style(s.FontSize(kit.Rem(0.72)), single)
									}
								})
								kit.Muted(entry.LastAt).Style(s.FontSize(kit.Rem(0.74)), noShrink)
								button.Soft("填入", func() { a.ApplyRemoteHistory(entry) })
								button.Ghost("移除", func() { a.RemoveRemoteHistory(entry.Addr) })
							})
						}
					})
				})
			})
		})
	})
}

func (a *App) remoteHostSettingsPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(16)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("监听端口").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("重启被控服务后生效").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.rcHostPort).Placeholder("52888").Label("监听端口").Style(s.Width(140))
			ui.Box().Style(flexGrow)
			kit.Muted("显示验证码").Style(s.FontSize(kit.Rem(0.82)))
			cleanSwitch("显示验证码", a.rcHostShowPwd, nil)
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("穿透探测地址（可选）").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("留空自动选用内置可用节点").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.p2pSTUNServer).Placeholder("host:3478（留空自动探测）").Label("穿透探测地址").Style(flexGrow)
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
			authText := "未登录（本地独立模式）"
			switch auth.State(a.authState.Get()) {
			case auth.StateSignedOut:
				authText = "未登录"
			case auth.StateSigningIn:
				authText = "正在登录…"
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
				{ID: "mode", Key: "连接方式", Value: "点对点加密直连（不经中转）"},
				{ID: "verify", Key: "身份核验", Value: "访问验证码与设备指纹双重校验"},
				{ID: "oscap", Key: "本机能力", Value: supportDesc},
				{ID: "account", Key: "灵方账号", Value: authText},
			}
		})

		ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
			button.Solid("管理账号", func() { a.activePage.Set(PageSettings) })
		})
	})
}

func (a *App) remoteViewerPane() {
	ui.Column().BaseStyle(colBase, s.Gap(12), s.Padding(8, 0, 8, 0)).Style(fillW).Children(func() {
		// Compact session toolbar
		floatCard().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Gap(12), s.Padding(10, 14)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
				kit.Chip("已连接", s.Palette.Success)
				ui.Show(func() bool { return a.rcConnMode.Get() != "" }, func() {
					kit.Chip(a.rcConnMode.Get, s.Palette.Accent)
				})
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
				button.Ghost("同步剪贴板", a.SendRemoteClipboard)
				button.Ghost("发送文件", a.SendRemoteFileDialog)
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
