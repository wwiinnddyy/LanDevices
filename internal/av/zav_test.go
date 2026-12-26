//go:build windows && amd64

package av

import (
	"context"
	"strings"
	"testing"
)

func TestBuiltinZavEngineRealDetection(t *testing.T) {
	z := NewZav()
	defer z.Close()

	st := z.Status(context.Background())
	if !st.Available || !st.Enabled {
		t.Fatalf("expected embedded ZAV enabled, got %+v", st)
	}
	if !strings.Contains(st.SignatureVersion, "0.5.5") {
		t.Fatalf("expected zav v0.5.5, got %q", st.SignatureVersion)
	}

	// Clean buffer should pass cleanly.
	verdict, sig, err := z.ScanBuffer([]byte("hello lan devices clean payload"))
	if err != nil {
		t.Fatalf("clean ScanBuffer error: %v", err)
	}
	if verdict != zavVerdictClean {
		t.Fatalf("expected clean verdict, got %d (sig=%q)", verdict, sig)
	}

	// Construct the harmless standard EICAR test string at runtime so it is never written to disk.
	eicar := strings.Join([]string{
		"X5O!P%@AP[4\\PZX54(P^)7CC)7}$",
		"EICAR-STANDARD-ANTIVIRUS-",
		"TEST-FILE!$H+H*",
	}, "")
	verdict, sig, err = z.ScanBuffer([]byte(eicar))
	if err != nil {
		t.Fatalf("eicar ScanBuffer error: %v", err)
	}
	if verdict != zavVerdictInfected {
		t.Fatalf("expected EICAR infected verdict (1), got %d (sig=%q)", verdict, sig)
	}
	t.Logf("ZAV v%s detected EICAR as %q", z.version, sig)
}
