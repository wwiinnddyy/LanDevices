package av

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

//go:embed zavassets/landevices.zavdb.gz
var embeddedZavDB []byte

const (
	zavOpenAllowUnsigned = 1
	zavVerdictClean      = 0
	zavVerdictInfected   = 1
	zavVerdictLimited    = 2
	zavVerdictError      = 3
	zavScanDefault       = 0
	zavBuiltInRuleDesc   = "内置 8 规则 + 3 哈希（EICAR / Webshell / 挖矿 / 后门 / 窃密）"
)

// Matches include/zav.h `zav_open_opts` (48 bytes on 64-bit).
type zavOpenOpts struct {
	Size            uint32
	Flags           uint32
	MaxScanSize     uint64
	MaxFileSize     uint64
	MaxRecursion    uint32
	MaxFiles        uint32
	TrustedKeys     uintptr
	TrustedKeyCount uint32
	DetectPUA       uint32
}

// Matches include/zav.h `zav_result` (64 bytes on 64-bit).
type zavResult struct {
	Size             uint32
	Verdict          uint32
	LimitEvent       uint32
	Flags            uint32
	Offset           uint64
	BytesScanned     uint64
	Signature        *byte
	SignatureLen     uintptr
	ContainerPath    *byte
	ContainerPathLen uintptr
}

type zavLib interface {
	ABIVersion() uint32
	Version() uint32
	EngineOpen(dbPath string, opts *zavOpenOpts) (uintptr, int32, error)
	EngineRelease(eng uintptr)
	EngineReload(eng uintptr, dbPath string) int32
	ScratchNew(eng uintptr) (uintptr, int32, error)
	ScratchFree(scratch uintptr)
	ScanBuffer(scratch uintptr, data []byte, flags uint32, out *zavResult) int32
	ScanPath(scratch uintptr, path string, flags uint32, out *zavResult) int32
}

// ZavEngine embeds Zig zav (v0.5.5, MIT) directly in-process via zero-CGO FFI.
type ZavEngine struct {
	mu      sync.Mutex
	lib     zavLib
	eng     uintptr
	dbPath  string
	version string
	initErr error
	threats []Threat
	closed  bool
}

// NewZav creates the built-in in-process Zig zav antivirus engine.
func NewZav() *ZavEngine {
	return &ZavEngine{}
}

func (z *ZavEngine) Name() string { return "内置 ZAV (Zig)" }

func (z *ZavEngine) ensureInitLocked() error {
	if z.closed {
		return errors.New("内置 ZAV 引擎已关闭")
	}
	if z.lib != nil && z.eng != 0 {
		return nil
	}
	if z.initErr != nil {
		return z.initErr
	}

	lib, err := loadEmbeddedZavLib()
	if err != nil {
		z.initErr = err
		return err
	}

	dbPath, err := ensureZavDB()
	if err != nil {
		z.initErr = err
		return err
	}

	opts := zavOpenOpts{
		Size:  uint32(unsafe.Sizeof(zavOpenOpts{})),
		Flags: zavOpenAllowUnsigned,
	}
	eng, code, openErr := lib.EngineOpen(dbPath, &opts)
	if openErr != nil || code != 0 || eng == 0 {
		if openErr != nil {
			z.initErr = fmt.Errorf("打开内置特征库失败：%w", openErr)
		} else {
			z.initErr = fmt.Errorf("打开内置特征库失败（ZAV 状态码 %d）", code)
		}
		return z.initErr
	}

	v := lib.Version()
	z.lib = lib
	z.eng = eng
	z.dbPath = dbPath
	z.version = fmt.Sprintf("%d.%d.%d", v/10000, (v/100)%100, v%100)
	return nil
}

// Close releases the underlying mmap database mapping.
func (z *ZavEngine) Close() {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.lib != nil && z.eng != 0 {
		z.lib.EngineRelease(z.eng)
		z.eng = 0
	}
	z.closed = true
}

func (z *ZavEngine) Status(context.Context) Status {
	z.mu.Lock()
	defer z.mu.Unlock()
	if err := z.ensureInitLocked(); err != nil {
		return Status{
			EngineName: z.Name(),
			Available:  false,
			Enabled:    false,
			Detail:     err.Error(),
		}
	}
	return Status{
		EngineName:       z.Name(),
		Available:        true,
		Enabled:          true,
		RealTime:         false,
		SignatureVersion: "v" + z.version + " · MIT",
		SignatureUpdated: zavBuiltInRuleDesc,
		ThreatsCount:     len(z.threats),
		Detail:           fmt.Sprintf("已内置加载 Zig ZAV v%s（进程内零 CGO 直扫，无需安装外部杀软）", z.version),
	}
}

// ScanBuffer runs an in-process memory scan (used for tests and stream scanning).
func (z *ZavEngine) ScanBuffer(data []byte) (verdict uint32, signature string, err error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if err := z.ensureInitLocked(); err != nil {
		return zavVerdictError, "", err
	}
	scratch, code, sErr := z.lib.ScratchNew(z.eng)
	if sErr != nil || code != 0 || scratch == 0 {
		return zavVerdictError, "", fmt.Errorf("创建扫描缓存区失败（状态码 %d）", code)
	}
	defer z.lib.ScratchFree(scratch)

	var res zavResult
	res.Size = uint32(unsafe.Sizeof(zavResult{}))
	rc := z.lib.ScanBuffer(scratch, data, zavScanDefault, &res)
	if rc != 0 {
		return zavVerdictError, "", fmt.Errorf("ZAV 扫描调用失败（状态码 %d）", rc)
	}
	return res.Verdict, readCStringCopy(res.Signature, res.SignatureLen), nil
}

func (z *ZavEngine) Scan(ctx context.Context, typ ScanType, targetPath string) (ScanResult, error) {
	z.mu.Lock()
	if err := z.ensureInitLocked(); err != nil {
		z.mu.Unlock()
		return ScanResult{}, err
	}
	lib := z.lib
	eng := z.eng
	z.mu.Unlock()

	var roots []string
	switch typ {
	case ScanCustom:
		p := strings.TrimSpace(targetPath)
		if p == "" {
			return ScanResult{}, errors.New("请输入要扫描的文件或目录路径")
		}
		if _, err := os.Stat(p); err != nil {
			return ScanResult{}, fmt.Errorf("目标路径不可访问：%w", err)
		}
		roots = []string{p}
	case ScanQuick:
		roots = quickScanRoots()
	case ScanFull:
		roots = fullScanRoots()
	default:
		return ScanResult{}, fmt.Errorf("不支持的扫描类型：%q", typ)
	}
	if len(roots) == 0 {
		return ScanResult{}, errors.New("未找到可扫描的本地目录")
	}

	scratch, code, sErr := lib.ScratchNew(eng)
	if sErr != nil || code != 0 || scratch == 0 {
		return ScanResult{}, fmt.Errorf("创建 ZAV 扫描缓存失败（状态码 %d）", code)
	}
	defer lib.ScratchFree(scratch)

	start := time.Now()
	var scanned int
	var bytesTotal uint64
	var found []Threat
	maxFiles := 4000
	if typ == ScanFull {
		maxFiles = 20000
	}

	for _, root := range roots {
		if ctx.Err() != nil {
			return ScanResult{Type: typ, Target: targetPath, DurationMs: time.Since(start).Milliseconds()}, ctx.Err()
		}
		st, err := os.Stat(root)
		if err != nil {
			continue
		}
		scanOne := func(p string) {
			var res zavResult
			res.Size = uint32(unsafe.Sizeof(zavResult{}))
			rc := lib.ScanPath(scratch, p, zavScanDefault, &res)
			if rc != 0 {
				return
			}
			scanned++
			bytesTotal += res.BytesScanned
			if res.Verdict == zavVerdictInfected {
				sig := readCStringCopy(res.Signature, res.SignatureLen)
				if sig == "" {
					sig = "ZAV.Detection"
				}
				found = append(found, Threat{
					Name:     sig,
					Status:   "已检测",
					Resource: p,
					Time:     time.Now().Format("2006-01-02 15:04"),
				})
			}
		}

		if !st.IsDir() {
			scanOne(root)
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, wErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if wErr != nil || d.IsDir() {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if scanned >= maxFiles {
				return filepath.SkipAll
			}
			info, iErr := d.Info()
			if iErr != nil || info.Size() > 32<<20 {
				return nil
			}
			scanOne(p)
			return nil
		})
	}

	dur := time.Since(start).Milliseconds()
	if len(found) > 0 {
		z.mu.Lock()
		z.threats = append(found, z.threats...)
		if len(z.threats) > 100 {
			z.threats = z.threats[:100]
		}
		z.mu.Unlock()
	}

	mb := float64(bytesTotal) / (1024 * 1024)
	if len(found) == 0 {
		return ScanResult{
			Type:       typ,
			Target:     targetPath,
			Clean:      true,
			Output:     fmt.Sprintf("已扫描 %d 个文件（%.1f MB，耗时 %.1fs），未发现命中规则的威胁", scanned, mb, float64(dur)/1000.0),
			DurationMs: dur,
		}, nil
	}
	return ScanResult{
		Type:         typ,
		Target:       targetPath,
		Clean:        false,
		ThreatsFound: len(found),
		Output:       fmt.Sprintf("已扫描 %d 个文件（%.1f MB），发现 %d 项命中威胁，请在「威胁记录」查看", scanned, mb, len(found)),
		DurationMs:   dur,
	}, nil
}

func (z *ZavEngine) UpdateSignatures(context.Context) (string, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if err := z.ensureInitLocked(); err != nil {
		return "", err
	}
	custom := filepath.Join(zavCacheDir(), "main.zavdb")
	if st, err := os.Stat(custom); err == nil && !st.IsDir() {
		if rc := z.lib.EngineReload(z.eng, custom); rc != 0 {
			return "", fmt.Errorf("热重载自定义特征库失败（状态码 %d）", rc)
		}
		z.dbPath = custom
		return "已热重载本地更新的特征库：" + custom, nil
	}
	return "当前内置规则库已就绪（" + zavBuiltInRuleDesc + "）；可将新编译的 main.zavdb 放入 " + zavCacheDir() + " 热重载", nil
}

func (z *ZavEngine) ListThreats(context.Context) ([]Threat, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	out := make([]Threat, len(z.threats))
	copy(out, z.threats)
	return out, nil
}

func readCStringCopy(ptr *byte, length uintptr) string {
	if ptr == nil || length == 0 {
		return ""
	}
	// Safety cap to avoid corrupt length reads.
	if length > 4096 {
		length = 4096
	}
	return strings.Clone(unsafe.String(ptr, int(length)))
}

func zavCacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "LanDevices", "zav")
}

func ensureZavDB() (string, error) {
	custom := filepath.Join(zavCacheDir(), "main.zavdb")
	if st, err := os.Stat(custom); err == nil && !st.IsDir() {
		return custom, nil
	}
	return ensureEmbeddedFile("landevices.zavdb", embeddedZavDB)
}

func ensureEmbeddedFile(name string, gzBytes []byte) (string, error) {
	dir := zavCacheDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建 ZAV 缓存目录失败：%w", err)
	}
	sum := sha256.Sum256(gzBytes)
	tag := hex.EncodeToString(sum[:6])
	outPath := filepath.Join(dir, tag+"-"+name)
	if st, err := os.Stat(outPath); err == nil && !st.IsDir() && st.Size() > 0 {
		return outPath, nil
	}

	gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
	if err != nil {
		return "", fmt.Errorf("解压内置 %s 失败：%w", name, err)
	}
	defer gr.Close()

	tmpPath := outPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", fmt.Errorf("写入内置 %s 失败：%w", name, err)
	}
	if _, err := io.Copy(f, gr); err != nil {
		f.Close()
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("释放内置 %s 失败：%w", name, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return outPath, nil
}

func quickScanRoots() []string {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, sub := range []string{"Downloads", "Desktop"} {
			p := filepath.Join(home, sub)
			if st, sErr := os.Stat(p); sErr == nil && st.IsDir() {
				roots = append(roots, p)
			}
		}
	}
	if tmp := os.TempDir(); tmp != "" {
		roots = append(roots, tmp)
	}
	return roots
}

func fullScanRoots() []string {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		roots = append(roots, home)
	}
	if tmp := os.TempDir(); tmp != "" && runtime.GOOS != "windows" {
		roots = append(roots, tmp)
	}
	return roots
}
