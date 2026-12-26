package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestView(t *testing.T) {
	tt := ui.NewTester(view, 960, 640)
	if !tt.HasText("阑山设备") || !tt.HasText("LanDevices") {
		t.Errorf("texts %q missing expected titles", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
