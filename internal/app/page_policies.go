package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) policiesPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16)).Style(fillW).Children(func() {
		floatHeroCard().BaseStyle(rowBase, s.Gap(12), s.Padding(16, 20)).Style(fillW).Children(func() {
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(8)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("已开启 %d / %d 项本机防护规则", a.enabledPolicies.Get(), len(a.policies.Get()))
					}).Style(bold, s.FontSize(kit.Rem(1.02)))
					ui.Show(a.policiesDirty.Get, func() {
						kit.Chip("待保存", s.Palette.Warning)
					})
				})
				kit.Muted("当前为客户端本地防护配置；接入集控服务端后将同步下发组织安全基线。").Style(s.FontSize(kit.Rem(0.8)))
			})
			button.Outline("全部开启", a.EnableAllPolicies)
			button.Solid("保存配置", a.SavePolicies)
		})

		ui.Show(a.policiesDirty.Get, func() {
			feedback.Alert(feedback.ToneWarning, "有未保存的策略更改", "点击右上角“保存配置”以应用到本机客户端状态。")
		})

		arrive := kit.Stagger()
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
					arrive(a.policyCard(left.ID))
					if hasRight {
						arrive(a.policyCard(right.ID))
					} else {
						ui.Box().Style(flexGrow)
					}
				})
			}
		})
	})
}

func (a *App) policyCard(id string) ui.Element {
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

	card := kit.Lift(floatCard()).BaseStyle(cardPadBase, s.Gap(10)).Style(
		flexGrow,
		s.BorderColor(func() s.Color {
			if on.Get() {
				return s.Palette.Accent.Alpha(0.35)
			}
			return s.Palette.Border.Alpha(0.85)
		}),
	)
	return card.Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12)).Style(fillW).Children(func() {
			iconTile(p.Icon, s.Palette.Accent)
			ui.Column().BaseStyle(colBase, s.Gap(2)).Style(flexGrow).Children(func() {
				ui.Box().BaseStyle(rowBase, s.Gap(6)).Children(func() {
					ui.Text(p.Title).Style(bold, s.FontSize(kit.Rem(0.95)), single)
					kit.Chip(p.Category, s.Palette.Accent)
				})
				kit.Muted("策略来源："+p.Source).Style(s.FontSize(kit.Rem(0.76)), single)
			})
			sw := choice.LabeledSwitch("开关"+p.Title, on, choice.LabeledSwitchOptions{On: "开", Off: "关"})
			sw.OnChange(func() {
				a.TogglePolicy(id, on.Peek())
			})
		})
		kit.Muted(p.Desc).Style(s.FontSize(kit.Rem(0.84)))
	})
}
