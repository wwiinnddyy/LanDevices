package main

import (
	"bytes"
	"image"
	"image/png"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/app"
	"github.com/wwiinnddyy/LanDevices/internal/sysops"
	"github.com/wwiinnddyy/LanDevices/resources"
)

func trayIconPNG() []byte {
	src, err := png.Decode(bytes.NewReader(resources.IconPNG))
	if err != nil {
		return resources.IconPNG
	}
	const sz = 32
	sb := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	sw, sh := sb.Dx(), sb.Dy()
	for y := 0; y < sz; y++ {
		sy := sb.Min.Y + y*sh/sz
		for x := 0; x < sz; x++ {
			sx := sb.Min.X + x*sw/sz
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return resources.IconPNG
	}
	return buf.Bytes()
}

func main() {
	var bringToFrontFn func()
	lock, ok := sysops.AcquireSingleInstance(func() {
		if bringToFrontFn != nil {
			bringToFrontFn()
		}
	})
	if !ok {
		return
	}
	defer lock.Release()

	console := app.NewWithOptions(app.Options{
		Notify: func(title, body string) {
			_ = mygo.NewNotification(mygo.NotificationOptions{
				Title: title,
				Body:  body,
			}).Show()
		},
	})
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

		bringToFront := func() {
			if w.IsMinimized() {
				w.Restore()
			}
			w.Show()
			w.Focus()
		}
		bringToFrontFn = bringToFront
		console.SetWindowActions(app.WindowActions{
			Minimize:       w.Minimize,
			ToggleMaximize: w.ToggleMaximize,
			Close:          w.Close,
			BringToFront:   bringToFront,
		})
		console.SetUSBPopupActions(app.USBPopupActions{
			Show: showUSBPopup,
			Hide: hideUSBPopup,
		})

		// Keep monitoring, remote discovery, and USB alerts alive in the system tray when closed.
		tray, trayErr := mygo.NewTray(mygo.TrayOptions{
			ID:      "landevices-main",
			Icon:    trayIconPNG(),
			ToolTip: "阑山设备",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "打开阑山设备", Click: func(*mygo.MenuItem, *mygo.Window) { bringToFront() }},
				mygo.Separator(),
				{Label: "安全体检", Click: func(*mygo.MenuItem, *mygo.Window) { console.Navigate(app.PageOverview) }},
				{Label: "远程协助", Click: func(*mygo.MenuItem, *mygo.Window) { console.Navigate(app.PageRemote) }},
				{Label: "垃圾清理", Click: func(*mygo.MenuItem, *mygo.Window) { console.Navigate(app.PageCleaner) }},
				mygo.Separator(),
				{Label: "退出程序", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
			}),
		})
		if trayErr != nil {
			log.Printf("tray init skipped: %v", trayErr)
		} else {
			tray.OnClick(bringToFront)
		}

		w.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting && console.CloseToTray() {
				e.PreventDefault()
				w.Hide()
			}
		})
		w.OnClosed(func() {
			if tray != nil {
				tray.Destroy()
			}
			if usbWin != nil && !usbWin.IsDestroyed() {
				usbWin.Destroy()
			}
		})
		console.SetMaximized(w.IsMaximized())
		w.OnMaximize(func() { console.SetMaximized(true) })
		w.OnUnmaximize(func() { console.SetMaximized(false) })
		console.SyncThemeSource()
		console.StartBackgroundServices()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
