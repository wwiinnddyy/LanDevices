package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) policiesPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		kit.Card().BaseStyle(rowBase, s.Gap(12), s.Padding(14, 16)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("已启用 %d / %d 项安全与管控策略", a.enabledPolicies.Get(), len(a.policies.Get()))
					}).Style(bold, s.FontSize(kit.Rem(0.98)))
					ui.Show(a.policiesDirty.Get, func() {
						kit.Chip("待下发", s.Palette.Warning)
					})
				})
				kit.Muted("调整策略开关后点击“保存并下发”，即可同步到目标终端分组。").Style(s.FontSize(kit.Rem(0.8)))
			})
			button.Outline("全部开启", a.EnableAllPolicies)
			button.Solid("保存并下发", a.DeployPolicies)
		})

		// Two-column responsive card rows
		ui.DynamicOn(func() int { return len(a.policies.Get()) }, func(total int) {
			items := a.policies.Peek()
			for i := 0; i < total; i += 2 {
				left := items[i]
				hasRight := i+1 < total
				var right Policy
				if hasRight {
					right = items[i+1]
				}
				ui.Box().BaseStyle(rowBase, s.Gap(14), s.Align(s.Stretch)).Style(fillW).Children(func() {
					a.policyCard(left.ID)
					if hasRight {
						a.policyCard(right.ID)
					} else {
						ui.Box().Style(flexGrow)
					}
				})
			}
		})
	})
}

func (a *App) policyCard(id string) {
	peek := func() Policy {
		for _, p := range a.policies.Peek() {
			if p.ID == id {
				return p
			}
		}
		return Policy{}
	}
	find := func() Policy {
		for _, p := range a.policies.Get() {
			if p.ID == id {
				return p
			}
		}
		return Policy{}
	}
	p := peek()
	on := ui.NewSignal(p.Enabled)
	ui.Watch(func() bool { return find().Enabled }, func(now, _ bool) {
		if on.Peek() != now {
			on.Set(now)
		}
	})

	kit.Lift(kit.Card()).BaseStyle(cardPadBase, s.Gap(10)).Style(flexGrow).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			iconTile(p.Icon, s.Palette.Accent)
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
					ui.Text(p.Title).Style(bold, s.FontSize(kit.Rem(0.95)), single)
					kit.Chip(p.Category, s.Palette.Accent)
				})
				kit.Muted("生效范围："+p.Scope).Style(s.FontSize(kit.Rem(0.76)), single)
			})
			sw := choice.LabeledSwitch("策略开关", on, choice.LabeledSwitchOptions{On: "开", Off: "关"})
			sw.OnChange(func() {
				a.TogglePolicy(id, on.Peek())
			})
		})
		kit.Muted(p.Desc).Style(s.FontSize(kit.Rem(0.84)))
	})
}
