package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/app"
)

func main() {
	console := app.New()
	defer console.ShutdownRemote()
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:             "阑山设备",
			Width:             1240,
			Height:            800,
			MinWidth:          980,
			MinHeight:         640,
			StateKey:          "main",
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			BackgroundColor:   "light-dark(#f7f9fb, #0a0a0b)",
			Content:           ui.View(console.View),
		})
		var usbWin *mygo.Window
		const (
			popupCardW, popupCardH = 344, 138
			popupPadL, popupPadT   = 16, 10
			popupPadR, popupPadB   = 16, 22
			popupW                 = popupCardW + popupPadL + popupPadR
			popupH                 = popupCardH + popupPadT + popupPadB
		)

		popupPos := func() (int, int) {
			wa := mygo.Screen.PrimaryDisplay().WorkArea
			// Align the visible card (not the transparent shadow gutter) 16px from edge & taskbar.
			x := wa.X + wa.Width - popupW + popupPadR - 16
			y := wa.Y + wa.Height - popupH + popupPadB - 16
			if x < wa.X {
				x = wa.X
			}
			if y < wa.Y {
				y = wa.Y
			}
			return x, y
		}

		showUSBPopup := func() {
			x, y := popupPos()
			if usbWin == nil || usbWin.IsDestroyed() {
				usbWin = mygo.NewWindow(mygo.WindowOptions{
					Title:           "U盘助手",
					Width:           popupW,
					Height:          popupH,
					Position:        &mygo.Point{X: x, Y: y},
					Frameless:       true,
					Transparent:     true,
					BackgroundColor: "#00000000",
					CornerRadius:    0,
					DisableShadow:   true,
					DisableResize:   true,
					DisableMinimize: true,
					DisableMaximize: true,
					DisableFocus:    true,
					AlwaysOnTop:     true,
					SkipTaskbar:     true,
					Panel:           true,
					Content:         ui.View(console.USBPopupView),
				})
				usbWin.OnClosed(func() {
					usbWin = nil
					console.MarkUSBPopupClosed()
				})
				return
			}
			usbWin.SetPosition(x, y)
			usbWin.SetAlwaysOnTop(true)
			usbWin.ShowInactive()
		}

		hideUSBPopup := func() {
			if usbWin != nil && !usbWin.IsDestroyed() {
				usbWin.Hide()
			}
		}

		console.SetWindowActions(app.WindowActions{
			Minimize:       w.Minimize,
			ToggleMaximize: w.ToggleMaximize,
			Close:          w.Close,
			BringToFront: func() {
				if w.IsMinimized() {
					w.Restore()
				}
				w.Show()
				w.Focus()
			},
		})
		console.SetUSBPopupActions(app.USBPopupActions{
			Show: showUSBPopup,
			Hide: hideUSBPopup,
		})
		w.OnClosed(func() {
			if usbWin != nil && !usbWin.IsDestroyed() {
				usbWin.Destroy()
			}
		})
		console.SetMaximized(w.IsMaximized())
		w.OnMaximize(func() { console.SetMaximized(true) })
		w.OnUnmaximize(func() { console.SetMaximized(false) })
		console.StartBackgroundServices()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
