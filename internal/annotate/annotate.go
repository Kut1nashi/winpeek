package annotate

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"github.com/Kut1nashi/winpeek/internal/ocr"
)

var palette = []color.NRGBA{
	{R: 229, G: 57, B: 53, A: 255},  // red
	{R: 30, G: 136, B: 229, A: 255}, // blue
	{R: 67, G: 160, B: 71, A: 255},  // green
	{R: 251, G: 140, B: 0, A: 255},  // orange
	{R: 142, G: 36, B: 170, A: 255}, // purple
	{R: 0, G: 172, B: 193, A: 255},  // cyan
}

// IndexItem maps a visual badge ID to recognized text and coordinates.
type IndexItem struct {
	ID     int       `json:"id"`
	Text   string    `json:"text"`
	BBox   ocr.BBox  `json:"bbox"`
	Center ocr.Point `json:"center"`
}

func fillRect(dst *image.NRGBA, x0, y0, x1, y1 int, col color.NRGBA) {
	b := dst.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			dst.SetNRGBA(x, y, col)
		}
	}
}

func drawBorder(dst *image.NRGBA, x, y, w, h, thickness int, col color.NRGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	x1 := x + w
	y1 := y + h
	fillRect(dst, x, y, x1, y+thickness, col)
	fillRect(dst, x, y1-thickness, x1, y1, col)
	fillRect(dst, x, y, x+thickness, y1, col)
	fillRect(dst, x1-thickness, y, x1, y1, col)
}

// RenderImage draws high-contrast bounding boxes and numbered badges [1], [2]...
// for each OCR line onto a copy of src.
func RenderImage(src image.Image, lines []ocr.Line) (*image.NRGBA, []IndexItem) {
	b := src.Bounds()
	dst := image.NewNRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)

	scale := 2
	border := 2
	if b.Dx() >= 1920 || b.Dy() >= 1080 {
		scale = 3
		border = 3
	}

	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	index := make([]IndexItem, 0, len(lines))

	for i, line := range lines {
		col := palette[i%len(palette)]
		bx, by, bw, bh := line.BBox.X, line.BBox.Y, line.BBox.W, line.BBox.H
		drawBorder(dst, bx, by, bw, bh, border, col)

		label := fmt.Sprintf("[%d]", line.ID)
		tw, th := MeasureText(label, scale)
		pad := 3 * scale / 2
		badgeW := tw + pad*2
		badgeH := th + pad*2

		labelX := bx
		labelY := by - badgeH
		if labelY < b.Min.Y {
			labelY = by
		}
		if labelX+badgeW > b.Max.X {
			labelX = b.Max.X - badgeW
		}
		if labelX < b.Min.X {
			labelX = b.Min.X
		}

		fillRect(dst, labelX, labelY, labelX+badgeW, labelY+badgeH, col)
		DrawText(dst, label, labelX+pad, labelY+pad, scale, white)

		index = append(index, IndexItem{
			ID:     line.ID,
			Text:   line.Text,
			BBox:   line.BBox,
			Center: line.Center,
		})
	}
	return dst, index
}

// RenderFile loads an image from inputPath, annotates it using lines, and saves
// the annotated PNG to outputPath.
func RenderFile(inputPath string, outputPath string, lines []ocr.Line) ([]IndexItem, error) {
	f, err := os.Open(inputPath)
	if err != nil {
		return nil, fmt.Errorf("open source image: %w", err)
	}
	img, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr != nil {
		return nil, fmt.Errorf("decode source image: %w", decErr)
	}

	annotated, index := RenderImage(img, lines)

	dir := filepath.Dir(outputPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create annotate directory: %w", err)
		}
	}
	out, err := os.Create(outputPath)
	if err != nil {
		return nil, fmt.Errorf("create annotated png: %w", err)
	}
	encErr := png.Encode(out, annotated)
	closeErr := out.Close()
	if encErr != nil {
		return nil, fmt.Errorf("encode annotated png: %w", encErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close annotated png: %w", closeErr)
	}
	return index, nil
}
