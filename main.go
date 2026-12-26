package main

import (
	"log"

	"github.com/ELY-Open-Source/CrychicUI/layout"
	"github.com/ELY-Open-Source/CrychicUI/typography"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func view() {
	layout.Centered(func() {
		layout.Stack(2.0, func() {
			typography.Display("阑山设备")
			typography.Caption("LanDevices")
		}).Style(s.Align(s.Center))
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "阑山设备",
			Width:     960,
			Height:    640,
			MinWidth:  480,
			MinHeight: 360,
			StateKey:  "main",
			Content:   ui.View(view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
