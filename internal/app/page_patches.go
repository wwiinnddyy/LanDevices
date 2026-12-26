package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) patchesPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		kit.Card().BaseStyle(rowBase, s.Gap(12), s.Padding(14, 16)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Text(func() string {
					if n := a.pendingPatches.Get(); n > 0 {
						return fmt.Sprintf("共有 %d 项补丁或软件组件待分发", n)
					}
					return "所有受控终端补丁与组件均已完成部署"
				}).Style(bold, s.FontSize(kit.Rem(0.98)))
				kit.Muted("支持按风险等级单包推送或一键批量下发（本地模拟进度）。").Style(s.FontSize(kit.Rem(0.8)))
			})
			ui.Show(func() bool { return a.pendingPatches.Get() > 0 }, func() {
				button.Solid("全部下发", a.DeployAllPatches)
			})
		})

		ui.Column().BaseStyle(colBase, s.Gap(12)).Style(fillW).Children(func() {
			ui.For(a.patches.Get, func(p PatchItem) string { return p.ID }, func(p PatchItem) {
				id := p.ID
				kit.Card().BaseStyle(cardPadBase, s.Gap(10)).Style(fillW).Children(func() {
					ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
						iconTile(p.Icon, severityColor(p.Severity))
						ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
							ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
								ui.Text(p.Name).Style(bold, s.FontSize(kit.Rem(0.95)), single)
								kit.Chip(p.Version, s.Palette.TextMuted)
								kit.Chip(p.Severity, severityColor(p.Severity))
							})
							kit.Muted(p.Detail).Style(s.FontSize(kit.Rem(0.82)), single)
						})

						switch p.State {
						case PatchDone:
							kit.Chip("已部署", s.Palette.Success)
						case PatchDeploying:
							ui.Column().BaseStyle(colBase, s.Gap(4)).Style(s.Width(160), noShrink).Children(func() {
								feedback.ProgressBar(p.Name+"分发进度", p.Progress)
								kit.Muted(fmt.Sprintf("下发中 %.0f%%", p.Progress*100)).Style(s.FontSize(kit.Rem(0.75)))
							})
						default:
							kit.Muted(fmt.Sprintf("影响 %d 台终端", p.Affected)).Style(s.FontSize(kit.Rem(0.8)), noShrink)
							button.Soft("立即下发", func() { a.DeployPatch(id) })
						}
					})
				})
			})
		})
	})
}
