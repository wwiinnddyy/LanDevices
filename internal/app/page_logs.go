package app

import (
	"fmt"

	"github.com/ELY-Open-Source/CrychicUI/button"
	"github.com/ELY-Open-Source/CrychicUI/choice"
	"github.com/ELY-Open-Source/CrychicUI/data"
	"github.com/ELY-Open-Source/CrychicUI/feedback"
	"github.com/ELY-Open-Source/CrychicUI/input"
	"github.com/ELY-Open-Source/CrychicUI/kit"
	"github.com/ELY-Open-Source/CrychicUI/overlay"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) logsPage() {
	overlay.DangerDialog(
		"确认清空操作日志？",
		"清空后本地保存的体检、清理、远控与运维记录将无法恢复。",
		a.clearLogsConfirm,
		overlay.DangerDialogOptions{
			Cancel:  "取消",
			Confirm: "清空日志",
			OnAction: func(_ string) {
				a.ClearLogs()
			},
		},
	)

	ui.Column().BaseStyle(colBase, s.Gap(16)).Style(fillW).Children(func() {
		ui.Box().BaseStyle(rowBase, s.Gap(12), s.Padding(8, 4, 4, 4), s.Wrap(true)).Style(fillW).Children(func() {
			ui.Box().BaseStyle(s.Width(250)).Style(noShrink).Children(func() {
				input.SearchInput(a.logQuery, input.SearchInputOptions{Placeholder: "搜索事件或目标…"})
			})
			choice.Segments("日志分类筛选", []string{"全部", "清理", "安全", "防护", "运维", "远控", "系统"}, a.logFilter)
			ui.Box().Style(flexGrow)
			button.Outline("导出日志", a.ExportLogs)
			button.Ghost("清空日志", func() {
				if len(a.logs.Peek()) == 0 {
					a.showNotice(LogInfo, "当前没有可清空的日志记录")
					return
				}
				a.clearLogsConfirm.Set(true)
			})
		})

		floatCard().Style(fillW).Children(func() {
			kit.CardHead("file-text", "本机操作与运维日志", func() {
				kit.Muted(func() string {
					return fmt.Sprintf("已本地保存 · 共 %d 条", len(a.filteredLogs.Get()))
				}).Style(s.FontSize(kit.Rem(0.78)))
			})

			ui.Show(func() bool { return len(a.filteredLogs.Get()) == 0 }, func() {
				feedback.EmptyState("file-text", "暂无匹配日志", "当前筛选条件下没有可显示的本机记录。", "重置筛选", func() {
					a.logQuery.Set("")
					a.logFilter.Set("全部")
				})
			}, func() {
				ui.Box().BaseStyle(s.Padding(10)).Style(fillW).Children(func() {
					data.LogList("操作日志列表", func() []data.LogLine {
						src := a.filteredLogs.Get()
						out := make([]data.LogLine, 0, len(src))
						for _, l := range src {
							lvl := data.LevelInfo
							switch l.Level {
							case LogWarn:
								lvl = data.LevelWarn
							case LogErr:
								lvl = data.LevelError
							case LogOK:
								lvl = data.LevelDebug
							}
							out = append(out, data.LogLine{
								ID:    l.ID,
								Level: lvl,
								Time:  l.Time,
								Text:  "[" + l.Category + "] " + l.Target + " — " + l.Message,
							})
						}
						return out
					}, data.LogListOptions{
						Height: 440,
						Levels: [4]string{"成功", "信息", "警告", "错误"},
					})
				})
			})
		})
	})
}
