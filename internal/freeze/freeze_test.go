package freeze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceSnapshotAndRestoreLifecycle(t *testing.T) {
	base := t.TempDir()
	work := t.TempDir()
	keepDir := filepath.Join(work, "keep")
	_ = os.MkdirAll(keepDir, 0o755)

	origFile := filepath.Join(work, "notes.txt")
	delFile := filepath.Join(work, "template.txt")
	exclFile := filepath.Join(keepDir, "user.txt")
	_ = os.WriteFile(origFile, []byte("baseline-notes"), 0o644)
	_ = os.WriteFile(delFile, []byte("baseline-template"), 0o644)
	_ = os.WriteFile(exclFile, []byte("initial-keep"), 0o644)

	ws := NewWorkspaceStore(base)
	if err := ws.SetProtectedDirs([]string{work}); err != nil {
		t.Fatal(err)
	}
	if err := ws.SetExclusions([]string{keepDir}); err != nil {
		t.Fatal(err)
	}

	snap, err := ws.CreateSnapshot()
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if snap.FileCount != 2 {
		t.Fatalf("expected 2 snapshotted files (excluding keep/), got %d", snap.FileCount)
	}

	// Simulate messy user session: modify baseline, delete baseline, add junk file/dir, edit excluded file.
	_ = os.WriteFile(origFile, []byte("dirty-modified"), 0o644)
	_ = os.Remove(delFile)
	extraDir := filepath.Join(work, "junk-dir")
	_ = os.MkdirAll(extraDir, 0o755)
	_ = os.WriteFile(filepath.Join(extraDir, "junk.tmp"), []byte("12345"), 0o644)
	_ = os.WriteFile(exclFile, []byte("preserved-user-edit"), 0o644)

	res, err := ws.RestoreSnapshot()
	if err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	if res.RestoredFiles != 2 || res.RemovedFiles != 1 {
		t.Fatalf("unexpected restore result: %+v", res)
	}
	if got, _ := os.ReadFile(origFile); string(got) != "baseline-notes" {
		t.Fatalf("origFile not restored: %q", got)
	}
	if got, _ := os.ReadFile(delFile); string(got) != "baseline-template" {
		t.Fatalf("delFile not restored: %q", got)
	}
	if _, err := os.Stat(extraDir); !os.IsNotExist(err) {
		t.Fatalf("expected newly created junk dir to be removed")
	}
	if got, _ := os.ReadFile(exclFile); string(got) != "preserved-user-edit" {
		t.Fatalf("excluded file must remain untouched: %q", got)
	}
}

func TestPlatformDetectAndScriptExport(t *testing.T) {
	p := NewWithBaseDir(t.TempDir())
	st := p.Detect()
	t.Logf("detected: backend=%s label=%q edition=%q uwfSupported=%v uwfInstalled=%v",
		st.Backend, st.BackendLabel, st.Edition, st.UWFSupported, st.UWFInstalled)
	if st.Backend == "" || st.BackendLabel == "" {
		t.Fatalf("invalid detected status: %+v", st)
	}
	name, script := p.ExportSetupScript([]string{`D:\Data`})
	if name == "" || script == "" {
		t.Fatal("expected non-empty setup script")
	}
}
