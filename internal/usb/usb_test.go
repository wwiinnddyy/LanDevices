package usb

import (
	"testing"
	"time"
)

type fakeProvider struct {
	drives []Drive
}

func (f *fakeProvider) ListDrives() []Drive { return f.drives }
func (f *fakeProvider) Eject(string) error  { return nil }

func TestMonitorDiffInsertAndRemove(t *testing.T) {
	p := &fakeProvider{}
	m := NewMonitor(p, time.Hour)
	evs := m.Diff([]Drive{{MountPath: `E:\`, Label: "KINGSTON", FileSystem: "exFAT", TotalBytes: 32 << 30, FreeBytes: 16 << 30}})
	if len(evs) != 1 || evs[0].Kind != EventInsert || evs[0].Drive.MountPath != `E:\` {
		t.Fatalf("expected insert event, got %+v", evs)
	}
	if evs := m.Diff([]Drive{{MountPath: `E:\`, Label: "KINGSTON"}}); len(evs) != 0 {
		t.Fatalf("expected no duplicate insert event, got %+v", evs)
	}
	evs = m.Diff(nil)
	if len(evs) != 1 || evs[0].Kind != EventRemove || evs[0].Drive.MountPath != `E:\` {
		t.Fatalf("expected remove event, got %+v", evs)
	}
}
