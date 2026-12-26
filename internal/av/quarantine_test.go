package av

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuarantineVaultLifecycle(t *testing.T) {
	dir := t.TempDir()
	vault := NewQuarantineVault(filepath.Join(dir, "vault"))
	sample := filepath.Join(dir, "malware.tmp")
	content := []byte("SYNTHETIC-QUARANTINE-TEST-PAYLOAD-LANDEVICES-1234567890")
	if err := os.WriteFile(sample, content, 0o644); err != nil {
		t.Fatal(err)
	}

	item, err := vault.Quarantine(sample, "Eicar-Test-Signature")
	if err != nil {
		t.Fatalf("quarantine: %v", err)
	}
	if _, err := os.Stat(sample); !os.IsNotExist(err) {
		t.Fatalf("expected original file removed after quarantine")
	}
	// Stored blob must be masked (must not contain plaintext EICAR marker).
	rawBlob, err := os.ReadFile(vault.blobPath(item.ID))
	if err != nil {
		t.Fatalf("read blob: %v", err)
	}
	if string(rawBlob) == string(content) {
		t.Fatalf("expected quarantined blob to be masked")
	}

	list, err := vault.List()
	if err != nil || len(list) != 1 || list[0].ThreatName != "Eicar-Test-Signature" {
		t.Fatalf("unexpected list: %+v err=%v", list, err)
	}

	// Refuse overwriting existing file on restore.
	if err := os.WriteFile(sample, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Restore(item.ID); err == nil {
		t.Fatalf("expected restore collision error")
	}
	_ = os.Remove(sample)

	restored, err := vault.Restore(item.ID)
	if err != nil || restored != sample {
		t.Fatalf("restore failed: %q err=%v", restored, err)
	}
	got, err := os.ReadFile(sample)
	if err != nil || string(got) != string(content) {
		t.Fatalf("restored content mismatch: err=%v", err)
	}

	// Quarantine again and permanently delete.
	item2, err := vault.Quarantine(sample, "Eicar-Test-Signature")
	if err != nil {
		t.Fatalf("second quarantine: %v", err)
	}
	if err := vault.Delete(item2.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if list, _ := vault.List(); len(list) != 0 {
		t.Fatalf("expected empty vault after delete, got %+v", list)
	}
}
