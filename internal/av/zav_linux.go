//go:build linux && amd64

package av

import (
	_ "embed"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

//go:embed zavassets/libzav-linux-amd64.so.gz
var embeddedZavSO []byte

type linuxZavLib struct {
	abiVersion    func() uint32
	versionV1     func() uint32
	engineOpen    func(dbPath string, opts *zavOpenOpts, out *uintptr) int32
	engineRelease func(eng uintptr)
	engineReload  func(eng uintptr, dbPath string) int32
	scratchNew    func(eng uintptr, out *uintptr) int32
	scratchFree   func(scratch uintptr)
	scanBuffer    func(scratch uintptr, data uintptr, length uintptr, flags uint32, out *zavResult) int32
	scanPath      func(scratch uintptr, path string, flags uint32, out *zavResult) int32
}

func loadEmbeddedZavLib() (zavLib, error) {
	soPath, err := ensureEmbeddedFile("libzav.so", embeddedZavSO)
	if err != nil {
		return nil, err
	}
	handle, err := purego.Dlopen(soPath, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("加载内置 libzav.so 失败：%w", err)
	}
	l := &linuxZavLib{}
	purego.RegisterLibFunc(&l.abiVersion, handle, "zav_abi_version")
	purego.RegisterLibFunc(&l.versionV1, handle, "zav_version_v1")
	purego.RegisterLibFunc(&l.engineOpen, handle, "zav_engine_open")
	purego.RegisterLibFunc(&l.engineRelease, handle, "zav_engine_release")
	purego.RegisterLibFunc(&l.engineReload, handle, "zav_engine_reload")
	purego.RegisterLibFunc(&l.scratchNew, handle, "zav_scratch_new")
	purego.RegisterLibFunc(&l.scratchFree, handle, "zav_scratch_free")
	purego.RegisterLibFunc(&l.scanBuffer, handle, "zav_scan_buffer")
	purego.RegisterLibFunc(&l.scanPath, handle, "zav_scan_path")
	return l, nil
}

func (l *linuxZavLib) ABIVersion() uint32 { return l.abiVersion() }
func (l *linuxZavLib) Version() uint32    { return l.versionV1() }

func (l *linuxZavLib) EngineOpen(dbPath string, opts *zavOpenOpts) (uintptr, int32, error) {
	var out uintptr
	rc := l.engineOpen(dbPath, opts, &out)
	return out, rc, nil
}

func (l *linuxZavLib) EngineRelease(eng uintptr) { l.engineRelease(eng) }
func (l *linuxZavLib) EngineReload(eng uintptr, dbPath string) int32 {
	return l.engineReload(eng, dbPath)
}

func (l *linuxZavLib) ScratchNew(eng uintptr) (uintptr, int32, error) {
	var out uintptr
	rc := l.scratchNew(eng, &out)
	return out, rc, nil
}

func (l *linuxZavLib) ScratchFree(scratch uintptr) { l.scratchFree(scratch) }

func (l *linuxZavLib) ScanBuffer(scratch uintptr, data []byte, flags uint32, out *zavResult) int32 {
	var ptr uintptr
	if len(data) > 0 {
		ptr = uintptr(unsafe.Pointer(&data[0]))
	}
	rc := l.scanBuffer(scratch, ptr, uintptr(len(data)), flags, out)
	runtime.KeepAlive(data)
	return rc
}

func (l *linuxZavLib) ScanPath(scratch uintptr, path string, flags uint32, out *zavResult) int32 {
	return l.scanPath(scratch, path, flags, out)
}
