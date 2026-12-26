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
		floatHeroCard().BaseStyle(rowBase, s.Gap(12), s.Padding(16, 20)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text(func() string {
					if n := a.pendingUpdates.Get(); n > 0 {
						return fmt.Sprintf("发现 %d 项可更新组件（本地示例清单）", n)
					}
					return "当前客户端组件均为最新状态"
				}).Style(bold, s.FontSize(kit.Rem(1.02)))
				kit.Muted("后续接入更新源与集控分发服务后将执行真实下载与签名校验。").Style(s.FontSize(kit.Rem(0.8)))
			})
			ui.Show(func() bool { return a.pendingUpdates.Get() > 0 }, func() {
				button.Solid("全部更新", a.InstallAllUpdates)
			})
		})

		ui.Show(func() bool { return a.pendingUpdates.Get() == 0 }, func() {
			floatCard().BaseStyle(s.Padding(12)).Style(fillW).Children(func() {
				feedback.SuccessState("所有更新均已完成", "当前客户端组件与安全基线规则均处于最新示例版本。", "", nil)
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
							kit.Chip("已安装", s.Palette.Success)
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
