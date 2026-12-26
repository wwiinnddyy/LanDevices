package app

import (
	"fmt"
	"runtime"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func avEngineMeta() (name, detail string) {
	switch runtime.GOOS {
	case "windows":
		return "Microsoft Defender", "Windows 端计划接入原生 Defender（界面预览）"
	case "linux":
		return "zav (Zig)", "Linux 端计划内置 Zig zav 引擎（界面预览）"
	default:
		return "待平台适配", "按目标系统独立集成杀毒引擎（界面预览）"
	}
}

func (a *App) antivirusPage() {
	engineName, engineDetail := avEngineMeta()

	ui.Column().BaseStyle(colBase, s.Gap(22), s.Padding(14, 0, 8, 0)).Style(fillW).Children(func() {
		// Open Hero directly on the architectural backdrop.
		ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(26), s.Padding(10, 8)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(colBase, s.Align(s.Center), s.Justify(s.Center), s.Size(104, 104), noShrink).Children(func() {
				ui.DynamicOn(a.avPhase.Get, func(phase string) {
					switch phase {
					case "scanning":
						ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(6)).Children(func() {
							feedback.ProgressRing("查杀进度", a.avProgress.Get, feedback.ProgressRingOptions{Format: "%.0f%%"}).Style(s.Size(76, 76))
							ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
								feedback.OrbitLoader("正在查杀").Style(s.Size(14, 14))
								kit.Muted("查杀中").Style(s.FontSize(kit.Rem(0.74)))
							})
						})
					case "clean":
						ui.Column().BaseStyle(colBase, s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(76, 76)).Style(
								s.Radius(999),
								s.Background(s.Palette.Success.Alpha(0.12)),
								s.TextColor(s.Palette.Success),
							).Children(func() {
								ui.Icon(icon.Must("shield-check")).Style(s.Size(36, 36))
							})
							kit.Muted("未发现威胁").Style(s.FontSize(kit.Rem(0.74)))
						})
					default:
						ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(80, 80)).Style(
							s.Radius(999),
							s.Background(s.Palette.Accent.Alpha(0.1)),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Accent.Alpha(0.26)),
							s.TextColor(s.Palette.Accent),
						).Children(func() {
							ui.Icon(icon.Must("scan-search")).Style(s.Size(34, 34))
						})
					}
				})
			})

			ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
					ui.Text(func() string {
						switch a.avPhase.Get() {
						case "scanning":
							return "正在执行查杀演示…"
						case "clean":
							return "扫描完成，未发现威胁"
						default:
							return "病毒查杀"
						}
					}).Style(bold, s.FontSize(kit.Rem(1.55)))
					kit.Chip("界面预览 · 待接后端", s.Palette.TextMuted)
				})

				kit.Muted(func() string {
					if a.avPhase.Get() == "scanning" {
						return a.avStage.Get()
					}
					return engineDetail
				}).Style(s.FontSize(kit.Rem(0.9)))

				ui.Show(func() bool { return a.avPhase.Get() == "scanning" }, func() {
					ui.Box().Style(fillW, s.MaxWidth(480)).Children(func() {
						feedback.ProgressBar("查杀进度条", a.avProgress.Get)
					})
				})

				ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
					button.Solid(func() string {
						if a.avPhase.Get() == "scanning" {
							return "停止查杀"
						}
						return "快速扫描"
					}, func() { a.StartAVPreviewScan("快速扫描") })
					button.Outline("全盘扫描", func() { a.StartAVPreviewScan("全盘扫描") })
					button.Ghost("自定义路径", func() {
						a.showNotice(LogInfo, "自定义路径扫描将在接入平台杀毒后端后启用")
					})
				})
			})
		})

		// 3 clean frosted KPI summary cards.
		arrive := kit.Stagger()
		ui.Box().BaseStyle(rowBase, s.Gap(16)).Style(fillW).Children(func() {
			arrive(kpiCard("shield", "目标引擎", func() string { return engineName }, func() string { return "待接入实际后端" }, s.Palette.Accent))
			arrive(kpiCard("database", "特征库版本", func() string { return "待同步" }, func() string { return "支持按平台独立更新" }, s.Palette.TextMuted))
			arrive(kpiCard("archive", "隔离区", func() string { return "0 项" }, func() string {
				if t := a.avLastScan.Get(); t != "" {
					return "上次扫描：" + t
				}
				return "暂无隔离文件"
			}, s.Palette.Success))
		})

		// Clean tabbed results/quarantine/whitelist panel.
		floatCard().Style(fillW).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(12, 16)).Style(
				fillW,
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(s.Palette.Border),
			).Children(func() {
				choice.Segments("查杀结果分类", []string{"扫描记录", "隔离区", "信任白名单"}, a.avTab)
				ui.Box().Style(flexGrow)
				kit.Muted(func() string {
					if a.avPhase.Get() == "clean" {
						return fmt.Sprintf("演示已检 %d 项", a.avScanned.Get())
					}
					return "预留展示区"
				}).Style(s.FontSize(kit.Rem(0.78)))
			})

			ui.Box().BaseStyle(s.Padding(20)).Style(fillW).Children(func() {
				ui.DynamicOn(a.avTab.Get, func(tab string) {
					switch tab {
					case "隔离区":
						feedback.EmptyState("archive", "隔离区为空", "检测到的高危文件将在接入平台杀毒后端后自动移入此处。", "", nil)
					case "信任白名单":
						feedback.EmptyState("check-circle-2", "暂无白名单规则", "后续可添加受信任目录或文件，在查杀时自动跳过。", "添加白名单", func() {
							a.showNotice(LogInfo, "白名单管理将在接入杀毒后端后开放")
						})
					default:
						if a.avPhase.Peek() == "clean" {
							feedback.SuccessState("本轮演示查杀未发现威胁", "当前未连接真实杀毒引擎，仅用于交互与布局预览。", "再次预览", func() {
								a.StartAVPreviewScan("快速扫描")
							})
						} else {
							feedback.EmptyState("scan-search", "尚未执行查杀", "当前为界面预览；后续 Windows 接原生 Defender，Linux 内置 Zig zav。", "预览快速扫描", func() {
								a.StartAVPreviewScan("快速扫描")
							})
						}
					}
				})
			})
		})
	})
}
