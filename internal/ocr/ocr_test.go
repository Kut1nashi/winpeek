package ocr

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSyntheticTextPNG(t *testing.T, text string, path string) (int, int) {
	t.Helper()
	w, h := 960, 220
	ps := `Add-Type -AssemblyName System.Drawing
$bmp = New-Object System.Drawing.Bitmap(960, 220)
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.Clear([System.Drawing.Color]::White)
$g.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAlias
$font = New-Object System.Drawing.Font('Segoe UI', 48, [System.Drawing.FontStyle]::Bold)
$brush = [System.Drawing.Brushes]::Black
$g.DrawString($env:WP_TEXT, $font, $brush, 40, 60)
$bmp.Save($env:WP_OUT, [System.Drawing.Imaging.ImageFormat]::Png)
$font.Dispose(); $g.Dispose(); $bmp.Dispose()`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodePowerShellCommand(ps))
	cmd.Env = append(cmd.Environ(), "WP_TEXT="+text, "WP_OUT="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("render synthetic png failed: %v: %s", err, string(out))
	}
	return w, h
}

func TestListLanguagesLive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	langs, err := ListLanguages(ctx)
	if err != nil {
		t.Fatalf("ListLanguages() failed: %v", err)
	}
	if len(langs) == 0 {
		t.Fatalf("expected at least one installed Windows OCR language pack")
	}
	t.Logf("Installed OCR languages (%d): %+v", len(langs), langs)
}

func TestRecognizeSyntheticImageLive(t *testing.T) {
	imgPath := filepath.Join(t.TempDir(), "hello.png")
	w, h := writeSyntheticTextPNG(t, "HELLO WINPEEK 2026", imgPath)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	start := time.Now()
	res, err := RecognizeImage(ctx, imgPath, "en-GB")
	elapsed := time.Since(start)
	if err != nil {
		res, err = RecognizeImage(ctx, imgPath, "auto")
		if err != nil {
			t.Fatalf("RecognizeImage() failed: %v", err)
		}
	}

	upper := strings.ToUpper(res.FullText)
	t.Logf("OCR lang=%s elapsed=%s text=%q lines=%d", res.Language, elapsed, res.FullText, len(res.Lines))
	if !strings.Contains(upper, "HELLO") || !strings.Contains(upper, "WINPEEK") || !strings.Contains(upper, "2026") {
		t.Fatalf("expected OCR text to contain HELLO WINPEEK 2026, got %q", res.FullText)
	}
	if len(res.Lines) == 0 {
		t.Fatalf("expected at least 1 OCR line")
	}
	for _, line := range res.Lines {
		if line.BBox.X < 0 || line.BBox.Y < 0 || line.BBox.X+line.BBox.W > w+2 || line.BBox.Y+line.BBox.H > h+2 {
			t.Fatalf("line bbox out of bounds (%dx%d): %+v", w, h, line)
		}
	}
}
