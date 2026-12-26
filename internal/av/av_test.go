package av

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fakeRunner struct {
	stdout   string
	stderr   string
	exitCode int
	err      error
	lastExe  string
	lastArgs []string
	calls    int
}

func (f *fakeRunner) Run(_ context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	f.calls++
	f.lastExe = exe
	f.lastArgs = slices.Clone(args)
	return []byte(f.stdout), []byte(f.stderr), f.exitCode, f.err
}

func TestParseMpStatusEnabledAndDisabled(t *testing.T) {
	enabledRaw := []byte(`{"AntivirusEnabled":true,"RealTimeProtectionEnabled":true,"AntivirusSignatureVersion":"1.421.120.0","AntivirusSignatureLastUpdated":"/Date(1735200000000)/","QuickScanEndTime":"2026-12-26T08:30:00Z","FullScanEndTime":null}`)
	st, err := parseMpStatusJSON(enabledRaw)
	if err != nil {
		t.Fatalf("parse enabled: %v", err)
	}
	if !st.Enabled || !st.RealTime || st.SignatureVersion != "1.421.120.0" || st.SignatureUpdated == "" || st.LastQuickScan == "" {
		t.Fatalf("unexpected enabled status: %+v", st)
	}

	disabledRaw := []byte(`{"AntivirusEnabled":false,"RealTimeProtectionEnabled":false,"AntivirusSignatureVersion":null,"AntivirusSignatureLastUpdated":null,"QuickScanEndTime":null,"FullScanEndTime":null}`)
	st, err = parseMpStatusJSON(disabledRaw)
	if err != nil {
		t.Fatalf("parse disabled: %v", err)
	}
	if st.Enabled || st.RealTime || st.SignatureVersion != "" {
		t.Fatalf("unexpected disabled status: %+v", st)
	}
}

func TestParseMpThreatsSingleAndArray(t *testing.T) {
	single, err := parseMpThreatsJSON([]byte(`{"ThreatName":"EICAR-Test-File","ThreatStatusID":3,"InitialDetectionTime":"/Date(1735200000000)/","Resources":["file:_C:\\tmp\\eicar.com"]}`))
	if err != nil || len(single) != 1 || single[0].Status != "已隔离" || single[0].Name != "EICAR-Test-File" {
		t.Fatalf("single threat parse failed: %+v err=%v", single, err)
	}
	arr, err := parseMpThreatsJSON([]byte(`[{"ThreatName":"A","ThreatStatusID":2},{"ThreatName":"B","ThreatStatusID":4}]`))
	if err != nil || len(arr) != 2 || arr[1].Status != "已删除" {
		t.Fatalf("array threat parse failed: %+v err=%v", arr, err)
	}
}

func TestDefenderScanContractsAndUpdate(t *testing.T) {
	ctx := context.Background()

	// Quick scan clean (exit 0).
	r := &fakeRunner{stdout: "found no threats"}
	d := NewDefenderWithRunner(`C:\fake\MpCmdRun.exe`, r)
	res, err := d.Scan(ctx, ScanQuick, "")
	if err != nil || !res.Clean || res.ThreatsFound != 0 {
		t.Fatalf("quick scan failed: res=%+v err=%v", res, err)
	}
	if !slices.Equal(r.lastArgs, []string{"-Scan", "-ScanType", "1"}) {
		t.Fatalf("unexpected quick args: %v", r.lastArgs)
	}

	// Custom scan validates path exists before calling MpCmdRun.
	r = &fakeRunner{}
	d = NewDefenderWithRunner(`C:\fake\MpCmdRun.exe`, r)
	if _, err := d.Scan(ctx, ScanCustom, filepath.Join(t.TempDir(), "missing.txt")); err == nil || r.calls != 0 {
		t.Fatalf("expected error without calling runner for missing path, err=%v calls=%d", err, r.calls)
	}

	// Custom scan threat found (exit 2).
	target := filepath.Join(t.TempDir(), "sample.bin")
	if err := os.WriteFile(target, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = &fakeRunner{stdout: "found 1 threat", exitCode: 2}
	d = NewDefenderWithRunner(`C:\fake\MpCmdRun.exe`, r)
	res, err = d.Scan(ctx, ScanCustom, target)
	if err != nil || res.Clean || res.ThreatsFound != 1 {
		t.Fatalf("threat scan failed: res=%+v err=%v", res, err)
	}
	if !slices.Equal(r.lastArgs, []string{"-Scan", "-ScanType", "3", "-File", target}) {
		t.Fatalf("unexpected custom args: %v", r.lastArgs)
	}

	// Signature update check.
	r = &fakeRunner{stdout: "Signature update finished"}
	d = NewDefenderWithRunner(`C:\fake\MpCmdRun.exe`, r)
	if _, err := d.UpdateSignatures(ctx); err != nil {
		t.Fatalf("UpdateSignatures: %v", err)
	}
	if !slices.Equal(r.lastArgs, []string{"-SignatureUpdate"}) {
		t.Fatalf("unexpected update args: %v", r.lastArgs)
	}
}
