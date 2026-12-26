# ATools

轻量级桌面工具（第一版：剪贴板历史），基于纯 Go 桌面框架 [MyGo](https://github.com/egoist/mygo) 与其原生 UI（无 WebView、无 cgo）实现。

## 功能特性

- **后台常驻**：以菜单栏托盘图标运行（macOS 下默认隐藏 Dock 图标）。
- **全局呼出**：默认 `Option+Space`（配置文件中为 `Alt+Space`）在当前鼠标所在屏幕居中弹出搜索面板，无需辅助功能权限。
- **实时搜索与键盘操作**：输入关键字即时过滤（支持多关键字空格分隔，支持输入 `图片` / `image` / 分辨率筛选图片）；`↑` / `↓` 选择，`Enter` 或单击写回系统剪贴板并隐藏窗口，`Esc` 或失焦隐藏。
- **文本与图片持久化**：
  - 记录纯文本和图片（图片以 PNG 格式落盘，记录中保存相对路径）。
  - 纯文本和图片均自动去重，再次复制相同内容会置顶更新。
  - 默认保留最近 200 条，超出自动淘汰并清理对应旧图片文件。
  - 数据保存在应用数据目录（macOS：`~/Library/Application Support/ATools`），重启后历史保留。
- **防自写循环**：从 ATools 写回系统剪贴板时会自动抑制回环监听，不会重复写入历史；同时自动跳过密码管理器标记的保密剪贴板内容。

## 环境要求

- Go 1.27+（模块声明 `go 1.27.3`）
- macOS（当前主目标平台；核心模块已抽象平台接口，便于后续扩展到 Windows / Linux）

## 开发与构建

### 运行测试与静态检查

```bash
CGO_ENABLED=0 go test -v ./...
CGO_ENABLED=0 go tool mygo vet .
```

### 本地直接运行

```bash
CGO_ENABLED=0 go run .
```

或使用 MyGo 开发模式（热重载）：

```bash
go tool mygo dev
```

### 构建二进制 / macOS `.app` 包

构建纯 Go 单二进制：

```bash
CGO_ENABLED=0 go build -o build/atools .
```

使用 MyGo 打包标准 macOS `.app`（输出到 `build/darwin-arm64/ATools.app`）：

```bash
# 仅生成 .app（快速）
CGO_ENABLED=0 go tool mygo build -skip-dmg

# 生成 .app 与 .dmg 安装镜像
CGO_ENABLED=0 go tool mygo build
```

## 快捷键与配置

首次运行会在应用数据目录生成 `config.json`（macOS 位于 `~/Library/Application Support/ATools/config.json`）：

```json
{
  "shortcut": "Alt+Space",
  "max_items": 200
}
```

- `shortcut`：全局呼出快捷键，默认 `Alt+Space`（macOS 即 `Option+Space`）。若与其他软件冲突，可修改为如 `Alt+Shift+Space` 或 `CmdOrCtrl+Shift+V` 后重启应用。
- `max_items`：历史保留上限，默认 `200`。
- 菜单栏图标 →「打开数据目录」可快速定位配置文件、`history.json` 和 `images/` 目录。
