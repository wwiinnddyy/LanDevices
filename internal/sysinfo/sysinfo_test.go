package sysinfo

import (
	"testing"
	"time"
)

func TestCollectLiveMetricsAndProcesses(t *testing.T) {
	first := Collect()
	if first.TotalMem == 0 || first.CPUCount == 0 {
		t.Fatalf("unexpected baseline telemetry: %+v", first)
	}
	time.Sleep(250 * time.Millisecond)
	second := Collect()
	if len(second.TopProcesses) == 0 {
		t.Fatalf("expected non-empty TopProcesses on %s", second.OS)
	}
	t.Logf("CPU=%.1f%% Mem=%.1f%% NetDown=%.0f B/s NetUp=%.0f B/s DiskAvail=%v DiskR=%.0f DiskW=%.0f TopProc=%s (%d MB)",
		second.UsedCPUPct, second.UsedMemPct, second.NetDownBps, second.NetUpBps,
		second.DiskIOAvailable, second.DiskReadBps, second.DiskWriteBps,
		second.TopProcesses[0].Name, second.TopProcesses[0].MemBytes/(1024*1024))
}
