//go:build windows

package window

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

const (
	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
	processPerMonitorDPIAware            = 2

	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14

	th32csSnapProcess = 0x00000002
	invalidHandle     = ^uintptr(0)
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shcore   = syscall.NewLazyDLL("shcore.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procEnumWindows                   = user32.NewProc("EnumWindows")
	procIsWindowVisible               = user32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW          = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW                = user32.NewProc("GetWindowTextW")
	procGetClassNameW                 = user32.NewProc("GetClassNameW")
	procGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")

	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")

	procSetProcessDpiAwareness = shcore.NewProc("SetProcessDpiAwareness")

	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	procProcess32NextW           = kernel32.NewProc("Process32NextW")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

const maxPath = 260

type processEntry32W struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [maxPath]uint16
}

var (
	dpiOnce sync.Once

	enumMu       sync.Mutex
	enumCallback uintptr
	enumOnce     sync.Once
	enumResults  []Info
	enumProcMap  map[uint32]string
)

// EnableDPIAwareness enables Per-Monitor DPI Awareness V2, falling back to
// shcore SetProcessDpiAwareness when unavailable.
func EnableDPIAwareness() {
	dpiOnce.Do(func() {
		if err := procSetProcessDpiAwarenessContext.Find(); err == nil {
			r, _, _ := procSetProcessDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
			if r != 0 {
				return
			}
		}
		if err := procSetProcessDpiAwareness.Find(); err == nil {
			_, _, _ = procSetProcessDpiAwareness.Call(processPerMonitorDPIAware)
		}
	})
}

func getProcessNameMap() map[uint32]string {
	m := make(map[uint32]string)
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == invalidHandle {
		return m
	}
	defer procCloseHandle.Call(snap)

	var pe processEntry32W
	pe.Size = uint32(unsafe.Sizeof(pe))
	r, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	for r != 0 {
		m[pe.ProcessID] = syscall.UTF16ToString(pe.ExeFile[:])
		pe.Size = uint32(unsafe.Sizeof(pe))
		r, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	}
	return m
}

func getWindowText(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	ret, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), length+1)
	if ret == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:ret])
}

func getClassName(hwnd uintptr) string {
	var buf [256]uint16
	ret, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if ret == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:ret])
}

func isCloaked(hwnd uintptr) bool {
	if err := procDwmGetWindowAttribute.Find(); err != nil {
		return false
	}
	var cloaked uint32
	hr, _, _ := procDwmGetWindowAttribute.Call(
		hwnd,
		dwmwaCloaked,
		uintptr(unsafe.Pointer(&cloaked)),
		unsafe.Sizeof(cloaked),
	)
	return hr == 0 && cloaked != 0
}

func getBounds(hwnd uintptr) (Rect, bool) {
	var wr winRect
	if err := procDwmGetWindowAttribute.Find(); err == nil {
		hr, _, _ := procDwmGetWindowAttribute.Call(
			hwnd,
			dwmwaExtendedFrameBounds,
			uintptr(unsafe.Pointer(&wr)),
			unsafe.Sizeof(wr),
		)
		if hr == 0 {
			w := int(wr.Right - wr.Left)
			h := int(wr.Bottom - wr.Top)
			if w > 0 && h > 0 {
				return Rect{X: int(wr.Left), Y: int(wr.Top), Width: w, Height: h}, true
			}
		}
	}
	r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	if r == 0 {
		return Rect{}, false
	}
	w := int(wr.Right - wr.Left)
	h := int(wr.Bottom - wr.Top)
	if w <= 0 || h <= 0 {
		return Rect{}, false
	}
	return Rect{X: int(wr.Left), Y: int(wr.Top), Width: w, Height: h}, true
}

func enumWindowsProc(hwnd uintptr, _ uintptr) uintptr {
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible == 0 {
		return 1
	}
	if isCloaked(hwnd) {
		return 1
	}
	title := getWindowText(hwnd)
	if title == "" {
		return 1
	}
	bounds, ok := getBounds(hwnd)
	if !ok {
		return 1
	}
	className := getClassName(hwnd)
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	procName := enumProcMap[pid]

	enumResults = append(enumResults, Info{
		HWND:    uint64(hwnd),
		HWNDHex: fmt.Sprintf("0x%X", uint64(hwnd)),
		Title:   title,
		Class:   className,
		PID:     pid,
		Process: procName,
		Bounds:  bounds,
	})
	return 1
}

// List enumerates all visible, non-cloaked top-level windows with titles and
// physical DWM frame bounds.
func List() ([]Info, error) {
	EnableDPIAwareness()

	enumMu.Lock()
	defer enumMu.Unlock()

	enumOnce.Do(func() {
		enumCallback = syscall.NewCallback(enumWindowsProc)
	})

	enumResults = make([]Info, 0, 32)
	enumProcMap = getProcessNameMap()
	defer func() {
		enumProcMap = nil
	}()

	r, _, err := procEnumWindows.Call(enumCallback, 0)
	if r == 0 && len(enumResults) == 0 {
		return nil, fmt.Errorf("EnumWindows failed: %v", err)
	}
	out := make([]Info, len(enumResults))
	copy(out, enumResults)
	enumResults = nil
	return out, nil
}
