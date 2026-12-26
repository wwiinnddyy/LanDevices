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
		console.SetWindowActions(app.WindowActions{
			Minimize:       w.Minimize,
			ToggleMaximize: w.ToggleMaximize,
			Close:          w.Close,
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
