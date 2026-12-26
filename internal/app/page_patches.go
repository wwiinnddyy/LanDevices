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
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		kit.Card().BaseStyle(rowBase, s.Gap(12), s.Padding(14, 16)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text(func() string {
					if n := a.pendingUpdates.Get(); n > 0 {
						return fmt.Sprintf("发现 %d 项可更新组件（本地示例清单）", n)
					}
					return "当前客户端组件均为最新状态"
				}).Style(bold, s.FontSize(kit.Rem(0.98)))
				kit.Muted("后续接入更新源与集控分发服务后将执行真实下载与签名校验。").Style(s.FontSize(kit.Rem(0.8)))
			})
			ui.Show(func() bool { return a.pendingUpdates.Get() > 0 }, func() {
				button.Solid("全部更新", a.InstallAllUpdates)
			})
		})

		ui.Column().BaseStyle(colBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.For(a.updates.Get, func(u UpdateItem) string { return u.ID }, func(u UpdateItem) {
				id := u.ID
				kit.Card().BaseStyle(cardPadBase, s.Gap(10)).Style(fillW).Children(func() {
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
							kit.Chip("已安装", s.Palette.Success)
						case UpdateInstalling:
							ui.Column().BaseStyle(colBase, s.Gap(4)).Style(s.Width(160), noShrink).Children(func() {
								feedback.ProgressBar(u.Name+"更新进度", u.Progress)
								kit.Muted(fmt.Sprintf("更新中 %.0f%%", u.Progress*100)).Style(s.FontSize(kit.Rem(0.75)))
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
