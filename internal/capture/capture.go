package capture

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Kut1nashi/winpeek/internal/window"
)

// Result describes a completed capture written to disk.
type Result struct {
	Path       string      `json:"path"`
	Width      int         `json:"width"`
	Height     int         `json:"height"`
	Method     string      `json:"method"`
	Bounds     window.Rect `json:"bounds"`
	WindowHWND string      `json:"window_hwnd,omitempty"`
	Title      string      `json:"title,omitempty"`
}

// ParseRegion parses "x,y,w,h" into a window.Rect.
func ParseRegion(s string) (window.Rect, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return window.Rect{}, fmt.Errorf("invalid region %q: expected x,y,w,h", s)
	}
	nums := make([]int, 4)
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return window.Rect{}, fmt.Errorf("invalid region value %q: %w", p, err)
		}
		nums[i] = v
	}
	if nums[2] <= 0 || nums[3] <= 0 {
		return window.Rect{}, fmt.Errorf("region width and height must be positive (got %dx%d)", nums[2], nums[3])
	}
	return window.Rect{X: nums[0], Y: nums[1], Width: nums[2], Height: nums[3]}, nil
}

// SavePNG encodes img to path as PNG, creating parent directories if needed.
func SavePNG(img image.Image, path string) error {
	if path == "" {
		return fmt.Errorf("output path is empty")
	}
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create png file: %w", err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode png: %w", encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close png file: %w", closeErr)
	}
	return nil
}

// IsNearlyBlack returns true if almost all sampled pixels have R,G,B <= 2.
func IsNearlyBlack(img *image.NRGBA) bool {
	if img == nil {
		return true
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return true
	}
	stepX := w / 32
	if stepX < 1 {
		stepX = 1
	}
	stepY := h / 32
	if stepY < 1 {
		stepY = 1
	}
	total := 0
	dark := 0
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		row := (y - b.Min.Y) * img.Stride
		for x := b.Min.X; x < b.Max.X; x += stepX {
			i := row + (x-b.Min.X)*4
			total++
			if img.Pix[i] <= 2 && img.Pix[i+1] <= 2 && img.Pix[i+2] <= 2 {
				dark++
			}
		}
	}
	return total > 0 && float64(dark)/float64(total) >= 0.995
}
