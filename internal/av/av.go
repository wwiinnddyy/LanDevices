package av

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

// ScanType selects the antivirus scan scope.
type ScanType string

const (
	ScanQuick  ScanType = "quick"
	ScanFull   ScanType = "full"
	ScanCustom ScanType = "custom"
)

// ErrNotAvailable indicates the platform AV backend is absent or not yet active.
var ErrNotAvailable = errors.New("当前平台杀毒引擎不可用或未启用")

// Status summarizes real local antivirus engine state.
type Status struct {
	EngineName       string
	Available        bool
	Enabled          bool
	RealTime         bool
	SignatureVersion string
	SignatureUpdated string
	LastQuickScan    string
	LastFullScan     string
	ThreatsCount     int
	Detail           string
}

// Threat represents a real detection reported by the platform engine.
type Threat struct {
	Name     string
	Status   string
	Resource string
	Time     string
}

// ScanResult reports the outcome of a single scan run.
type ScanResult struct {
	Type         ScanType
	Target       string
	Clean        bool
	ThreatsFound int
	Output       string
	DurationMs   int64
}

// ScanProgress reports live progress while a scan traverses local files.
type ScanProgress struct {
	ScannedFiles int
	MaxFiles     int
	BytesScanned uint64
	ThreatsFound int
	CurrentPath  string
}

// QuarantineItem describes a threat file safely isolated inside the quarantine vault.
type QuarantineItem struct {
	ID            string `json:"id"`
	ThreatName    string `json:"threat_name"`
	OrigPath      string `json:"orig_path"`
	SizeBytes     int64  `json:"size_bytes"`
	SHA256        string `json:"sha256"`
	QuarantinedAt string `json:"quarantined_at"`
}

// ProgressScanner is optionally implemented by engines that emit live scan progress.
type ProgressScanner interface {
	ScanWithProgress(ctx context.Context, typ ScanType, targetPath string, onProgress func(ScanProgress)) (ScanResult, error)
}

// QuarantineManager is optionally implemented by engines backed by a local quarantine vault.
type QuarantineManager interface {
	QuarantineThreat(origPath, threatName string) (QuarantineItem, error)
	ListQuarantine() ([]QuarantineItem, error)
	RestoreQuarantine(id string) (string, error)
	DeleteQuarantine(id string) error
}

// RuleURLUpdater is optionally implemented by engines that fetch SHA-256-verified updates from a server.
type RuleURLUpdater interface {
	UpdateSignaturesFromURL(ctx context.Context, serverBaseURL string) (string, error)
}

// Runner abstracts external command execution for deterministic unit tests.
type Runner interface {
	Run(ctx context.Context, exe string, args []string) (stdout, stderr []byte, exitCode int, err error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, exe string, args []string) ([]byte, []byte, int, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			return outBuf.Bytes(), errBuf.Bytes(), -1, err
		}
	}
	return outBuf.Bytes(), errBuf.Bytes(), code, nil
}

// Engine defines the antivirus backend interface.
// Currently both Windows and Linux run the built-in ZAV engine exclusively.
type Engine interface {
	Name() string
	Status(ctx context.Context) Status
	Scan(ctx context.Context, typ ScanType, targetPath string) (ScanResult, error)
	UpdateSignatures(ctx context.Context) (string, error)
	ListThreats(ctx context.Context) ([]Threat, error)
}

// EngineOption describes a selectable antivirus backend on the current OS.
type EngineOption struct {
	ID    string
	Label string
}

// New returns the default built-in antivirus engine (Zig zav).
func New() Engine {
	return newPlatformEngine()
}

// AvailableEngines returns all antivirus backends supported on the current OS.
func AvailableEngines() []EngineOption {
	return platformEngines()
}

// NewByID instantiates an engine by ID (currently always returns the built-in ZAV engine).
func NewByID(id string) Engine {
	return newPlatformEngineByID(id)
}
