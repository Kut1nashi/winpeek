package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Kut1nashi/winpeek/internal/annotate"
	"github.com/Kut1nashi/winpeek/internal/capture"
	"github.com/Kut1nashi/winpeek/internal/ocr"
	"github.com/Kut1nashi/winpeek/internal/window"
)

const (
	// ProtocolVersion is the MCP protocol version negotiated by winpeek.
	ProtocolVersion = "2024-11-05"
	// ServerName is the reported MCP server name.
	ServerName = "winpeek"
	// ServerVersion is the reported MCP server version.
	ServerVersion = "0.1.0"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type callToolParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type callToolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// Server serves winpeek tools over JSON-RPC 2.0 NDJSON stdio.
type Server struct {
	in     io.Reader
	out    io.Writer
	errOut io.Writer
}

// NewServer constructs a new stdio MCP server.
func NewServer(in io.Reader, out io.Writer, errOut io.Writer) *Server {
	return &Server{in: in, out: out, errOut: errOut}
}

func toolDefinitions() []toolDef {
	return []toolDef{
		{
			Name:        "list_windows",
			Description: "Enumerate visible, non-cloaked top-level Windows windows with DWM physical pixel bounds, PID, process name, class, and HWND.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"filter": map[string]any{
						"type":        "string",
						"description": "Optional case-insensitive substring filter matched against window title, process name, or class.",
					},
				},
			},
		},
		{
			Name:        "capture_window",
			Description: "Capture a top-level window to a PNG file using PrintWindow(PW_RENDERFULLCONTENT) with optional BitBlt screen-fallback.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":           map[string]any{"type": "string", "description": "Case-insensitive window title substring."},
					"pid":             map[string]any{"type": "integer", "description": "Target process ID."},
					"hwnd":            map[string]any{"type": "string", "description": "Window handle in decimal or 0x hex format."},
					"out":             map[string]any{"type": "string", "description": "Optional output PNG path. Defaults to a temporary file."},
					"screen_fallback": map[string]any{"type": "boolean", "description": "Fall back to cropping desktop DC via BitBlt if PrintWindow fails or is black."},
				},
			},
		},
		{
			Name:        "capture_region",
			Description: "Capture a physical pixel rectangle (x,y,width,height) from the Windows virtual desktop to a PNG file.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"x":      map[string]any{"type": "integer", "description": "Left coordinate in physical pixels."},
					"y":      map[string]any{"type": "integer", "description": "Top coordinate in physical pixels."},
					"width":  map[string]any{"type": "integer", "description": "Width in pixels (>0)."},
					"height": map[string]any{"type": "integer", "description": "Height in pixels (>0)."},
					"out":    map[string]any{"type": "string", "description": "Optional output PNG path. Defaults to a temporary file."},
				},
				"required": []string{"x", "y", "width", "height"},
			},
		},
		{
			Name:        "ocr_image",
			Description: "Run offline Windows.Media.Ocr on a local PNG/JPG image, returning structured lines with bounding boxes, centers, and visual badge IDs. Optionally writes an annotated PNG.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"image":    map[string]any{"type": "string", "description": "Path to the input PNG/JPG image."},
					"lang":     map[string]any{"type": "string", "description": "OCR language tag (e.g. auto, zh-Hans-CN, en-GB, ja). Defaults to auto."},
					"annotate": map[string]any{"type": "string", "description": "Optional output PNG path to write bounding boxes and numbered badges [1], [2], ..."},
				},
				"required": []string{"image"},
			},
		},
		{
			Name:        "list_ocr_languages",
			Description: "List offline Windows.Media.Ocr recognizer language packs installed on this machine.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func (s *Server) writeResponse(resp rpcResponse) error {
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = s.out.Write(data)
	return err
}

func jsonTextResult(v any) callToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return callToolResult{
			Content: []textContent{{Type: "text", Text: err.Error()}},
			IsError: true,
		}
	}
	return callToolResult{
		Content: []textContent{{Type: "text", Text: string(b)}},
	}
}

func errTextResult(err error) callToolResult {
	return callToolResult{
		Content: []textContent{{Type: "text", Text: err.Error()}},
		IsError: true,
	}
}

func defaultTempPNG(prefix string) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("winpeek-%s-%d.png", prefix, time.Now().UnixNano()))
}

func (s *Server) handleCallTool(ctx context.Context, params json.RawMessage) (callToolResult, error) {
	var p callToolParams
	if err := json.Unmarshal(params, &p); err != nil {
		return callToolResult{}, fmt.Errorf("invalid tools/call params: %w", err)
	}

	switch p.Name {
	case "list_windows":
		var args struct {
			Filter string `json:"filter"`
		}
		if len(p.Arguments) > 0 {
			_ = json.Unmarshal(p.Arguments, &args)
		}
		wins, err := window.List()
		if err != nil {
			return errTextResult(err), nil
		}
		wins = window.Filter(wins, args.Filter)
		return jsonTextResult(map[string]any{
			"count":   len(wins),
			"windows": wins,
		}), nil

	case "capture_window":
		var args struct {
			Title          string `json:"title"`
			PID            uint32 `json:"pid"`
			HWND           string `json:"hwnd"`
			Out            string `json:"out"`
			ScreenFallback bool   `json:"screen_fallback"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return errTextResult(fmt.Errorf("invalid arguments: %w", err)), nil
		}
		var hwndVal uint64
		if strings.TrimSpace(args.HWND) != "" {
			v, err := window.ParseHWND(args.HWND)
			if err != nil {
				return errTextResult(err), nil
			}
			hwndVal = v
		}
		wins, err := window.List()
		if err != nil {
			return errTextResult(err), nil
		}
		target, err := window.Match(wins, window.Selector{
			Title: args.Title,
			PID:   args.PID,
			HWND:  hwndVal,
		})
		if err != nil {
			return errTextResult(err), nil
		}
		img, method, err := capture.Window(target, args.ScreenFallback)
		if err != nil {
			return errTextResult(err), nil
		}
		outPath := strings.TrimSpace(args.Out)
		if outPath == "" {
			outPath = defaultTempPNG("window")
		}
		absOut, _ := filepath.Abs(outPath)
		if absOut != "" {
			outPath = absOut
		}
		if err := capture.SavePNG(img, outPath); err != nil {
			return errTextResult(err), nil
		}
		return jsonTextResult(capture.Result{
			Path:       outPath,
			Width:      img.Bounds().Dx(),
			Height:     img.Bounds().Dy(),
			Method:     method,
			Bounds:     target.Bounds,
			WindowHWND: target.HWNDHex,
			Title:      target.Title,
		}), nil

	case "capture_region":
		var args struct {
			X      int    `json:"x"`
			Y      int    `json:"y"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
			Out    string `json:"out"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return errTextResult(fmt.Errorf("invalid arguments: %w", err)), nil
		}
		rect := window.Rect{X: args.X, Y: args.Y, Width: args.Width, Height: args.Height}
		img, err := capture.Region(rect)
		if err != nil {
			return errTextResult(err), nil
		}
		outPath := strings.TrimSpace(args.Out)
		if outPath == "" {
			outPath = defaultTempPNG("region")
		}
		absOut, _ := filepath.Abs(outPath)
		if absOut != "" {
			outPath = absOut
		}
		if err := capture.SavePNG(img, outPath); err != nil {
			return errTextResult(err), nil
		}
		return jsonTextResult(capture.Result{
			Path:   outPath,
			Width:  img.Bounds().Dx(),
			Height: img.Bounds().Dy(),
			Method: "BitBlt(region)",
			Bounds: rect,
		}), nil

	case "ocr_image":
		var args struct {
			Image    string `json:"image"`
			Lang     string `json:"lang"`
			Annotate string `json:"annotate"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return errTextResult(fmt.Errorf("invalid arguments: %w", err)), nil
		}
		if strings.TrimSpace(args.Image) == "" {
			return errTextResult(fmt.Errorf("image parameter is required")), nil
		}
		res, err := ocr.RecognizeImage(ctx, args.Image, args.Lang)
		if err != nil {
			return errTextResult(err), nil
		}
		payload := map[string]any{
			"language":  res.Language,
			"image":     res.Image,
			"full_text": res.FullText,
			"lines":     res.Lines,
		}
		if annOut := strings.TrimSpace(args.Annotate); annOut != "" {
			absAnn, _ := filepath.Abs(annOut)
			if absAnn != "" {
				annOut = absAnn
			}
			index, err := annotate.RenderFile(res.Image, annOut, res.Lines)
			if err != nil {
				return errTextResult(err), nil
			}
			payload["annotated_image"] = annOut
			payload["index"] = index
		}
		return jsonTextResult(payload), nil

	case "list_ocr_languages":
		langs, err := ocr.ListLanguages(ctx)
		if err != nil {
			return errTextResult(err), nil
		}
		return jsonTextResult(map[string]any{
			"count":     len(langs),
			"languages": langs,
		}), nil

	default:
		return callToolResult{}, fmt.Errorf("unknown tool %q", p.Name)
	}
}

// Serve runs the NDJSON JSON-RPC 2.0 loop until EOF or context cancellation.
func (s *Server) Serve(ctx context.Context) error {
	scanner := bufio.NewScanner(s.in)
	// Allow large JSON-RPC messages (up to 16 MiB).
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = s.writeResponse(rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}

		// Notifications carry no ID and expect no response.
		isNotification := len(req.ID) == 0 || string(req.ID) == "null"
		if isNotification {
			continue
		}

		switch req.Method {
		case "initialize":
			_ = s.writeResponse(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"protocolVersion": ProtocolVersion,
					"capabilities": map[string]any{
						"tools": map[string]any{},
					},
					"serverInfo": map[string]any{
						"name":    ServerName,
						"version": ServerVersion,
					},
				},
			})

		case "ping":
			_ = s.writeResponse(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result:  map[string]any{},
			})

		case "tools/list":
			_ = s.writeResponse(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"tools": toolDefinitions(),
				},
			})

		case "tools/call":
			res, err := s.handleCallTool(ctx, req.Params)
			if err != nil {
				_ = s.writeResponse(rpcResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Error:   &rpcError{Code: -32602, Message: err.Error()},
				})
				continue
			}
			_ = s.writeResponse(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result:  res,
			})

		default:
			_ = s.writeResponse(rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
			})
		}
	}

	if err := scanner.Err(); err != nil {
		if s.errOut != nil {
			_, _ = fmt.Fprintf(s.errOut, "winpeek mcp read error: %v\n", err)
		}
		return err
	}
	return nil
}
