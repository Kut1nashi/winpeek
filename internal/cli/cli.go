package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Kut1nashi/winpeek/internal/annotate"
	"github.com/Kut1nashi/winpeek/internal/capture"
	"github.com/Kut1nashi/winpeek/internal/mcp"
	"github.com/Kut1nashi/winpeek/internal/ocr"
	"github.com/Kut1nashi/winpeek/internal/window"
)

const Version = "0.1.0"

// Run executes the winpeek CLI with the provided arguments (excluding argv[0]).
func Run(args []string) int {
	if len(args) == 0 {
		printHelp()
		return 0
	}

	sub := args[0]
	rest := args[1:]

	var err error
	switch sub {
	case "windows":
		err = runWindows(rest)
	case "capture":
		err = runCapture(rest)
	case "ocr":
		err = runOCR(rest)
	case "languages":
		err = runLanguages(rest)
	case "mcp":
		err = runMCP()
	case "version", "--version", "-v":
		fmt.Printf("winpeek %s\n", Version)
	case "help", "--help", "-h":
		printHelp()
	default:
		err = fmt.Errorf("unknown command %q (run 'winpeek help' for usage)", sub)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func printHelp() {
	fmt.Print(`winpeek - native Windows window enumeration, DPI-aware capture, offline WinRT OCR, and stdio MCP server

Usage:
  winpeek windows [--filter <text>] [--json]
  winpeek capture (--window <title> | --pid <pid> | --hwnd <hex> | --region x,y,w,h | --screen) --out <shot.png> [--screen-fallback] [--json]
  winpeek ocr (--image <file> | --window <title> | --region x,y,w,h) [--lang auto|<tag>] [--annotate <out.png>] [--screen-fallback] [--json]
  winpeek languages [--json]
  winpeek mcp
  winpeek version
  winpeek help
`)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func runWindows(args []string) error {
	fs := flag.NewFlagSet("windows", flag.ContinueOnError)
	filter := fs.String("filter", "", "Case-insensitive substring filter")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	wins, err := window.List()
	if err != nil {
		return err
	}
	wins = window.Filter(wins, *filter)
	if *asJSON {
		return printJSON(wins)
	}
	for _, w := range wins {
		fmt.Printf("%-10s  PID=%-6d  %-24s  [%d,%d %dx%d]  %s\n",
			w.HWNDHex, w.PID, w.Process,
			w.Bounds.X, w.Bounds.Y, w.Bounds.Width, w.Bounds.Height,
			w.Title,
		)
	}
	return nil
}

func runCapture(args []string) error {
	fs := flag.NewFlagSet("capture", flag.ContinueOnError)
	winTitle := fs.String("window", "", "Window title substring")
	pid := fs.Uint("pid", 0, "Target process ID")
	hwndStr := fs.String("hwnd", "", "Target HWND (hex or decimal)")
	regionStr := fs.String("region", "", "Screen region x,y,w,h")
	fullScreen := fs.Bool("screen", false, "Capture full virtual screen")
	outPath := fs.String("out", "", "Output PNG path")
	fallback := fs.Bool("screen-fallback", false, "Fall back to BitBlt desktop crop if PrintWindow fails or is black")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *outPath == "" {
		return fmt.Errorf("--out <shot.png> is required")
	}

	var res capture.Result
	switch {
	case *fullScreen:
		img, bounds, err := capture.Screen()
		if err != nil {
			return err
		}
		if err := capture.SavePNG(img, *outPath); err != nil {
			return err
		}
		absOut, _ := filepath.Abs(*outPath)
		res = capture.Result{
			Path:   absOut,
			Width:  img.Bounds().Dx(),
			Height: img.Bounds().Dy(),
			Method: "BitBlt(virtual-screen)",
			Bounds: bounds,
		}

	case *regionStr != "":
		rect, err := capture.ParseRegion(*regionStr)
		if err != nil {
			return err
		}
		img, err := capture.Region(rect)
		if err != nil {
			return err
		}
		if err := capture.SavePNG(img, *outPath); err != nil {
			return err
		}
		absOut, _ := filepath.Abs(*outPath)
		res = capture.Result{
			Path:   absOut,
			Width:  img.Bounds().Dx(),
			Height: img.Bounds().Dy(),
			Method: "BitBlt(region)",
			Bounds: rect,
		}

	case *winTitle != "" || *pid != 0 || *hwndStr != "":
		var hwndVal uint64
		if *hwndStr != "" {
			v, err := window.ParseHWND(*hwndStr)
			if err != nil {
				return err
			}
			hwndVal = v
		}
		wins, err := window.List()
		if err != nil {
			return err
		}
		target, err := window.Match(wins, window.Selector{
			Title: *winTitle,
			PID:   uint32(*pid),
			HWND:  hwndVal,
		})
		if err != nil {
			return err
		}
		img, method, err := capture.Window(target, *fallback)
		if err != nil {
			return err
		}
		if err := capture.SavePNG(img, *outPath); err != nil {
			return err
		}
		absOut, _ := filepath.Abs(*outPath)
		res = capture.Result{
			Path:       absOut,
			Width:      img.Bounds().Dx(),
			Height:     img.Bounds().Dy(),
			Method:     method,
			Bounds:     target.Bounds,
			WindowHWND: target.HWNDHex,
			Title:      target.Title,
		}

	default:
		return fmt.Errorf("specify one of --window, --pid, --hwnd, --region, or --screen")
	}

	if *asJSON {
		return printJSON(res)
	}
	fmt.Printf("Saved %s (%dx%d) via %s\n", res.Path, res.Width, res.Height, res.Method)
	return nil
}

func runOCR(args []string) error {
	fs := flag.NewFlagSet("ocr", flag.ContinueOnError)
	imgPath := fs.String("image", "", "Input image path")
	winTitle := fs.String("window", "", "Window title substring to capture and OCR")
	regionStr := fs.String("region", "", "Screen region x,y,w,h to capture and OCR")
	lang := fs.String("lang", "auto", "OCR language tag (auto or e.g. zh-Hans-CN, en-GB, ja)")
	annPath := fs.String("annotate", "", "Optional output path for annotated PNG with numbered badges")
	fallback := fs.Bool("screen-fallback", false, "Use BitBlt fallback when capturing window")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	targetPath := *imgPath
	var tempFile string
	if targetPath == "" {
		tempFile = filepath.Join(os.TempDir(), fmt.Sprintf("winpeek-ocr-%d.png", time.Now().UnixNano()))
		defer func() { _ = os.Remove(tempFile) }()

		switch {
		case *regionStr != "":
			rect, err := capture.ParseRegion(*regionStr)
			if err != nil {
				return err
			}
			img, err := capture.Region(rect)
			if err != nil {
				return err
			}
			if err := capture.SavePNG(img, tempFile); err != nil {
				return err
			}
			targetPath = tempFile

		case *winTitle != "":
			wins, err := window.List()
			if err != nil {
				return err
			}
			target, err := window.Match(wins, window.Selector{Title: *winTitle})
			if err != nil {
				return err
			}
			img, _, err := capture.Window(target, *fallback)
			if err != nil {
				return err
			}
			if err := capture.SavePNG(img, tempFile); err != nil {
				return err
			}
			targetPath = tempFile

		default:
			return fmt.Errorf("specify one of --image, --window, or --region")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := ocr.RecognizeImage(ctx, targetPath, *lang)
	if err != nil {
		return err
	}

	var annotatedPath string
	var index []annotate.IndexItem
	if *annPath != "" {
		absAnn, _ := filepath.Abs(*annPath)
		annotatedPath = absAnn
		index, err = annotate.RenderFile(targetPath, *annPath, res.Lines)
		if err != nil {
			return err
		}
	}

	if *asJSON {
		out := map[string]any{
			"language":  res.Language,
			"image":     res.Image,
			"full_text": res.FullText,
			"lines":     res.Lines,
		}
		if annotatedPath != "" {
			out["annotated_image"] = annotatedPath
			out["index"] = index
		}
		return printJSON(out)
	}

	fmt.Printf("Language: %s (%d lines)\n", res.Language, len(res.Lines))
	for _, line := range res.Lines {
		fmt.Printf("[%d] (%d,%d) %dx%d center=(%d,%d)  %s\n",
			line.ID, line.BBox.X, line.BBox.Y, line.BBox.W, line.BBox.H,
			line.Center.X, line.Center.Y, line.Text,
		)
	}
	if annotatedPath != "" {
		fmt.Printf("Annotated PNG: %s\n", annotatedPath)
	}
	return nil
}

func runLanguages(args []string) error {
	fs := flag.NewFlagSet("languages", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	langs, err := ocr.ListLanguages(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(langs)
	}
	for _, l := range langs {
		fmt.Printf("%-14s  %s\n", l.Tag, l.DisplayName)
	}
	return nil
}

func runMCP() error {
	srv := mcp.NewServer(os.Stdin, os.Stdout, os.Stderr)
	return srv.Serve(context.Background())
}
