package ocr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// BBox is a pixel bounding box relative to the OCR'd image.
type BBox struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Point is a 2D pixel coordinate.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Word represents a single OCR-recognized token with bounding box.
type Word struct {
	Text string `json:"text"`
	BBox BBox   `json:"bbox"`
}

// Line represents a single OCR-recognized text line with a 1-based visual ID.
type Line struct {
	ID     int    `json:"id"`
	Text   string `json:"text"`
	BBox   BBox   `json:"bbox"`
	Center Point  `json:"center"`
	Words  []Word `json:"words"`
}

// Result is the structured output of Windows.Media.Ocr recognition.
type Result struct {
	Language string `json:"language"`
	Image    string `json:"image,omitempty"`
	FullText string `json:"full_text"`
	Lines    []Line `json:"lines"`
}

// Language describes an installed Windows offline OCR language pack.
type Language struct {
	Tag         string `json:"tag"`
	DisplayName string `json:"display_name"`
}

func encodePowerShellCommand(script string) string {
	u16 := utf16.Encode([]rune(script))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func runPowerShellJSON(ctx context.Context, script string, env []string) ([]byte, error) {
	encoded := encodePowerShellCommand(script)
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encoded,
	)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return nil, fmt.Errorf("winrt ocr powershell failed: %w: %s", err, msg)
	}
	out := bytes.TrimSpace(stdout.Bytes())
	// Strip UTF-8 BOM if present.
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	return out, nil
}

const listLanguagesScript = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType=WindowsRuntime]
$langs = @([Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages | ForEach-Object {
    [PSCustomObject]@{
        tag          = $_.LanguageTag
        display_name = $_.DisplayName
    }
})
ConvertTo-Json -InputObject $langs -Depth 3 -Compress
`

// ListLanguages returns the offline Windows.Media.Ocr language packs installed locally.
func ListLanguages(ctx context.Context) ([]Language, error) {
	out, err := runPowerShellJSON(ctx, listLanguagesScript, nil)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || string(out) == "null" {
		return []Language{}, nil
	}
	var langs []Language
	if err := json.Unmarshal(out, &langs); err != nil {
		var single Language
		if err2 := json.Unmarshal(out, &single); err2 == nil {
			return []Language{single}, nil
		}
		return nil, fmt.Errorf("parse languages json: %w (raw: %s)", err, string(out))
	}
	return langs, nil
}

const recognizeScript = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Runtime.WindowsRuntime

$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Storage.FileAccessMode, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapPixelFormat, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapAlphaMode, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType=WindowsRuntime]
$null = [Windows.Globalization.Language, Windows.Globalization, ContentType=WindowsRuntime]

$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`1" + `'
})[0]

function Await-WinRT($op, [Type]$resultType) {
    $task = $asTaskGeneric.MakeGenericMethod($resultType).Invoke($null, @($op))
    $task.Wait() | Out-Null
    return $task.Result
}

$imgPath = $env:WINPEEK_OCR_IMAGE
$langReq = $env:WINPEEK_OCR_LANG
if ([string]::IsNullOrWhiteSpace($imgPath)) {
    throw "WINPEEK_OCR_IMAGE is empty"
}

$engine = $null
if ([string]::IsNullOrWhiteSpace($langReq) -or $langReq -eq 'auto') {
    $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
    if ($null -eq $engine) {
        $avail = [Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages
        if ($avail.Count -gt 0) {
            $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($avail[0])
        }
    }
} else {
    $langObj = [Windows.Globalization.Language]::new($langReq)
    $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($langObj)
}
if ($null -eq $engine) {
    throw "Unable to initialize Windows.Media.Ocr.OcrEngine for language '$langReq'"
}

$stream = $null
$bmp = $null
$converted = $null
try {
    $file = Await-WinRT ([Windows.Storage.StorageFile]::GetFileFromPathAsync($imgPath)) ([Windows.Storage.StorageFile])
    $stream = Await-WinRT ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
    $decoder = Await-WinRT ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
    $bmp = Await-WinRT ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
    if ($bmp.BitmapPixelFormat -ne [Windows.Graphics.Imaging.BitmapPixelFormat]::Bgra8) {
        $converted = [Windows.Graphics.Imaging.SoftwareBitmap]::Convert(
            $bmp,
            [Windows.Graphics.Imaging.BitmapPixelFormat]::Bgra8,
            [Windows.Graphics.Imaging.BitmapAlphaMode]::Premultiplied
        )
        $targetBmp = $converted
    } else {
        $targetBmp = $bmp
    }
    $ocrRes = Await-WinRT ($engine.RecognizeAsync($targetBmp)) ([Windows.Media.Ocr.OcrResult])

    $linesOut = @()
    $id = 1
    foreach ($line in $ocrRes.Lines) {
        $wordsOut = @()
        $minX = [double]::MaxValue
        $minY = [double]::MaxValue
        $maxX = [double]::MinValue
        $maxY = [double]::MinValue
        foreach ($w in $line.Words) {
            $r = $w.BoundingRect
            $wx = [int][math]::Floor($r.X)
            $wy = [int][math]::Floor($r.Y)
            $ww = [int][math]::Ceiling($r.Width)
            $wh = [int][math]::Ceiling($r.Height)
            if ($r.X -lt $minX) { $minX = $r.X }
            if ($r.Y -lt $minY) { $minY = $r.Y }
            if (($r.X + $r.Width) -gt $maxX) { $maxX = $r.X + $r.Width }
            if (($r.Y + $r.Height) -gt $maxY) { $maxY = $r.Y + $r.Height }
            $wordsOut += [PSCustomObject]@{
                text = $w.Text
                bbox = [PSCustomObject]@{ x = $wx; y = $wy; w = $ww; h = $wh }
            }
        }
        $bx = 0; $by = 0; $bw = 0; $bh = 0
        if ($wordsOut.Count -gt 0) {
            $bx = [int][math]::Floor($minX)
            $by = [int][math]::Floor($minY)
            $bw = [int][math]::Ceiling($maxX - $minX)
            $bh = [int][math]::Ceiling($maxY - $minY)
        }
        $cx = $bx + [int]($bw / 2)
        $cy = $by + [int]($bh / 2)
        $linesOut += [PSCustomObject]@{
            id     = $id
            text   = $line.Text
            bbox   = [PSCustomObject]@{ x = $bx; y = $by; w = $bw; h = $bh }
            center = [PSCustomObject]@{ x = $cx; y = $cy }
            words  = $wordsOut
        }
        $id++
    }

    $resultObj = [PSCustomObject]@{
        language  = $engine.RecognizerLanguage.LanguageTag
        full_text = $ocrRes.Text
        lines     = $linesOut
    }
    ConvertTo-Json -InputObject $resultObj -Depth 8 -Compress
} finally {
    if ($null -ne $converted) { $converted.Dispose() }
    if ($null -ne $bmp) { $bmp.Dispose() }
    if ($null -ne $stream) { $stream.Dispose() }
}
`

// RecognizeImage runs offline Windows.Media.Ocr on imagePath with the given
// language tag ("auto" or e.g. "zh-Hans-CN", "en-GB", "ja").
func RecognizeImage(ctx context.Context, imagePath string, lang string) (*Result, error) {
	absPath, err := filepath.Abs(imagePath)
	if err != nil {
		return nil, fmt.Errorf("resolve image path: %w", err)
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, fmt.Errorf("image not accessible: %w", err)
	}
	if strings.TrimSpace(lang) == "" {
		lang = "auto"
	}
	env := []string{
		"WINPEEK_OCR_IMAGE=" + absPath,
		"WINPEEK_OCR_LANG=" + lang,
	}
	out, err := runPowerShellJSON(ctx, recognizeScript, env)
	if err != nil {
		return nil, err
	}
	var res Result
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("parse ocr json: %w (raw: %s)", err, string(out))
	}
	if res.Lines == nil {
		res.Lines = []Line{}
	}
	res.Image = absPath
	return &res, nil
}
