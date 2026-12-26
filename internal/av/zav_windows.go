//go:build windows && amd64

package av

import (
	_ "embed"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

//go:embed zavassets/zav-windows-amd64.dll.gz
var embeddedZavDLL []byte

type winZavLib struct {
	dll           *syscall.LazyDLL
	abiVersion    *syscall.LazyProc
	versionV1     *syscall.LazyProc
	engineOpen    *syscall.LazyProc
	engineRelease *syscall.LazyProc
	engineReload  *syscall.LazyProc
	scratchNew    *syscall.LazyProc
	scratchFree   *syscall.LazyProc
	scanBuffer    *syscall.LazyProc
	scanPath      *syscall.LazyProc
}

func loadEmbeddedZavLib() (zavLib, error) {
	dllPath, err := ensureEmbeddedFile("zav.dll", embeddedZavDLL)
	if err != nil {
		return nil, err
	}
	dll := syscall.NewLazyDLL(dllPath)
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("加载内置 zav.dll 失败：%w", err)
	}
	return &winZavLib{
		dll:           dll,
		abiVersion:    dll.NewProc("zav_abi_version"),
		versionV1:     dll.NewProc("zav_version_v1"),
		engineOpen:    dll.NewProc("zav_engine_open"),
		engineRelease: dll.NewProc("zav_engine_release"),
		engineReload:  dll.NewProc("zav_engine_reload"),
		scratchNew:    dll.NewProc("zav_scratch_new"),
		scratchFree:   dll.NewProc("zav_scratch_free"),
		scanBuffer:    dll.NewProc("zav_scan_buffer"),
		scanPath:      dll.NewProc("zav_scan_path"),
	}, nil
}

func (w *winZavLib) ABIVersion() uint32 {
	r, _, _ := w.abiVersion.Call()
	return uint32(r)
}

func (w *winZavLib) Version() uint32 {
	r, _, _ := w.versionV1.Call()
	return uint32(r)
}

func (w *winZavLib) EngineOpen(dbPath string, opts *zavOpenOpts) (uintptr, int32, error) {
	p, err := syscall.BytePtrFromString(dbPath)
	if err != nil {
		return 0, 0, err
	}
	var out uintptr
	r, _, _ := w.engineOpen.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(opts)),
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(p)
	runtime.KeepAlive(opts)
	runtime.KeepAlive(&out)
	return out, int32(r), nil
}

func (w *winZavLib) EngineRelease(eng uintptr) {
	_, _, _ = w.engineRelease.Call(eng)
}

func (w *winZavLib) EngineReload(eng uintptr, dbPath string) int32 {
	p, err := syscall.BytePtrFromString(dbPath)
	if err != nil {
		return 1
	}
	r, _, _ := w.engineReload.Call(eng, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return int32(r)
}

func (w *winZavLib) ScratchNew(eng uintptr) (uintptr, int32, error) {
	var out uintptr
	r, _, _ := w.scratchNew.Call(eng, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(&out)
	return out, int32(r), nil
}

func (w *winZavLib) ScratchFree(scratch uintptr) {
	_, _, _ = w.scratchFree.Call(scratch)
}

func (w *winZavLib) ScanBuffer(scratch uintptr, data []byte, flags uint32, out *zavResult) int32 {
	var ptr uintptr
	if len(data) > 0 {
		ptr = uintptr(unsafe.Pointer(&data[0]))
	}
	r, _, _ := w.scanBuffer.Call(
		scratch,
		ptr,
		uintptr(len(data)),
		uintptr(flags),
		uintptr(unsafe.Pointer(out)),
	)
	runtime.KeepAlive(data)
	runtime.KeepAlive(out)
	return int32(r)
}

func (w *winZavLib) ScanPath(scratch uintptr, path string, flags uint32, out *zavResult) int32 {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return 1
	}
	r, _, _ := w.scanPath.Call(
		scratch,
		uintptr(unsafe.Pointer(p)),
		uintptr(flags),
		uintptr(unsafe.Pointer(out)),
	)
	runtime.KeepAlive(p)
	runtime.KeepAlive(out)
	return int32(r)
}
