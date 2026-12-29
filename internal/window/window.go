package window

import (
	"fmt"
	"strconv"
	"strings"
)

// Rect represents a rectangle in physical screen pixels.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Info describes a top-level visible window.
type Info struct {
	HWND    uint64 `json:"hwnd"`
	HWNDHex string `json:"hwnd_hex"`
	Title   string `json:"title"`
	Class   string `json:"class"`
	PID     uint32 `json:"pid"`
	Process string `json:"process"`
	Bounds  Rect   `json:"bounds"`
	Cloaked bool   `json:"cloaked,omitempty"`
}

// Selector specifies how to locate a window.
type Selector struct {
	Title string
	PID   uint32
	HWND  uint64
}

// ParseHWND parses a decimal or 0x-prefixed hexadecimal HWND string.
func ParseHWND(s string) (uint64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return 0, fmt.Errorf("empty hwnd")
	}
	base := 10
	if strings.HasPrefix(raw, "0x") || strings.HasPrefix(raw, "0X") {
		raw = raw[2:]
		base = 16
	}
	val, err := strconv.ParseUint(raw, base, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid hwnd %q: %w", s, err)
	}
	if val == 0 {
		return 0, fmt.Errorf("hwnd must be non-zero")
	}
	return val, nil
}

// Filter returns windows matching the case-insensitive substring across title, process, or class.
func Filter(windows []Info, query string) []Info {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return windows
	}
	out := make([]Info, 0, len(windows))
	for _, w := range windows {
		if strings.Contains(strings.ToLower(w.Title), q) ||
			strings.Contains(strings.ToLower(w.Process), q) ||
			strings.Contains(strings.ToLower(w.Class), q) {
			out = append(out, w)
		}
	}
	return out
}

// Match finds the first window matching the given selector.
func Match(windows []Info, sel Selector) (Info, error) {
	if sel.HWND != 0 {
		for _, w := range windows {
			if w.HWND == sel.HWND {
				return w, nil
			}
		}
		return Info{}, fmt.Errorf("window with hwnd 0x%X not found", sel.HWND)
	}
	if sel.PID != 0 {
		for _, w := range windows {
			if w.PID == sel.PID {
				return w, nil
			}
		}
		return Info{}, fmt.Errorf("window with pid %d not found", sel.PID)
	}
	q := strings.ToLower(strings.TrimSpace(sel.Title))
	if q == "" {
		return Info{}, fmt.Errorf("window selector is empty: specify title, pid, or hwnd")
	}
	for _, w := range windows {
		if strings.Contains(strings.ToLower(w.Title), q) {
			return w, nil
		}
	}
	for _, w := range windows {
		if strings.Contains(strings.ToLower(w.Process), q) {
			return w, nil
		}
	}
	return Info{}, fmt.Errorf("no visible window matching %q", sel.Title)
}
