package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) updatesPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 6, 6, 6)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text(func() string {
					if n := a.pendingUpdates.Get(); n > 0 {
						return fmt.Sprintf("发现 %d 项可更新组件", n)
					}
					return "当前客户端组件均为最新状态"
				}).Style(bold, s.FontSize(kit.Rem(1.02)))
				kit.Muted(func() string {
					if msg := a.updateCheckMsg.Get(); msg != "" {
						return msg
					}
					return "可联网检查客户端版本与内置防护规则库更新，下载时自动校验完整性。"
				}).Style(s.FontSize(kit.Rem(0.8)))
			})
			button.Outline(func() string {
				if a.updateChecking.Get() {
					return "检查中…"
				}
				return "检查更新"
			}, a.CheckRealUpdates)
			ui.Show(func() bool { return a.pendingUpdates.Get() > 0 }, func() {
				button.Solid("全部更新", a.InstallAllUpdates)
			})
		})

		ui.Show(func() bool { return a.pendingUpdates.Get() == 0 }, func() {
			floatCard().BaseStyle(s.Padding(12)).Style(fillW).Children(func() {
				feedback.SuccessState("当前已是最新状态", "客户端主体与本地防护规则库均正常就绪，可在配置服务地址后随时检查新版本。", "", nil)
			})
		})

		arrive := kit.Stagger()
		ui.Column().BaseStyle(colBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.For(a.updates.Get, func(u UpdateItem) string { return u.ID }, func(u UpdateItem) {
				id := u.ID
				card := kit.Lift(floatCard()).BaseStyle(cardPadBase, s.Gap(10)).Style(fillW)
				arrive(card).Children(func() {
					ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
						iconTile(u.Icon, severityColor(u.Severity))
						ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
							ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
								ui.Text(u.Name).Style(bold, s.FontSize(kit.Rem(0.95)), single)
								kit.Chip(u.Version, s.Palette.TextMuted)
								kit.Chip(u.Severity, severityColor(u.Severity))
							})
							kit.Muted(u.Detail).Style(s.FontSize(kit.Rem(0.82)), single)
						})

						switch u.State {
						case UpdateInstalled:
							kit.Chip("已就绪", s.Palette.Success)
						case UpdateInstalling:
							ui.Box().BaseStyle(rowBase, s.Gap(10)).Style(s.Width(170), noShrink).Children(func() {
								feedback.ProgressRing(u.Name+"更新", u.Progress, feedback.ProgressRingOptions{Format: "%.0f%%"}).Style(s.Size(44, 44))
								kit.Muted("正在更新…").Style(s.FontSize(kit.Rem(0.8)))
							})
						default:
							kit.Muted(u.SizeText).Style(s.FontSize(kit.Rem(0.8)), noShrink)
							button.Soft("立即更新", func() { a.InstallUpdate(id) })
						}
					})
				})
			})
		})
	})
}
