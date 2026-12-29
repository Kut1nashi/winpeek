package capture

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kut1nashi/winpeek/internal/window"
)

func TestParseRegion(t *testing.T) {
	r, err := ParseRegion("10,20,300,200")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r != (window.Rect{X: 10, Y: 20, Width: 300, Height: 200}) {
		t.Fatalf("got %+v", r)
	}
	if _, err := ParseRegion("1,2,0,10"); err == nil {
		t.Fatalf("expected error for zero width")
	}
}

func TestIsNearlyBlack(t *testing.T) {
	black := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for i := 3; i < len(black.Pix); i += 4 {
		black.Pix[i] = 255
	}
	if !IsNearlyBlack(black) {
		t.Fatalf("expected black image to be detected")
	}
	black.SetNRGBA(50, 50, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	bright := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for i := 0; i < len(bright.Pix); i += 4 {
		bright.Pix[i] = 240
		bright.Pix[i+1] = 240
		bright.Pix[i+2] = 240
		bright.Pix[i+3] = 255
	}
	if IsNearlyBlack(bright) {
		t.Fatalf("expected bright image not to be black")
	}
}

func TestCaptureRegionLive(t *testing.T) {
	vb, err := VirtualScreenBounds()
	if err != nil {
		t.Fatalf("VirtualScreenBounds() failed: %v", err)
	}
	t.Logf("Virtual screen bounds: %+v", vb)

	rect := window.Rect{X: 0, Y: 0, Width: 200, Height: 120}
	img, err := Region(rect)
	if err != nil {
		t.Fatalf("Region() failed: %v", err)
	}
	if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 120 {
		t.Fatalf("got %dx%d, want 200x120", img.Bounds().Dx(), img.Bounds().Dy())
	}

	outPath := filepath.Join(t.TempDir(), "region.png")
	if err := SavePNG(img, outPath); err != nil {
		t.Fatalf("SavePNG() failed: %v", err)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open saved png: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("png.Decode() failed: %v", err)
	}
	if decoded.Bounds().Dx() != 200 || decoded.Bounds().Dy() != 120 {
		t.Fatalf("decoded png %dx%d, want 200x120", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
	t.Logf("Captured region PNG verified: %s (%dx%d)", outPath, decoded.Bounds().Dx(), decoded.Bounds().Dy())
}
