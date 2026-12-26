package app

import (
	"fmt"
	"net"
	"runtime"
	"strconv"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/display"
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
	return net.JoinHostPort(ip, strconv.Itoa(remote.DefaultDirectPort))
}

func (a *App) remotePage() {
	ui.Column().BaseStyle(colBase, s.Gap(22), s.Padding(14, 0, 8, 0)).Style(fillW).Children(func() {
		a.remoteHero()
		a.remoteSummaryCards()
		a.remoteWorkspaceCard()
	})
}

func (a *App) remoteHero() {
	ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(26), s.Padding(10, 8)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(88, 88), noShrink).Style(
			s.Radius(999),
			s.Background(func() s.Color {
				if a.remoteDet.Get().Found {
					return s.Palette.Accent.Alpha(0.14)
				}
				return s.Palette.SurfaceHover
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if a.remoteDet.Get().Found {
					return s.Palette.Accent.Alpha(0.36)
				}
				return s.Palette.BorderStrong
			}),
			s.TextColor(func() s.Color {
				if a.remoteDet.Get().Found {
					return s.Palette.Accent
				}
				return s.Palette.TextMuted
			}),
		).Children(func() {
			ui.Icon(icon.Must("tv-minimal-play")).Style(s.Size(36, 36))
		})

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Text("远程协助").Style(bold, s.FontSize(kit.Rem(1.55)))
				ui.DynamicOn(func() bool { return a.remoteDet.Get().Found }, func(found bool) {
					if found {
						kit.Chip("CrossDesk 已就绪", s.Palette.Success)
					} else {
						kit.Chip("待放置 CrossDesk sidecar", s.Palette.Warning)
					}
				})
				kit.Chip("无中转直连模式", s.Palette.Accent)
			})

			kit.Muted(func() string {
				det := a.remoteDet.Get()
				if det.Found {
					return fmt.Sprintf("后端：%s（%s）· %s · 暂不启用中转（TURN: off）", remote.BackendName, det.Source, det.BinaryPath)
				}
				return fmt.Sprintf("基于开源 %s（独立进程 sidecar，无 Rust）· 基线版本 %s", remote.BackendName, remote.LatestReleaseTag)
			}).Style(s.FontSize(kit.Rem(0.88)))

			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
				button.Solid("启动 CrossDesk", a.LaunchRemoteHost)
				button.Outline("关闭中转", a.DisableRemoteRelay)
				button.RefreshButton("检测状态", a.remoteRefreshing.Get, func() {
					a.DetectRemote(true)
					if a.remoteDet.Peek().Found {
						a.RefreshRemoteStatus()
					}
				})
			})
		})
	})
}

func (a *App) remoteSummaryCards() {
	arrive := kit.Stagger()
	ui.Box().BaseStyle(rowBase, s.Gap(16)).Style(fillW).Children(func() {
		arrive(kpiCard("wifi", "本机直连地址", a.localDirectEndpoint, func() string {
			return "默认端口 TCP/UDP 52888"
		}, s.Palette.Accent))
		arrive(kpiCard("unplug", "中继策略", func() string {
			st := a.remoteStatus.Get()
			if a.remoteStatusOK.Get() && st.TurnMode != "" {
				if st.TurnMode == remote.TurnOff {
					return "已关闭 (off)"
				}
				return string(st.TurnMode)
			}
			cfg := a.remoteDet.Get().Settings
			if cfg.HasConfig && cfg.TurnMode != "" {
				if cfg.TurnMode == remote.TurnOff {
					return "已关闭 (off)"
				}
				return string(cfg.TurnMode)
			}
			return "默认关闭"
		}, func() string {
			return "暂不走中转，优先局域网 / VPN 直连"
		}, s.Palette.Success))
		arrive(kpiCard("waypoints", "设备 ID", func() string {
			if a.remoteStatusOK.Get() && a.remoteStatus.Get().DeviceID != "" {
				return a.remoteStatus.Get().DeviceID
			}
			if a.remoteDet.Get().Found {
				return "待查询"
			}
			return "未接入"
		}, func() string {
			if a.remoteStatusOK.Get() {
				st := a.remoteStatus.Get()
				if st.Online {
					return "信令在线 · " + st.Mode
				}
				return "未连信令 · " + st.Mode
			}
			return "ID 仅在接入信令服务后使用"
		}, s.Palette.TextMuted))
	})
}

func (a *App) remoteWorkspaceCard() {
	floatCard().Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceBetween), s.Padding(12, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(frostedCardBorder)).Style(fillW).Children(func() {
			choice.Segments("远程协助模式", []string{"IP 直连", "ID 管理", "账号与部署"}, a.remoteTab)
			button.CopyButton("复制直连地址", a.localDirectEndpoint, button.CopyButtonOptions{
				OnCopy: func() { a.showNotice(LogInfo, "已复制本机直连地址："+a.localDirectEndpoint()) },
			})
		})

		ui.DynamicOn(a.remoteTab.Get, func(tab string) {
			switch tab {
			case "ID 管理":
				a.remoteIDPanel()
			case "账号与部署":
				a.remoteDeployPanel()
			default:
				a.remoteDirectPanel()
			}
		})
	})
}

func (a *App) remoteDirectPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(16)).Style(fillW).Children(func() {
		// Peer target validation / preparation row.
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("目标设备地址").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("支持 IPv4、[IPv6]:端口 或 .local").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.remotePeerAddr).Placeholder("例如：192.168.1.25 或 mini.local").Label("目标设备地址").Style(flexGrow)
			button.Outline("校验地址", a.ValidateRemotePeer)
			button.Solid("打开 CrossDesk", a.LaunchRemoteHost)
		})

		ui.Show(func() bool { return a.remotePeerResult.Get() != "" }, func() {
			kit.Muted(a.remotePeerResult.Get).Style(s.FontSize(kit.Rem(0.82)))
		})

		// Custom sidecar binary path row.
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("CrossDesk 路径").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("留空自动检索 sidecar 与系统目录").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.remoteCustomPath).Placeholder(sidecarPlaceholder()).Label("CrossDesk 可执行文件路径").Style(flexGrow)
			button.Outline("重新检测", func() { a.DetectRemote(true) })
		})

		// Optional Linux headless launch toggle.
		if runtime.GOOS == "linux" {
			ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
				ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
					ui.Text("Linux 无头模式（--headless）").Style(bold, s.FontSize(kit.Rem(0.92)))
					kit.Muted("无图形桌面或 SSH 环境下自动复用 X11 / Xvfb。").Style(s.FontSize(kit.Rem(0.78)))
				})
				cleanSwitch("Linux 无头模式", a.remoteHeadless, nil)
			})
		}

		// Direct IP checklist card.
		ui.Box().BaseStyle(colBase, s.Gap(6), s.Padding(12, 14)).Style(
			fillW,
			s.Radius(kit.Radius(1.0)),
			s.Background(s.Palette.Surface.Alpha(0.75)),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Text("无中转 IP 直连使用说明").Style(bold, s.FontSize(kit.Rem(0.86)))
			kit.Muted("1. 将官方 CrossDesk 便携版或安装包放置于 sidecar/crossdesk 目录（或指定上方路径）。").Style(s.FontSize(kit.Rem(0.8)))
			kit.Muted("2. 在 CrossDesk「设置 → 常规 → 网络连接」中开启「IP 直连」并放行 TCP/UDP 52888 端口。").Style(s.FontSize(kit.Rem(0.8)))
			kit.Muted("3. IP 直连强制加密且独立于 ID 密码，不经过任何云端或中继服务器。").Style(s.FontSize(kit.Rem(0.8)))
		})
	})
}

func (a *App) remoteIDPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(16)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("中继策略（TURN）").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("当前阶段推荐保持 off 关闭中转").Style(s.FontSize(kit.Rem(0.76)))
			})
			choice.Segments("TURN 中继策略", []string{"off", "auto", "udp", "tcp", "relay"}, a.remoteTurnMode)
			ui.Box().Style(flexGrow)
			button.Outline("应用策略", func() { a.ApplyRemoteTurnMode(a.remoteTurnMode.Peek()) })
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("ID 连接密码").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("6 位字母/数字，经标准输入传递").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.remoteNewPwd).Placeholder("例如：Ab12Cd").Label("ID 连接密码").Style(flexGrow)
			button.Ghost("随机生成", a.GenerateRemotePassword)
			button.Outline("写入密码", a.ApplyRemotePassword)
		})

		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(s.Width(190), noShrink).Children(func() {
				ui.Text("自建信令服务器").Style(bold, s.FontSize(kit.Rem(0.92)))
				kit.Muted("格式 host:port[/path] 或 public").Style(s.FontSize(kit.Rem(0.76)))
			})
			ui.TextInput(a.remoteServerInput).Placeholder("rd.example.com:443/team").Label("自建信令服务器").Style(flexGrow)
			button.Outline("切换服务器", a.ApplyRemoteServer)
		})

		ui.Show(func() bool { return a.remoteServiceMsg.Get() != "" }, func() {
			kit.Muted(a.remoteServiceMsg.Get).Style(s.FontSize(kit.Rem(0.8)))
		})
	})
}

func (a *App) remoteDeployPanel() {
	ui.Column().BaseStyle(colBase, s.Gap(14), s.Padding(16)).Style(fillW).Children(func() {
		display.DescriptionList(func() []display.KeyValuePair {
			det := a.remoteDet.Get()
			binText := "未检测到"
			if det.Found {
				binText = det.BinaryPath
			}
			cfgText := "未找到 config.ini"
			if det.ConfigPath != "" {
				cfgText = det.ConfigPath
			}
			authText := "未配置（本地独立模式）"
			switch auth.State(a.authState.Get()) {
			case auth.StateSignedOut:
				authText = "已填配置 · 待接 OIDC 登录回调"
			case auth.StateSignedIn:
				authText = "已登录"
			}
			return []display.KeyValuePair{
				{ID: "engine", Key: "远控引擎", Value: remote.BackendName + "（C++ / MiniRTC，GPL-3.0 独立 sidecar）"},
				{ID: "baseline", Key: "验证基线", Value: remote.LatestReleaseTag},
				{ID: "bin", Key: "当前路径", Value: binText},
				{ID: "cfg", Key: "配置文件", Value: cfgText},
				{ID: "relay", Key: "中继策略", Value: "默认 off（暂不走中转）"},
				{ID: "logto", Key: "Logto 账户", Value: authText},
			}
		})

		ui.Box().BaseStyle(rowBase, s.Gap(10)).Children(func() {
			button.Solid("配置 Logto 账户", func() { a.activePage.Set(PageSettings) })
			button.CopyButton("复制官方下载页", func() string { return remote.ReleasesURL }, button.CopyButtonOptions{
				OnCopy: func() { a.showNotice(LogInfo, "已复制 CrossDesk Releases 地址") },
			})
		})
	})
}

func sidecarPlaceholder() string {
	switch runtime.GOOS {
	case "windows":
		return `例如：C:\Apps\CrossDesk\CrossDesk.exe`
	case "linux":
		return "例如：/opt/crossdesk/crossdesk"
	default:
		return "输入 CrossDesk 可执行文件完整路径"
	}
}
