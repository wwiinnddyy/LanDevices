package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wwiinnddyy/LanDevices/internal/app"
)

func main() {
	console := app.New()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "阑山设备",
			Width:     1240,
			Height:    800,
			MinWidth:  980,
			MinHeight: 640,
			StateKey:  "main",
			Content:   ui.View(console.View),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
