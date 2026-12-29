package mcp

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func buildTestBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "winpeek.exe")
	cmd := exec.Command("go", "build", "-o", bin, "../../cmd/winpeek")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}
	return bin
}

func makeTestPNG(t *testing.T, path string, text string) {
	t.Helper()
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
	u16 := utf16.Encode([]rune(ps))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	enc := base64.StdEncoding.EncodeToString(buf)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", enc)
	cmd.Env = append(os.Environ(), "WP_TEXT="+text, "WP_OUT="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("render test png failed: %v: %s", err, string(out))
	}
}

func TestMCPStdioSubprocessE2E(t *testing.T) {
	bin := buildTestBinary(t)
	tmp := t.TempDir()
	imgPath := filepath.Join(tmp, "sample.png")
	annPath := filepath.Join(tmp, "sample-annotated.png")
	makeTestPNG(t, imgPath, "HELLO WINPEEK 2026")

	cmd := exec.Command(bin, "mcp")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	var stderrBuf strings.Builder
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		t.Fatalf("start winpeek mcp: %v", err)
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	reader := bufio.NewScanner(stdout)
	reader.Buffer(make([]byte, 64*1024), 4*1024*1024)

	send := func(v any) {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		b = append(b, '\n')
		if _, err := stdin.Write(b); err != nil {
			t.Fatalf("write request: %v", err)
		}
	}

	readResp := func() map[string]any {
		t.Helper()
		if !reader.Scan() {
			t.Fatalf("unexpected EOF reading stdout (stderr=%q)", stderrBuf.String())
		}
		line := reader.Text()
		var resp map[string]any
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("non-JSON stdout line %q: %v", line, err)
		}
		if _, hasErr := resp["error"]; hasErr {
			t.Fatalf("unexpected rpc error: %v", resp["error"])
		}
		return resp
	}

	// 1. initialize
	send(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "test", "version": "1.0"},
		},
	})
	initResp := readResp()
	initResult := initResp["result"].(map[string]any)
	if initResult["protocolVersion"] != ProtocolVersion {
		t.Fatalf("unexpected protocolVersion: %v", initResult["protocolVersion"])
	}

	// 2. notifications/initialized (must produce NO response)
	send(map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})

	// 3. ping
	send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "ping"})
	pingResp := readResp()
	if pingResp["id"].(float64) != 2 {
		t.Fatalf("expected ping response id=2, got %v", pingResp["id"])
	}

	// 4. tools/list
	send(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/list"})
	listResp := readResp()
	tools := listResp["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 5 {
		t.Fatalf("expected 5 tools, got %d", len(tools))
	}
	names := make([]string, 0, len(tools))
	for _, raw := range tools {
		td := raw.(map[string]any)
		names = append(names, td["name"].(string))
	}
	t.Logf("MCP tools (%d): %v", len(names), names)

	// 5. tools/call(list_ocr_languages)
	send(map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "list_ocr_languages",
			"arguments": map[string]any{},
		},
	})
	langResp := readResp()
	langText := langResp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	t.Logf("MCP list_ocr_languages: %s", langText)

	// 6. tools/call(list_windows)
	send(map[string]any{
		"jsonrpc": "2.0",
		"id":      5,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "list_windows",
			"arguments": map[string]any{},
		},
	})
	winResp := readResp()
	winText := winResp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	var winData map[string]any
	if err := json.Unmarshal([]byte(winText), &winData); err != nil {
		t.Fatalf("parse list_windows payload: %v", err)
	}
	if int(winData["count"].(float64)) == 0 {
		t.Fatalf("expected non-zero window count")
	}
	t.Logf("MCP list_windows count=%.0f", winData["count"].(float64))

	// 7. tools/call(ocr_image) with annotate
	send(map[string]any{
		"jsonrpc": "2.0",
		"id":      6,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "ocr_image",
			"arguments": map[string]any{
				"image":    imgPath,
				"lang":     "en-GB",
				"annotate": annPath,
			},
		},
	})
	ocrResp := readResp()
	ocrText := ocrResp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(strings.ToUpper(ocrText), "HELLO") || !strings.Contains(strings.ToUpper(ocrText), "WINPEEK") {
		t.Fatalf("unexpected MCP ocr_image output: %s", ocrText)
	}
	if _, err := os.Stat(annPath); err != nil {
		t.Fatalf("annotated image missing: %v", err)
	}
	t.Logf("MCP ocr_image verified: %s", ocrText)
}
