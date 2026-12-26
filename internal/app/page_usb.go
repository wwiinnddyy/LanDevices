package app

import (
	"fmt"
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/icon"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/cleaner"
	"github.com/wwiinnddyy/LanDevices/internal/usb"
)

func (a *App) usbPage() {
	ui.Column().BaseStyle(colBase, s.Gap(22), s.Padding(14, 0, 8, 0)).Style(fillW).Children(func() {
		a.usbHero()
		a.usbDrivesCard()
		a.usbSettingsCard()
	})
}

func (a *App) usbHero() {
	ui.Box().BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(26), s.Padding(10, 8)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(88, 88), noShrink).Style(
			s.Radius(999),
			s.Background(func() s.Color {
				if len(a.usbDrives.Get()) > 0 {
					return s.Palette.Success.Alpha(0.14)
				}
				return s.Palette.Accent.Alpha(0.12)
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if len(a.usbDrives.Get()) > 0 {
					return s.Palette.Success.Alpha(0.34)
				}
				return s.Palette.Accent.Alpha(0.28)
			}),
			s.TextColor(func() s.Color {
				if len(a.usbDrives.Get()) > 0 {
					return s.Palette.Success
				}
				return s.Palette.Accent
			}),
		).Children(func() {
			ui.Icon(icon.Must("usb")).Style(s.Size(36, 36))
		})

		ui.Column().BaseStyle(colBase, s.Gap(10)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Text("U盘助手").Style(bold, s.FontSize(kit.Rem(1.55)))
				ui.DynamicOn(func() int { return len(a.usbDrives.Get()) }, func(n int) {
					if n > 0 {
						kit.Chip(fmt.Sprintf("已接入 %d 个设备", n), s.Palette.Success)
					} else {
						kit.Chip("实时守护中", s.Palette.Accent)
					}
				})
			})
			kit.Muted("插入 U 盘或移动硬盘后在右下角弹出悬浮助手，支持一键打开、安全查杀与安全弹出。").Style(s.FontSize(kit.Rem(0.88)))
			ui.Box().BaseStyle(rowBase, s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
				button.Solid("预览悬浮弹窗", a.PreviewUSBPopup)
				button.Outline("刷新设备", func() { a.RefreshUSBDrives(true) })
			})
		})
	})
}

func (a *App) usbDrivesCard() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("usb", "已接入移动设备", func() {
			kit.Muted(func() string {
				return fmt.Sprintf("共 %d 项", len(a.usbDrives.Get()))
			}).Style(s.FontSize(kit.Rem(0.78)))
		})
		ui.Box().BaseStyle(s.Padding(16)).Style(fillW).Children(func() {
			ui.DynamicOn(func() string {
				ds := a.usbDrives.Get()
				if len(ds) == 0 {
					return "empty"
				}
				return fmt.Sprintf("%d|%v", len(ds), ds)
			}, func(_ string) {
				ds := a.usbDrives.Peek()
				if len(ds) == 0 {
					feedback.EmptyState("usb", "当前未检测到移动存储设备", "插入 U 盘后将在右下角自动弹出助手悬浮窗，也可点击上方预览效果。", "预览悬浮弹窗", a.PreviewUSBPopup)
					return
				}
				ui.Column().BaseStyle(colBase, s.Gap(10)).Style(fillW).Children(func() {
					for _, d := range ds {
						a.usbDriveRow(d)
					}
				})
			})
		})
	})
}

func (a *App) usbDriveRow(d usb.Drive) {
	mp := d.MountPath
	fsLabel := d.FileSystem
	if fsLabel == "" {
		fsLabel = "可移动盘"
	}
	ui.Box().BaseStyle(rowBase, s.Gap(14), s.Padding(12, 14)).Style(
		fillW,
		s.Radius(kit.Radius(1)),
		s.Background(s.Palette.Surface.Alpha(0.7)),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		iconTile("hard-drive", s.Palette.Accent)
		ui.Column().BaseStyle(colBase, s.Gap(5)).Style(flexGrow).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
				ui.Text(fmt.Sprintf("%s (%s)", d.Label, mp)).Style(bold, s.FontSize(kit.Rem(0.94)), single)
				kit.Chip(fsLabel, s.Palette.Accent)
			})
			if d.TotalBytes > 0 {
				ui.Box().Style(fillW, s.MaxWidth(340)).Children(func() {
					pct := clampPct(d.UsedPct) / 100.0
					feedback.ProgressBar(mp+"容量", func() float64 { return pct })
				})
				kit.Muted(fmt.Sprintf("可用 %s / 共 %s", cleaner.FormatBytes(int64(d.FreeBytes)), cleaner.FormatBytes(int64(d.TotalBytes)))).Style(s.FontSize(kit.Rem(0.76)))
			}
		})
		button.Soft("安全查杀", func() { a.ScanUSBDrive(mp) })
		button.Outline("打开U盘", func() { a.OpenLocalPath(mp) })
		button.Ghost("安全弹出", func() { a.EjectUSBDrive(mp) })
	})
}

func (a *App) usbSettingsCard() {
	floatCard().Style(fillW).Children(func() {
		kit.CardHead("settings", "弹窗与防护设置", nil)
		ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(16)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
				ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
					ui.Text("插入自动弹出悬浮窗").Style(bold, s.FontSize(kit.Rem(0.92)))
					kit.Muted("检测到新 U 盘接入时，在右下角弹出快捷操作卡片。").Style(s.FontSize(kit.Rem(0.78)))
				})
				cleanSwitch("插入自动弹出悬浮窗", a.usbAutoPopup, nil)
			})
			ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
				ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
					ui.Text("接入后自动快速查杀").Style(bold, s.FontSize(kit.Rem(0.92)))
					kit.Muted("新 U 盘挂载后立即调用本地引擎扫描可疑文件。").Style(s.FontSize(kit.Rem(0.78)))
				})
				cleanSwitch("接入后自动快速查杀", a.usbAutoScan, nil)
			})
		})
	})
}

func formatDriveTag(mountPath string) string {
	p := strings.TrimSpace(mountPath)
	if len(p) >= 2 && p[1] == ':' {
		return strings.TrimRight(p, `\/`)
	}
	return p
}

// USBPopupView builds the standalone borderless always-on-top desktop window
// shown at the bottom-right corner of the screen when a removable drive is attached.
// The outer transparent gutter holds a soft drop shadow without triggering DWM's
// overlapped border/top-line artifacts on Windows 10/11.
func (a *App) USBPopupView() {
	if cur := ui.Current(); cur != a.usbCtx {
		a.usbCtx = cur
		a.applyThemeTo(cur, true)
	}

	popupBg := s.LightDark(s.Hex("#FFFFFF"), s.Hex("#181B22"))
	popupBorder := s.LightDark(s.RGBA(15, 23, 42, 0.14), s.RGBA(255, 255, 255, 0.12))
	popupShadow := s.BoxShadow{
		Y:     5,
		Blur:  14,
		Color: s.LightDark(s.RGBA(15, 23, 42, 0.18), s.RGBA(0, 0, 0, 0.56)),
	}

	ui.Box().BaseStyle(colBase, s.Padding(10, 16, 22, 16)).Style(filled).Children(func() {
		ui.Column().BaseStyle(colBase, s.Gap(10), s.Padding(13, 15)).Style(
			fillW,
			s.Radius(14),
			s.Background(popupBg),
			s.BorderWidth(1),
			s.BorderColor(popupBorder),
			s.Shadow(popupShadow),
		).Children(func() {
			// Split header: left region drags the window; right close button never conflicts with drag hit-testing.
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
				ui.Box().DragWindow().BaseStyle(rowBase, s.Gap(10)).Style(flexGrow).Children(func() {
					ui.Box().BaseStyle(rowBase, s.Justify(s.Center), s.Size(34, 34), noShrink).Style(
						s.Radius(kit.Radius(0.95)),
						s.Background(s.Palette.Accent.Alpha(0.14)),
						s.TextColor(s.Palette.Accent),
					).Children(func() {
						ui.Icon(icon.Must("usb")).Style(s.Size(17, 17))
					})
					ui.Column().BaseStyle(colBase, s.Gap(1)).Style(flexGrow).Children(func() {
						ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
							ui.Text(func() string {
								d := a.usbPopupDrive.Get()
								if d.MountPath == "" {
									return "可移动磁盘"
								}
								return fmt.Sprintf("%s (%s)", d.Label, formatDriveTag(d.MountPath))
							}).Style(bold, s.FontSize(kit.Rem(0.92)), single)
							ui.Show(a.usbPopupPreview.Get, func() {
								kit.Chip("预览", s.Palette.Accent)
							})
						})
						kit.Muted(func() string {
							fsLabel := a.usbPopupDrive.Get().FileSystem
							if fsLabel == "" {
								fsLabel = "可移动盘"
							}
							return fsLabel + " · 已安全识别"
						}).Style(s.FontSize(kit.Rem(0.72)), single)
					})
				})

				ui.ButtonBase().Label("关闭U盘弹窗").Tooltip("关闭").BaseStyle(rowBase, s.Justify(s.Center), s.Size(26, 26), noShrink).Style(
					s.Radius(999),
					s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
				).OnClick(a.CloseUSBPopup).Children(func() {
					ui.Icon(svgWinClose).Style(s.Size(11, 11), noShrink)
				})
			})

			// Storage gauge (or concise fallback when unformatted/empty reader)
			ui.DynamicOn(func() bool { return a.usbPopupDrive.Get().TotalBytes > 0 }, func(hasCap bool) {
				if !hasCap {
					kit.Muted("正在读取介质容量信息…").Style(s.FontSize(kit.Rem(0.74)))
					return
				}
				ui.Column().BaseStyle(colBase, s.Gap(4)).Style(fillW).Children(func() {
					feedback.ProgressBar("U盘已用空间", func() float64 {
						return clampPct(a.usbPopupDrive.Get().UsedPct) / 100.0
					})
					ui.Box().BaseStyle(rowBase, s.Justify(s.SpaceBetween)).Style(fillW).Children(func() {
						kit.Muted(func() string {
							return fmt.Sprintf("已用 %.0f%%", clampPct(a.usbPopupDrive.Get().UsedPct))
						}).Style(s.FontSize(kit.Rem(0.72)))
						kit.Muted(func() string {
							d := a.usbPopupDrive.Get()
							return fmt.Sprintf("可用 %s / %s", cleaner.FormatBytes(int64(d.FreeBytes)), cleaner.FormatBytes(int64(d.TotalBytes)))
						}).Style(s.FontSize(kit.Rem(0.72)))
					})
				})
			})

			// Inline error cue when eject/open fails while main window may be minimized or hidden
			ui.Show(func() bool { return a.usbPopupErr.Get() != "" }, func() {
				ui.Text(a.usbPopupErr.Get).Style(s.FontSize(kit.Rem(0.72)), s.TextColor(s.Palette.Danger), single)
			})

			// Classic security-suite action row
			ui.Box().BaseStyle(rowBase, s.Gap(8)).Style(fillW).Children(func() {
				button.Solid("安全查杀", func() {
					d := a.usbPopupDrive.Peek()
					if a.usbPopupPreview.Peek() {
						a.CloseUSBPopup()
						a.showNotice(LogInfo, "预览模式：实际插入 U 盘后将立即扫描该盘")
						return
					}
					a.CloseUSBPopup()
					a.ScanUSBDrive(d.MountPath)
				}).Style(flexGrow)
				button.Outline("打开", func() {
					d := a.usbPopupDrive.Peek()
					if a.usbPopupPreview.Peek() {
						a.CloseUSBPopup()
						a.showNotice(LogInfo, "预览模式：实际插入后将打开对应盘符")
						return
					}
					a.OpenUSBFromPopup(d.MountPath)
				})
				button.Ghost("弹出", func() {
					d := a.usbPopupDrive.Peek()
					if a.usbPopupPreview.Peek() {
						a.CloseUSBPopup()
						a.showNotice(LogInfo, "预览模式：已关闭演示悬浮窗")
						return
					}
					a.EjectUSBDrive(d.MountPath)
				})
			})
		})
	})
}
