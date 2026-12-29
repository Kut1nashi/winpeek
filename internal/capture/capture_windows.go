//go:build windows

package capture

import (
	"fmt"
	"image"
	"syscall"
	"unsafe"

	"github.com/Kut1nashi/winpeek/internal/window"
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	srccopy    = 0x00CC0020
	captureblt = 0x40000000

	pwRenderFullContent = 0x00000002

	biRGB       = 0
	dibRGBColor = 0
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")

	procGetDC            = user32.NewProc("GetDC")
	procReleaseDC        = user32.NewProc("ReleaseDC")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procPrintWindow      = user32.NewProc("PrintWindow")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

// VirtualScreenBounds returns the bounding rectangle spanning all monitors.
func VirtualScreenBounds() (window.Rect, error) {
	window.EnableDPIAwareness()
	x, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	y, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	w, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
	h, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
	rect := window.Rect{
		X:      int(int32(x)),
		Y:      int(int32(y)),
		Width:  int(int32(w)),
		Height: int(int32(h)),
	}
	if rect.Width <= 0 || rect.Height <= 0 {
		return window.Rect{}, fmt.Errorf("invalid virtual screen bounds: %+v", rect)
	}
	return rect, nil
}

func dibToNRGBA(hdc uintptr, hbm uintptr, width, height int) (*image.NRGBA, error) {
	var bi bitmapInfo
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	bi.Header.Width = int32(width)
	bi.Header.Height = -int32(height) // negative for top-down DIB
	bi.Header.Planes = 1
	bi.Header.BitCount = 32
	bi.Header.Compression = biRGB

	buf := make([]byte, width*height*4)
	lines, _, err := procGetDIBits.Call(
		hdc,
		hbm,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColor,
	)
	if lines == 0 {
		return nil, fmt.Errorf("GetDIBits failed: %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(buf); i += 4 {
		img.Pix[i] = buf[i+2]   // R
		img.Pix[i+1] = buf[i+1] // G
		img.Pix[i+2] = buf[i]   // B
		img.Pix[i+3] = 255      // Opaque alpha
	}
	return img, nil
}

// Region captures a physical pixel rectangle from the desktop DC.
func Region(rect window.Rect) (*image.NRGBA, error) {
	window.EnableDPIAwareness()
	if rect.Width <= 0 || rect.Height <= 0 {
		return nil, fmt.Errorf("region dimensions must be positive (got %dx%d)", rect.Width, rect.Height)
	}

	screenDC, _, err := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("GetDC(0) failed: %v", err)
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, err := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed: %v", err)
	}
	defer procDeleteDC.Call(memDC)

	hbm, _, err := procCreateCompatibleBitmap.Call(screenDC, uintptr(rect.Width), uintptr(rect.Height))
	if hbm == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed: %v", err)
	}
	defer procDeleteObject.Call(hbm)

	oldObj, _, _ := procSelectObject.Call(memDC, hbm)
	if oldObj != 0 {
		defer procSelectObject.Call(memDC, oldObj)
	}

	r, _, err := procBitBlt.Call(
		memDC, 0, 0,
		uintptr(rect.Width), uintptr(rect.Height),
		screenDC, uintptr(rect.X), uintptr(rect.Y),
		srccopy|captureblt,
	)
	if r == 0 {
		return nil, fmt.Errorf("BitBlt failed: %v", err)
	}

	return dibToNRGBA(memDC, hbm, rect.Width, rect.Height)
}

// Screen captures the entire virtual screen spanning all monitors.
func Screen() (*image.NRGBA, window.Rect, error) {
	bounds, err := VirtualScreenBounds()
	if err != nil {
		return nil, window.Rect{}, err
	}
	img, err := Region(bounds)
	if err != nil {
		return nil, window.Rect{}, err
	}
	return img, bounds, nil
}

// Window captures the specified window using PrintWindow(PW_RENDERFULLCONTENT).
// If screenFallback is true and PrintWindow fails or yields an all-black frame,
// it falls back to cropping the window's DWM bounds from the desktop DC.
func Window(info window.Info, screenFallback bool) (*image.NRGBA, string, error) {
	window.EnableDPIAwareness()
	w, h := info.Bounds.Width, info.Bounds.Height
	if w <= 0 || h <= 0 {
		return nil, "", fmt.Errorf("invalid window bounds: %+v", info.Bounds)
	}

	hwnd := uintptr(info.HWND)
	winDC, _, _ := procGetDC.Call(hwnd)
	if winDC == 0 {
		winDC, _, _ = procGetDC.Call(0)
		if winDC != 0 {
			defer procReleaseDC.Call(0, winDC)
		}
	} else {
		defer procReleaseDC.Call(hwnd, winDC)
	}

	if winDC != 0 {
		memDC, _, _ := procCreateCompatibleDC.Call(winDC)
		if memDC != 0 {
			defer procDeleteDC.Call(memDC)
			hbm, _, _ := procCreateCompatibleBitmap.Call(winDC, uintptr(w), uintptr(h))
			if hbm != 0 {
				defer procDeleteObject.Call(hbm)
				oldObj, _, _ := procSelectObject.Call(memDC, hbm)
				if oldObj != 0 {
					defer procSelectObject.Call(memDC, oldObj)
				}
				r, _, _ := procPrintWindow.Call(hwnd, memDC, pwRenderFullContent)
				if r != 0 {
					img, err := dibToNRGBA(memDC, hbm, w, h)
					if err == nil && (!screenFallback || !IsNearlyBlack(img)) {
						return img, "PrintWindow(PW_RENDERFULLCONTENT)", nil
					}
				}
			}
		}
	}

	if !screenFallback {
		return nil, "", fmt.Errorf("PrintWindow failed for hwnd %s (retry with --screen-fallback)", info.HWNDHex)
	}
	img, err := Region(info.Bounds)
	if err != nil {
		return nil, "", fmt.Errorf("screen fallback failed: %w", err)
	}
	return img, "BitBlt(screen-fallback)", nil
}
