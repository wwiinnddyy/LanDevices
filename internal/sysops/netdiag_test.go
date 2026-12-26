package sysops

import (
	"context"
	"testing"
	"time"
)

func TestNetDiagAndSingleInstance(t *testing.T) {
	ports, err := ListListeningPorts()
	if err != nil {
		t.Fatalf("ListListeningPorts: %v", err)
	}
	t.Logf("listening ports: %d", len(ports))
	svcs := ListKeyServices()
	t.Logf("key services: %+v", svcs)
	if len(svcs) > 0 && svcs[0].State == "unknown" {
		t.Fatalf("expected real running/stopped state for MpsSvc, got %+v", svcs[0])
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	checks := RunNetworkDiag(ctx, "")
	if len(checks) < 3 {
		t.Fatalf("expected >= 3 network diag checks, got %d", len(checks))
	}
	t.Logf("first diag check: %+v", checks[0])

	lock, ok := AcquireSingleInstance(func() {})
	if !ok {
		t.Fatal("expected first AcquireSingleInstance to succeed")
	}
	defer lock.Release()
	if _, ok2 := AcquireSingleInstance(nil); ok2 {
		t.Fatal("expected second AcquireSingleInstance to be rejected while lock held")
	}
}
