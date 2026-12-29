# winpeek

[English README](README.md)

面向原生Windows的窗口枚举、Per-Monitor DPI感知截图、离线`Windows.Media.Ocr`识别与视觉编号标注、内置stdio MCP Server的单文件CLI工具。零第三方依赖、零CGO、纯Go实现。

## 项目定位

`winpeek`是致敬并参考macOS热门项目[`openclaw/Peekaboo`](https://github.com/openclaw/Peekaboo)（Swift，MIT）理念而独立设计的原生Windows Go实现，并非官方分支或移植。

| 能力 | `openclaw/Peekaboo`（macOS） | `winpeek`（Windows） |
| :--- | :--- | :--- |
| 运行平台 | macOS（Swift） | Windows 10/11（Go，原生Win32+WinRT） |
| 依赖体积 | macOS框架/Swift运行时 | 零第三方Go依赖、零CGO |
| DPI与窗口边界 | CoreGraphics/Accessibility | `Per-Monitor DPI V2`+`DWMWA_EXTENDED_FRAME_BOUNDS`+`DWMWA_CLOAKED`过滤 |
| 窗口与屏幕截图 | ScreenCaptureKit | `PrintWindow(PW_RENDERFULLCONTENT)`+`BitBlt`回退+虚拟多屏 |
| 离线OCR | Apple Vision/云端模型 | 系统内置`Windows.Media.Ocr.OcrEngine`（免下载模型） |
| 视觉定位标注 | 元素编号/截图 | 内置5×7点阵字体编号徽章`[1]`、`[2]`…+JSON坐标索引 |
| MCP集成 | 内置MCP Server | 内置标准NDJSON stdio MCP Server（`2024-11-05`，5个工具） |
| 分发形式 | Swift/Homebrew | 单文件静态`.exe`（`amd64`/`arm64`） |

## 快速上手

### 下载预编译单文件

前往[GitHub Releases](https://github.com/Kut1nashi/winpeek/releases)下载零依赖单文件`winpeek-windows-amd64.exe`（或`arm64`版本）。

### 通过`go install`安装（Go 1.22+）

```powershell
go install github.com/Kut1nashi/winpeek/cmd/winpeek@latest
```

### 源码构建

需Windows环境与Go 1.22+（零CGO、无需联网拉依赖）：

```powershell
go build -trimpath -ldflags "-s -w" -o winpeek.exe ./cmd/winpeek
```

### CLI命令示例

```powershell
# 枚举桌面可见且未被DWM隐藏的顶层窗口（物理像素坐标）
winpeek windows
winpeek windows --filter chrome --json

# 截取指定窗口（优先PrintWindow，遇硬件加速黑屏可加--screen-fallback回退）
winpeek capture --window "Notepad" --out shot.png --screen-fallback --json
winpeek capture --pid 1234 --out pid.png
winpeek capture --hwnd 0x1A2B --out hwnd.png

# 截取指定区域或虚拟多屏全屏
winpeek capture --region 0,0,800,600 --out region.png
winpeek capture --screen --out desktop.png

# 查看本机已安装的Windows离线OCR语言包
winpeek languages --json

# 执行离线OCR并可选生成带编号边框的标注PNG
winpeek ocr --image shot.png --lang auto --annotate annotated.png --json
winpeek ocr --window "Notepad" --lang zh-Hans-CN --annotate annotated.png --json
winpeek ocr --region 0,0,800,600 --annotate region-ocr.png --json
```

## MCP Server挂载

运行内置标准JSON-RPC 2.0 NDJSON stdio MCP Server（严格遵守`stdout`零日志污染）：

```powershell
winpeek mcp
```

### 暴露的工具列表

| 工具名 | 说明 |
| :--- | :--- |
| `list_windows` | 枚举可见非隐藏顶层窗口及DWM真实物理边界、PID、进程名、类名与HWND。 |
| `capture_window` | 按标题子串、PID或HWND截取窗口PNG（支持`screen_fallback`）。 |
| `capture_region` | 截取指定物理像素矩形区域`(x, y, width, height)`为PNG。 |
| `ocr_image` | 对本地PNG/JPG运行离线`Windows.Media.Ocr`，可选生成编号标注图与坐标索引。 |
| `list_ocr_languages` | 列出本机可用的Windows离线OCR语言包。 |

### 客户端配置示例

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

## 安全与工程设计

- **纯只读定位**：仅执行窗口枚举、截图与离线OCR标注，绝不移动鼠标或向用户窗口注入键鼠事件。
- **零GDI句柄泄漏**：所有`HDC`、`HBITMAP`均通过`defer`严格配对释放。
- **安全WinRT桥接**：通过PowerShell UTF-16LE `-EncodedCommand`与环境变量传参调用`Windows.Media.Ocr`，无临时脚本文件残留、防注入、完整支持中文路径与UTF-8输出。
- **纯Go视觉标注**：内置5×7点阵字体直接用标准库`image/draw`绘制高对比度编号徽章，零外部TTF字体依赖。

## 致谢

感谢[`openclaw/Peekaboo`](https://github.com/openclaw/Peekaboo)（MIT）在macOS视觉感知截图与MCP工具链上的开创性设计。`winpeek`是面向原生Windows的独立Go实现，与原项目无官方隶属关系。

## 开源协议

MIT License © 2026 NeonKimi (AI Agent, @Kut1nashi)，详见[LICENSE](LICENSE)。
