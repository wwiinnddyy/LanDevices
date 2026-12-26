package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeProvider struct {
	name    string
	targets []Target
}

func (f fakeProvider) PlatformName() string { return f.name }
func (f fakeProvider) Targets() []Target    { return f.targets }
func (f fakeProvider) QuerySpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}
func (f fakeProvider) CleanSpecial(context.Context, Target) (int, int64, error) {
	return 0, 0, nil
}

func writeFileAged(t *testing.T, path string, data []byte, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().Add(-age)
	if err := os.Chtimes(path, ts, ts); err != nil {
		t.Fatal(err)
	}
}

func TestScanAndCleanRespectsAgeExcludeAndSelection(t *testing.T) {
	root := t.TempDir()
	cacheRoot := t.TempDir()

	oldFile := filepath.Join(root, "sub", "old.tmp")
	freshFile := filepath.Join(root, "fresh.tmp")
	excludedFile := filepath.Join(root, "keepme", "stay.dat")
	cacheFile := filepath.Join(cacheRoot, "item.bin")

	writeFileAged(t, oldFile, make([]byte, 1024), 3*time.Hour)
	writeFileAged(t, freshFile, make([]byte, 512), 5*time.Minute)
	writeFileAged(t, excludedFile, make([]byte, 256), 5*time.Hour)
	writeFileAged(t, cacheFile, make([]byte, 2048), 2*time.Hour)

	c := NewWithProvider(fakeProvider{
		name: "TestOS",
		targets: []Target{
			{
				ID:              "temp",
				Name:            "临时文件",
				Risk:            RiskSafe,
				DefaultSelected: true,
				MinAge:          time.Hour,
				Roots:           []string{root},
				ExcludeNames:    []string{"keepme"},
			},
			{
				ID:              "cache",
				Name:            "开发缓存",
				Risk:            RiskCaution,
				DefaultSelected: false,
				MinAge:          0,
				Roots:           []string{cacheRoot},
			},
		},
	})

	snap, err := c.Scan(context.Background(), nil)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	if snap.TotalFiles != 2 || snap.TotalSize != 3072 {
		t.Fatalf("got total files=%d size=%d, want 2/3072", snap.TotalFiles, snap.TotalSize)
	}

	// Clean only the "temp" category.
	report, err := c.Clean(context.Background(), snap, map[string]bool{"temp": true}, nil)
	if err != nil {
		t.Fatalf("clean failed: %v", err)
	}
	if report.DeletedFiles != 1 || report.FreedBytes != 1024 {
		t.Fatalf("got deleted=%d freed=%d, want 1/1024", report.DeletedFiles, report.FreedBytes)
	}

	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Errorf("expected oldFile to be deleted")
	}
	if _, err := os.Stat(filepath.Join(root, "sub")); !os.IsNotExist(err) {
		t.Errorf("expected empty subdir to be pruned")
	}
	if _, err := os.Stat(root); err != nil {
		t.Errorf("expected target root to be preserved: %v", err)
	}
	if _, err := os.Stat(freshFile); err != nil {
		t.Errorf("expected freshFile to be preserved: %v", err)
	}
	if _, err := os.Stat(excludedFile); err != nil {
		t.Errorf("expected excludedFile to be preserved: %v", err)
	}
	if _, err := os.Stat(cacheFile); err != nil {
		t.Errorf("expected unselected cacheFile to be preserved: %v", err)
	}
}

func TestScanSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	writeFileAged(t, secret, []byte("keep"), 2*time.Hour)

	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlinks unavailable in this environment: %v", err)
	}

	c := NewWithProvider(fakeProvider{
		name: "TestOS",
		targets: []Target{
			{ID: "temp", Name: "临时", Roots: []string{root}},
		},
	})
	snap, err := c.Scan(context.Background(), nil)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	if snap.TotalFiles != 0 {
		t.Fatalf("expected symlink to be skipped, got %d files", snap.TotalFiles)
	}
}

func TestCleanRefusesOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	writeFileAged(t, victim, []byte("important"), 2*time.Hour)

	c := NewWithProvider(fakeProvider{name: "TestOS"})
	snap := &ScanSnapshot{
		Targets: []TargetResult{{TargetID: "temp", Name: "临时"}},
		Entries: map[string][]FileEntry{
			"temp": {{Path: victim, Root: root, Size: 9}},
		},
		Roots: map[string][]string{
			"temp": {root},
		},
	}

	report, err := c.Clean(context.Background(), snap, map[string]bool{"temp": true}, nil)
	if err != nil {
		t.Fatalf("clean failed: %v", err)
	}
	if report.DeletedFiles != 0 || report.SkippedFiles != 1 {
		t.Fatalf("got deleted=%d skipped=%d, want 0/1", report.DeletedFiles, report.SkippedFiles)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Errorf("victim outside root must remain untouched: %v", err)
	}
}

func TestScanCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c := NewWithProvider(fakeProvider{
		name:    "TestOS",
		targets: []Target{{ID: "temp", Name: "临时", Roots: []string{t.TempDir()}}},
	})
	_, err := c.Scan(ctx, nil)
	if err == nil {
		t.Fatal("expected cancellation error")
	}
}

func TestPlatformTargetsAreSafeAndUnique(t *testing.T) {
	c := New()
	targets := c.Targets()
	if len(targets) == 0 {
		t.Fatal("expected non-empty platform targets")
	}
	seen := map[string]bool{}
	for _, tgt := range targets {
		if tgt.ID == "" || tgt.Name == "" {
			t.Errorf("target missing id or name: %+v", tgt)
		}
		if seen[tgt.ID] {
			t.Errorf("duplicate target id: %s", tgt.ID)
		}
		seen[tgt.ID] = true
		for _, r := range tgt.Roots {
			if _, ok := safeRoot(r); !ok {
				t.Errorf("target %s returned unsafe root %q", tgt.ID, r)
			}
		}
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{
		0:            "0 B",
		512:          "512 B",
		1024:         "1.0 KB",
		1536 * 1024:  "1.5 MB",
		2 << 30:      "2.00 GB",
	}
	for in, want := range cases {
		if got := FormatBytes(in); got != want {
			t.Errorf("FormatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}
