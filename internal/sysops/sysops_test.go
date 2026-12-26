package sysops

import (
	"os"
	"testing"
)

func TestProtectedProcessAndRealProbes(t *testing.T) {
	if !IsProtectedProcess(os.Getpid(), "anything") {
		t.Fatal("current process must be protected")
	}
	if !IsProtectedProcess(4, "System") || !IsProtectedProcess(100, "lsass.exe") || !IsProtectedProcess(200, "systemd") {
		t.Fatal("critical OS processes must be protected")
	}
	if IsProtectedProcess(999999, "notepad.exe") {
		t.Fatal("normal app process should not be marked protected")
	}

	p := New()
	fw := p.CheckFirewall()
	t.Logf("firewall: available=%v enabled=%v summary=%q", fw.Available, fw.Enabled, fw.Summary)
	items, err := p.ListStartupItems()
	if err != nil {
		t.Fatalf("ListStartupItems: %v", err)
	}
	t.Logf("startup items: %d", len(items))
	sw, err := p.ListSoftware()
	if err != nil {
		t.Fatalf("ListSoftware: %v", err)
	}
	t.Logf("installed software: %d", len(sw))
	if err := p.KillProcess(os.Getpid(), "self"); err == nil {
		t.Fatal("KillProcess must reject self PID")
	}
}
