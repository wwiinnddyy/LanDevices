package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/input"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) logsPage() {
	ui.Column().BaseStyle(colBase, s.Gap(16), s.Padding(20, 24)).Style(fillW).Children(func() {
		kit.Card().BaseStyle(rowBase, s.Gap(12), s.Padding(12, 16)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(s.Width(260)).Style(noShrink).Children(func() {
				input.SearchInput(a.logQuery, input.SearchInputOptions{Placeholder: "搜索事件或目标…"})
			})
			choice.Segments("日志分类筛选", []string{"全部", "清理", "安全", "防护", "更新", "系统"}, a.logFilter)
			ui.Box().Style(flexGrow)
			button.Ghost("清空日志", a.ClearLogs)
		})

		kit.Card().Style(fillW).Children(func() {
			kit.CardHead("file-text", "本机操作与清理日志", func() {
				kit.Muted(func() string {
					return fmt.Sprintf("共 %d 条记录", len(a.filteredLogs.Get()))
				}).Style(s.FontSize(kit.Rem(0.78)))
			})

			ui.Show(func() bool { return len(a.filteredLogs.Get()) == 0 }, func() {
				feedback.EmptyState("file-text", "暂无匹配日志", "当前筛选条件下没有可显示的本机记录。", "重置筛选", func() {
					a.logQuery.Set("")
					a.logFilter.Set("全部")
				})
			}, func() {
				ui.Column().BaseStyle(colBase, s.Gap(2), s.Padding(8)).Style(fillW).Children(func() {
					ui.For(a.filteredLogs.Get, func(l LogEntry) string { return l.ID }, func(l LogEntry) {
						ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(10, 12)).Style(
							fillW,
							s.Radius(kit.Radius(1)),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).Children(func() {
							ui.Box().BaseStyle(dotBase).Style(s.Radius(999), s.Background(logLevelColor(l.Level)))
							kit.Muted(l.Time).Style(s.FontSize(kit.Rem(0.8)), s.Width(72), noShrink)
							kit.Chip(l.Category, logLevelColor(l.Level))
							ui.Text(l.Target).Style(bold, s.FontSize(kit.Rem(0.84)), s.Width(160), single, noShrink)
							ui.Text(l.Message).Style(s.FontSize(kit.Rem(0.86)), flexGrow, single)
						})
					})
				})
			})
		})
	})
}
