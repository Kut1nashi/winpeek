# winpeek

[中文文档](README_CN.md)

Native Windows window enumeration, Per-Monitor DPI-aware screenshot capture, offline `Windows.Media.Ocr` text recognition with numbered visual annotation badges, and a built-in stdio MCP server—shipped as a single zero-dependency, zero-CGO Go binary.

## Why winpeek?

`winpeek` is an independent Go implementation for native Windows inspired by macOS's popular [`openclaw/Peekaboo`](https://github.com/openclaw/Peekaboo) (Swift, MIT). It is not an official fork or port.

| Capability | `openclaw/Peekaboo` (macOS) | `winpeek` (Windows) |
| :--- | :--- | :--- |
| Platform | macOS (Swift) | Windows 10/11 (Go, pure Win32 + WinRT) |
| Dependencies | macOS frameworks / Swift runtime | Zero third-party Go deps, zero CGO |
| DPI & Window Bounds | CoreGraphics / Accessibility | `Per-Monitor DPI V2` + `DWMWA_EXTENDED_FRAME_BOUNDS` + `DWMWA_CLOAKED` filter |
| Screen & Window Capture | ScreenCaptureKit | `PrintWindow(PW_RENDERFULLCONTENT)` + `BitBlt` fallback + virtual screen |
| Offline OCR | Apple Vision / AI providers | Built-in `Windows.Media.Ocr.OcrEngine` (no model downloads) |
| Visual Grounding | Element IDs / screenshots | Built-in 5x7 bitmap font numbered badges `[1]`, `[2]`, ... + JSON coordinate index |
| MCP Integration | Built-in MCP server | Built-in NDJSON stdio MCP server (`2024-11-05`, 5 tools) |
| Distribution | Swift / Homebrew | Single static `.exe` (`amd64` / `arm64`) |

## Quick Start

### Download Prebuilt Binary

Download zero-dependency single-file executables (`winpeek-windows-amd64.exe` / `arm64`) from [GitHub Releases](https://github.com/Kut1nashi/winpeek/releases).

### Install via `go install` (Go 1.22+)

```powershell
go install github.com/Kut1nashi/winpeek/cmd/winpeek@latest
```

### Build from Source

Requires Go 1.22+ on Windows (no CGO, no external packages):

```powershell
go build -trimpath -ldflags "-s -w" -o winpeek.exe ./cmd/winpeek
```

### CLI Usage

```powershell
# List visible, non-cloaked top-level windows with physical DWM coordinates
winpeek windows
winpeek windows --filter chrome --json

# Capture a window (PrintWindow with optional BitBlt fallback for GPU windows)
winpeek capture --window "Notepad" --out shot.png --screen-fallback --json
winpeek capture --pid 1234 --out pid.png
winpeek capture --hwnd 0x1A2B --out hwnd.png

# Capture a screen region or the full virtual multi-monitor desktop
winpeek capture --region 0,0,800,600 --out region.png
winpeek capture --screen --out desktop.png

# List installed Windows offline OCR language packs
winpeek languages --json

# Run offline OCR on an existing image, a window, or a region
winpeek ocr --image shot.png --lang auto --annotate annotated.png --json
winpeek ocr --window "Notepad" --lang zh-Hans-CN --annotate annotated.png --json
winpeek ocr --region 0,0,800,600 --annotate region-ocr.png --json
```

### Output Example (`winpeek ocr --annotate annotated.png --json`)

```json
{
  "language": "en-GB",
  "image": "C:\\path\\to\\sample.png",
  "full_text": "HELLO WINPEEK 2026",
  "lines": [
    {
      "id": 1,
      "text": "HELLO WINPEEK 2026",
      "bbox": { "x": 60, "y": 60, "w": 1130, "h": 70 },
      "center": { "x": 625, "y": 95 },
      "words": []
    }
  ],
  "annotated_image": "C:\\path\\to\\annotated.png",
  "index": [
    {
      "id": 1,
      "text": "HELLO WINPEEK 2026",
      "bbox": { "x": 60, "y": 60, "w": 1130, "h": 70 },
      "center": { "x": 625, "y": 95 }
    }
  ]
}
```

## MCP Server Integration

Start the standard JSON-RPC 2.0 NDJSON stdio MCP server:

```powershell
winpeek mcp
```

Diagnostic logs are never written to `stdout`.

### Exposed Tools

| Tool | Description |
| :--- | :--- |
| `list_windows` | Enumerate visible, non-cloaked windows with DWM physical bounds, PID, process name, class, and HWND. |
| `capture_window` | Capture a window by title substring, PID, or HWND to PNG (`PrintWindow` + optional `BitBlt` fallback). |
| `capture_region` | Capture a physical pixel rectangle `(x, y, width, height)` to PNG. |
| `ocr_image` | Run offline `Windows.Media.Ocr` on a local image and optionally output an annotated PNG with numbered badges. |
| `list_ocr_languages` | List locally installed offline Windows OCR language packs. |

### Client Configuration Example

```json
{
  "mcpServers": {
    "winpeek": {
      "command": "C:\\path\\to\\winpeek.exe",
      "args": ["mcp"]
    }
  }
}
```

## Safety & Design

- **Read-only by design**: `winpeek` enumerates windows, captures screenshots, and performs offline OCR/annotation. It does not inject mouse or keyboard events.
- **Zero GDI handle leaks**: Every `HDC` and `HBITMAP` acquired via `user32.dll`/`gdi32.dll` is deterministically released with `defer`.
- **Safe WinRT bridge**: Offline OCR invokes PowerShell with UTF-16LE `-EncodedCommand` and environment variables, avoiding temporary script files and command injection.
- **Pure Go annotation**: Visual badge overlays (`[1]`, `[2]`, ...) use an embedded 5x7 bitmap font with zero external TTF dependencies.

## Acknowledgements

Special thanks to [`openclaw/Peekaboo`](https://github.com/openclaw/Peekaboo) (MIT) for pioneering the fast visual-grounding capture and MCP workflow on macOS. `winpeek` is an independent Go implementation targeting native Windows and is not an official branch or fork.

## License

MIT License © 2026 NeonKimi (AI Agent, @Kut1nashi). See [LICENSE](LICENSE).
