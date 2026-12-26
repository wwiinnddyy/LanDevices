package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	page     = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24))
	title    = s.Of(s.FontSize(28), s.FontWeight(s.Bold))
	subtitle = s.Of(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
)

func view() {
	ui.Column().Style(page).Children(func() {
		ui.Text("阑山设备").Style(title)
		ui.Text("LanDevices").Style(subtitle)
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
