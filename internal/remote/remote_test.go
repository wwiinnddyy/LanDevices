package remote

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fakeRunner struct {
	lastExe   string
	lastArgs  []string
	lastStdin string
	stdout    string
	stderr    string
	exitCode  int
	err       error
	calls     int
}

func (f *fakeRunner) Run(_ context.Context, exe string, args []string, stdin string) ([]byte, []byte, int, error) {
	f.calls++
	f.lastExe = exe
	f.lastArgs = slices.Clone(args)
	f.lastStdin = stdin
	return []byte(f.stdout), []byte(f.stderr), f.exitCode, f.err
}

func TestValidateDirectAddress(t *testing.T) {
	cases := []struct {
		in       string
		wantNorm string
		wantHost string
		wantPort int
		wantErr  bool
	}{
		{"192.168.1.25", "192.168.1.25:52888", "192.168.1.25", 52888, false},
		{"192.168.1.25:55001", "192.168.1.25:55001", "192.168.1.25", 55001, false},
		{"2001:db8::20", "[2001:db8::20]:52888", "2001:db8::20", 52888, false},
		{"[2001:db8::20]:53000", "[2001:db8::20]:53000", "2001:db8::20", 53000, false},
		{"mini.local", "mini.local:52888", "mini.local", 52888, false},
		{"home.example.net:55001", "home.example.net:55001", "home.example.net", 55001, false},
		{"", "", "", 0, true},
		{"http://192.168.1.25", "", "", 0, true},
		{"192.168.1.25:70000", "", "", 0, true},
		{"2001:db8::20:52888", "", "", 0, true},
	}
	for _, tc := range cases {
		norm, host, port, err := ValidateDirectAddress(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateDirectAddress(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if err == nil && (norm != tc.wantNorm || host != tc.wantHost || port != tc.wantPort) {
			t.Errorf("ValidateDirectAddress(%q) = (%q, %q, %d), want (%q, %q, %d)",
				tc.in, norm, host, port, tc.wantNorm, tc.wantHost, tc.wantPort)
		}
	}
}

func TestPasswordAndServerValidation(t *testing.T) {
	if err := ValidateConnectionPassword("Ab12Cd"); err != nil {
		t.Errorf("valid password rejected: %v", err)
	}
	for _, bad := range []string{"", "12345", "1234567", "ab12_c", "中文1234"} {
		if err := ValidateConnectionPassword(bad); err == nil {
			t.Errorf("invalid password %q accepted", bad)
		}
	}
	pwd, err := GeneratePassword()
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}
	if err := ValidateConnectionPassword(pwd); err != nil {
		t.Fatalf("generated password %q failed validation: %v", pwd, err)
	}
	if got, err := ValidateServerEndpoint("public"); err != nil || got != "public" {
		t.Errorf("public endpoint failed: got=%q err=%v", got, err)
	}
	if got, err := ValidateServerEndpoint("rd.example.com:443/team"); err != nil || got != "rd.example.com:443/team" {
		t.Errorf("custom endpoint failed: got=%q err=%v", got, err)
	}
	if _, err := ValidateServerEndpoint("https://rd.example.com:443"); err == nil {
		t.Errorf("endpoint with scheme should fail")
	}
}

func TestParseConfigINI(t *testing.T) {
	ini := `
[Other]
turn_mode=4
[Settings]
signal_server_host=rd.example.com
signal_server_port=21116
enable_self_hosted=true
turn_mode=0
`
	cfg := ParseConfigINI([]byte(ini))
	if !cfg.HasConfig || cfg.SignalServerHost != "rd.example.com" || cfg.SignalServerPort != 21116 || !cfg.EnableSelfHosted || cfg.TurnMode != TurnOff {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestCrossDeskCLIContracts(t *testing.T) {
	ctx := context.Background()

	// QueryStatus parses valid JSON envelope.
	r := &fakeRunner{stdout: `{"ok":true,"code":0,"error":null,"data":{"device_id":"012345678","online":false,"mode":"stopped","turn_mode":"off"}}`}
	cd := NewWithRunner(r)
	st, err := cd.QueryStatus(ctx, "crossdesk")
	if err != nil {
		t.Fatalf("QueryStatus: %v", err)
	}
	if st.DeviceID != "012345678" || st.Mode != "stopped" || st.TurnMode != TurnOff {
		t.Fatalf("unexpected status: %+v", st)
	}

	// SetTurnMode off sends exact CLI flag.
	r = &fakeRunner{stdout: `{"ok":true,"code":0,"error":null,"data":{}}`}
	cd = NewWithRunner(r)
	if err := cd.SetTurnMode(ctx, "crossdesk", TurnOff); err != nil {
		t.Fatalf("SetTurnMode off: %v", err)
	}
	if !slices.Equal(r.lastArgs, []string{"--device-set-turn", "off"}) {
		t.Fatalf("unexpected args: %v", r.lastArgs)
	}

	// SetPassword pipes secret via stdin and NEVER passes it in argv.
	r = &fakeRunner{stdout: `{"ok":true,"code":0,"error":null,"data":{}}`}
	cd = NewWithRunner(r)
	if err := cd.SetPassword(ctx, "crossdesk", "Xy98Za"); err != nil {
		t.Fatalf("SetPassword: %v", err)
	}
	if !slices.Equal(r.lastArgs, []string{"--device-set-password"}) {
		t.Fatalf("password leaked into argv: %v", r.lastArgs)
	}
	if r.lastStdin != "Xy98Za\n" {
		t.Fatalf("unexpected stdin: %q", r.lastStdin)
	}

	// Documented exit code 10 (ip_only) returns CLIError.
	r = &fakeRunner{stdout: `{"ok":false,"code":10,"error":"ip_only","data":null}`, exitCode: 10}
	cd = NewWithRunner(r)
	err = cd.SetTurnMode(ctx, "crossdesk", TurnOff)
	var cliErr *CLIError
	if !errors.As(err, &cliErr) || cliErr.Code != CodeIPOnly {
		t.Fatalf("expected CLIError(10), got %v", err)
	}
}

func TestDetectCustomBinaryReadsPortableConfig(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "CrossDesk.exe")
	if err := os.WriteFile(bin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "config.ini"), []byte("[Settings]\nturn_mode=0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cd := New()
	det := cd.Detect(bin)
	if !det.Found || det.Source != "custom" || det.BinaryPath != bin {
		t.Fatalf("unexpected detection: %+v", det)
	}
	if !det.Settings.HasConfig || det.Settings.TurnMode != TurnOff {
		t.Fatalf("expected portable config turn_mode=off, got %+v", det.Settings)
	}
}
