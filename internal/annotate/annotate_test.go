package annotate

import (
	"context"
	"encoding/base64"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Kut1nashi/winpeek/internal/ocr"
)

func encodePS(script string) string {
	u16 := utf16.Encode([]rune(script))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func TestAnnotateEndToEndLive(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "input.png")
	outPath := filepath.Join(dir, "annotated.png")

	const w, h = 960, 220
	text := "HELLO WINPEEK 2026"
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
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodePS(ps))
	cmd.Env = append(os.Environ(), "WP_TEXT="+text, "WP_OUT="+srcPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("render input png failed: %v: %s", err, string(out))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := ocr.RecognizeImage(ctx, srcPath, "en-GB")
	if err != nil {
		res, err = ocr.RecognizeImage(ctx, srcPath, "auto")
		if err != nil {
			t.Fatalf("ocr failed: %v", err)
		}
	}
	upper := strings.ToUpper(res.FullText)
	if !strings.Contains(upper, "HELLO") || !strings.Contains(upper, "WINPEEK") {
		t.Fatalf("unexpected ocr text: %q", res.FullText)
	}

	index, err := RenderFile(srcPath, outPath, res.Lines)
	if err != nil {
		t.Fatalf("RenderFile failed: %v", err)
	}
	if len(index) != len(res.Lines) || len(index) == 0 {
		t.Fatalf("unexpected index: %+v", index)
	}

	af, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open annotated png: %v", err)
	}
	defer af.Close()
	decoded, err := png.Decode(af)
	if err != nil {
		t.Fatalf("decode annotated png: %v", err)
	}
	if decoded.Bounds().Dx() != w || decoded.Bounds().Dy() != h {
		t.Fatalf("annotated dims %dx%d != %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy(), w, h)
	}
	t.Logf("Annotated PNG verified: %dx%d, %d badges, text=%q", w, h, len(index), res.FullText)
}
