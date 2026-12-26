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
		const popupW, popupH = 348, 168

		popupPos := func() (int, int) {
			wa := mygo.Screen.PrimaryDisplay().WorkArea
			x := wa.X + wa.Width - popupW - 16
			y := wa.Y + wa.Height - popupH - 16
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
					CornerRadius:    16,
					DisableResize:   true,
					DisableMinimize: true,
					DisableMaximize: true,
					DisableFocus:    true,
					AlwaysOnTop:     true,
					SkipTaskbar:     true,
					Content:         ui.View(console.USBPopupView),
				})
				return
			}
			usbWin.SetPosition(x, y)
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
