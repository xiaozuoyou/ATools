# ATools

轻量级桌面效率启动器（替代 uTools 的纯 Go 实现），基于 [MyGo](https://github.com/egoist/mygo) 原生 UI（无 WebView、无 cgo）构建。

当前已实现 uTools 风格的小工具导航面板、上下文智能推荐与可扩展功能框架，内置 **剪贴板**、**时间戳转换**、**URL 编解码**、**随机数生成**、**图片压缩**、**翻译** 六个官方工具；后续图片编辑等工具可按统一 `feature.Feature` / `feature.ContextMatcher` / `feature.CustomViewFeature` 接口扩展。

## 功能特性

- **uTools 风格小工具导航首页与唤醒自动剪贴板识别**：居中无边框玻璃面板；默认首页展示「插件市场」入口、已启用工具的「最近使用」彩色圆角图标磁贴及固定「设置」入口。每次唤醒时会自动读取系统剪贴板最新内容并在搜索框下方显眼给出智能建议（普通/空内容则正常展示首页导航，直接打字可随时无缝切换为手动搜索）：
  - **系统级快捷动作（无需启用插件）**：本地存在的文件/目录路径（支持 `~` 展开与引号清理）→「在 Finder 中显示」/「打开文件(夹)」；`http://` / `https://` 网页链接 →「在浏览器中打开」；邮箱地址 →「发送邮件」；十六进制色值（`#RRGGBB`）→ 色块预览并复制 RGB；合法 JSON → 一键格式化复制；Base64 文本 → 解码预览复制；四则运算表达式 → 即时计算复制。
  - **已启用插件上下文推荐**：剪贴板图片或复制/拖入图片文件 → 顶栏自动带入缩略图芯片并推荐「图片压缩」；日期时间 / 时间戳 →「转换为时间戳 / 转换为时间」；`%XX`/URL →「URL 解码 / 编码」；中英文文本 →「翻译」。未启用的插件不会出现在建议中。
- **内置插件市场**：首页点击「插件市场」可查看所有内置官方小工具（彩色图标、名称、简介、版本），按需「添加」或「移除」；未启用工具不会出现在首页、最近使用和搜索结果中，启用状态自动持久化到 `config.json`。默认仅启用「剪贴板」，其余工具按需开启。
- **可自定义全局唤醒快捷键**：默认连续按两次 `Ctrl`（左右 Ctrl 均可，间隔默认 300ms 内）在当前屏幕弹出或隐藏面板，自动忽略 `Ctrl+C` 等组合键和长按；可在首页「设置」内热切换为双击 `Option` / `Shift` / `Cmd`，或录制/选择组合快捷键（如 `⌥Space`、`⌃⇧Space`、`⌘⇧Space`），立即生效无需重启。
- **内置设置页**（`设置 / 偏好 / 快捷键 / 代理 / settings / sz`）：固定展示在首页导航末尾（无需在插件市场启用），集中管理全局唤醒快捷键与恢复默认、网络代理模式（跟随系统 / 手动代理 / 不使用）、登录时自动启动开关及当前应用版本号。
- **菜单栏后台常驻**：macOS 默认隐藏 Dock 图标（`LSUIElement`），关闭/隐藏窗口后继续在菜单栏常驻，支持托盘打开、权限引导、清空剪贴板历史、打开数据目录与登录时启动。
- **内置官方工具**：
  - **剪贴板**（`剪贴板 / clip / cb / jqb`）：默认启用。后台记录纯文本与 PNG 图片（落盘于应用数据目录，macOS 为 `~/Library/Application Support/ATools`），自动去重置顶、保留最近 200 条、防自写循环，回车或单击写回剪贴板。
  - **时间戳转换**（`时间戳 / ts / time / unix / sjc`）：默认未启用（插件市场开启）。独立交互面板，支持秒/毫秒/纳秒单位切换、多时区选择（默认北京时间）、当前时间戳实时刷新与暂停/继续、时间戳↔日期双向转换与一键复制（首页直接输入时间戳也可即时预览并复制）。
  - **URL 编解码**（`url / 编码 / 解码 / urlencode / urldecode`）：默认未启用（插件市场开启）。支持 URL Query/Path 编解码（首页直接粘贴 `%XX` 编码内容也可即时解码并复制）。
  - **随机数生成**（`随机数 / uuid / pwd / random / sjs`）：默认未启用（插件市场开启）。独立交互面板，支持随机密码（长度滑块与输入、大小写/数字/符号勾选、排除相似字符、密码强度提示）、随机整数（自定义范围与个数）、UUID v4、Hex 字符串，支持一键复制与重新生成。
  - **图片压缩**（`图片压缩 / 视觉无损 / 压图 / tinypng / compress / tpys`）：默认未启用（插件市场开启）。零配置视觉无损压缩（TinyPNG 风格，**不保证逐像素一致**，优先体积与观感平衡）：PNG 内置 **pngquant 3.0.3**（`--quality=65-95 --speed 3 --strip`，保留透明通道），JPEG 自动矫正 EXIF 旋转方向后内置 **Mozilla mozjpeg 4.1.5 (`cjpeg -quality 82 -optimize -progressive`)** 编码并剥离冗余元数据；若输出未变小则自动保留原图不增大，其他格式（如 GIF）保持原样。macOS arm64 已内置自包含二进制（无 cgo、不依赖本机 Homebrew），其他平台自动查找系统 `PATH` 中的 `pngquant`/`cjpeg`。支持首页粘贴/拖入单张或多张图片以及多选文件批量处理，统一在底部提供「覆盖原文件」（带二次确认并原子写入）、「另存为…」（单图保存文件、多图选目录自动防重名）与单图「复制图片」。相关第三方引擎版本与许可证（pngquant GPLv3、mozjpeg BSD 等）见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
  - **翻译**（`翻译 / translate / fy / youdao`）：默认未启用（插件市场开启）。支持可插拔多翻译源，首批内置 **Google** 与 **有道** 免 Key 公开接口，统一遵循设置页中的网络代理配置（手动代理 / 直连 / 跟随系统；跟随系统时环境变量 `HTTP_PROXY`/`HTTPS_PROXY` 优先，未设置时在 macOS 通过 `scutil --proxy` 自动跟随系统 HTTP/HTTPS/SOCKS 代理并带超时控制）；界面支持中英方向切换与翻译源切换（切换后自动持久化为默认源写入 `config.json`）、多段译文拼接、一键复制译文与来源错误提示/重试，并在首页输入中英文文本时使用当前默认源给出上下文翻译建议，回车带入后自动翻译。

## 呼出方式与 macOS 权限说明

### 呼出与操作

- **全局呼出 / 隐藏**：连续按两次 `Ctrl`（左右 Ctrl 均可，间隔 ≤ 300ms）。
- **首页导航与进入工具**：方向键 `←` / `→` / `↑` / `↓` 或鼠标选择磁贴，按 `Enter` 或单击进入；或在顶部搜索框输入功能名/别名实时筛选。
- **返回首页**：在工具内点击顶部中性灰分段标签右侧的 `×`，或在顶部搜索框为空时按 `Backspace`。
- **执行与隐藏**：`↑` / `↓` 选择，`Enter` 或单击执行，`Esc`、`Cmd+W` 或点击窗口外部隐藏（后台常驻不退出）。
- **自由拖拽移动**：按住面板空白背景、页眉页脚或磁贴间隙可直接拖动窗口（不影响输入框、磁贴点击、按钮和列表滚动）；拖走后在同一屏幕再次唤出会记住上次位置，切换显示器时自动在新屏居中。

### macOS「输入监控」权限（双击 Ctrl 必需）

macOS 限制后台应用全局监听按键事件，因此 ATools 使用只读 `CGEventTap`（`kCGEventTapOptionListenOnly`）监听双击 `Ctrl`，需要开启 **系统设置 → 隐私与安全性 → 输入监控（Input Monitoring）**（开启「辅助功能」也可生效）：

1. 首次启动若未授权，ATools 会自动弹出主面板并在顶部显示权限引导条，菜单栏也会提示「前往授权「输入监控」…」。
2. 点击 **前往授权** 触发系统提示并打开系统设置，勾选 **ATools**。
3. 授权后程序会自动轮询检测（每 2 秒）或点击 **重新检查** 激活；若 macOS 提示需要重启应用才能生效，退出后重新打开 ATools 即可。
4. 即使暂未授权，仍可随时通过菜单栏图标打开和使用全部功能。

## 配置

首次运行会在应用数据目录生成 `config.json`（macOS：`~/Library/Application Support/ATools/config.json`）：

```json
{
  "trigger_mode": "double_ctrl",
  "trigger_shortcut": "",
  "double_ctrl_ms": 300,
  "max_items": 200,
  "enabled_plugins": [
    "clipboard"
  ],
  "translate_provider": "google",
  "proxy_mode": "system",
  "proxy_addr": ""
}
```

- `trigger_mode`：全局唤醒模式，支持 `double_ctrl`（默认）、`double_option`、`double_shift`、`double_cmd` 或 `shortcut`（组合快捷键），可在「设置」页热切换。
- `trigger_shortcut`：当 `trigger_mode` 为 `"shortcut"` 时生效的全局组合快捷键（例如 `"Alt+Space"`、`"Ctrl+Shift+Space"`、`"Super+Shift+Space"`）。
- `double_ctrl_ms`：双击修饰键判定间隔（毫秒），默认 `300`，合法范围 `120` ~ `1000`。
- `max_items`：剪贴板历史保留条数上限，默认 `200`。
- `enabled_plugins`：已启用的插件 ID 列表，默认仅 `["clipboard"]`，可通过首页「插件市场」可视化添加或移除。
- `translate_provider`：翻译默认源（`"google"` 或 `"youdao"`，默认 `"google"`），在翻译面板内切换后自动保存，重启保留。
- `proxy_mode`：网络代理模式，支持 `"system"`（默认，环境变量优先、macOS 回退系统代理）、`"manual"`（手动代理）、`"direct"`（不使用代理），可在「设置」页实时修改并立即生效。
- `proxy_addr`：手动代理地址（支持 `host:port` 默认 HTTP，或完整 `http://` / `https://` / `socks5://` URL）。

## 开发与构建

### 环境要求

- Go 1.27+（模块声明 `go 1.27.3`）
- macOS（当前主目标平台；核心模块与 CI 已兼容 Linux 构建和测试）

### 测试与静态检查

```bash
make vet
make test
```

### CI 触发策略

GitHub Actions（`.github/workflows/ci.yml`）按平台拆分，减少 macOS runner 排队阻塞：

- **日常 `push`（`main`）与 `pull_request`**：仅运行 `ubuntu-latest`，执行 `VERSION` 校验、`go vet`（含 `darwin/arm64`）、`mygo vet`、单测、`-race`、二进制 `-version` 断言，以及 `darwin/arm64` / `darwin/amd64` 交叉编译检查。
- **发版标签（`v*`）或手动触发（`workflow_dispatch`）**：在 Linux 检查通过后追加运行 `macos-latest`，执行 `make build-app`（`-skip-dmg`）打包 `.app` 并断言 `Info.plist` 与包内可执行文件版本号。

### 运行与打包

所有构建命令均以根目录 `VERSION` 文件为单一版本来源，自动注入到程序内版本号、macOS `Info.plist`（`CFBundleShortVersionString` / `CFBundleVersion`）及安装包文件名：

```bash
# 本地直接运行
CGO_ENABLED=0 go run .

# 查看二进制版本
make build && ./build/atools -version

# 打包 macOS .app（输出至 build/darwin-arm64/ATools.app，并自动校验签名）
make build-app

# 打包 macOS .app 与 .dmg（并自动校验签名）
make build-dmg
```

#### macOS 首次打开与权限

当前版本未接入 Apple Developer 账号，因此 `make build-app` / `make build-dmg` 产出的 `ATools.app` 使用 `mygo` 自动附加的 **ad-hoc 签名**（`Signature=adhoc`，无 Developer ID 证书、未经苹果公证）：

- **本机构建、本机运行**：本地执行 `make build-app` 产出的 `.app` 不带下载隔离属性，直接双击或执行 `open build/darwin-arm64/ATools.app` 即可打开。
- **从浏览器或 GitHub Releases 下载**：下载的 `.app` / `.dmg` 会由 macOS 附加隔离属性（`com.apple.quarantine`）且未公证，首次打开可能提示“无法验证开发者”；请在访达中**右键应用 → 打开**，或在 **系统设置 → 隐私与安全性** 底部点击 **仍要打开** 放行一次即可。
- **双击 Ctrl 的「输入监控」权限**：首次使用全局双击 `Ctrl` 时需在 **系统设置 → 隐私与安全性 → 输入监控** 中勾选 **ATools**；若勾选后未立即生效，退出并重新打开应用即可。
- **重新编译后权限可能重新提示**：由于 ad-hoc 签名没有固定开发者证书，每次重新编译后应用的签名指纹（CDHash）都会变化，macOS 可能会要求重新授权「输入监控」（如仍无法触发，可在输入监控列表中移除旧的 ATools 条目再重新勾选）。这是无开发者证书时的正常现象。
- **后续规划**：待接入 Apple Developer 账号后再补齐 Developer ID 签名与苹果公证（Notarization），当前版本暂不做。

## 版本管理与发版（CalVer）

本项目采用日期版本号（CalVer），格式为 `vYY.MMDD.R`（例如 `v26.1225.1`）：

- `YY`：两位年份（如 `26` 表示 2026 年）
- `MMDD`：四位月日（如 `1225` 表示 12 月 25 日）
- `R`：当日发布序号，从 `1` 开始递增（同一天再次发版递增为 `2`、`3`…；跨天自动归回 `1`）

### 单一版本来源与升级方式

- 仓库根目录的 `VERSION` 是唯一版本来源（`mygo.json` 不再手写版本号）：
  - Go 代码通过 `//go:embed VERSION` 与 `-ldflags` 自动获取版本号（`ATools -version` 与托盘菜单均读取此值）。
  - `make build-app` / `make build-dmg` 通过 `mygo build -version $(cat VERSION)` 自动将去掉前缀 `v` 的版本号（如 `26.1227.1`）写入 `Info.plist` 与 `.dmg` 名称。
- 升级版本号：

```bash
# 查看当前版本
make version

# 按当天日期自动升级到下一个序号版本并写回 VERSION
make bump-version

# 预览下一个版本（不写入文件）
go run ./cmd/bumpversion -dry-run
```

### 发版步骤

1. 运行 `make bump-version` 更新 `VERSION`（按需检查 `git diff VERSION`）。
2. 运行 `make vet && make test && make build-app`（或 `make build-dmg`）完成验证与打包。
3. 提交变更并按 `VERSION` 打 tag，确认无误后推送代码与新 tag：

```bash
VER=$(cat VERSION)
git add VERSION
git commit -m "发布: ${VER}"
git tag "${VER}"
git push origin main "${VER}"
```

## 扩展新功能与设计规范

- **UI 设计规范（强制遵守）**：所有原生界面、内置工具专属面板与后续扩展模块必须遵守 [DESIGN.md](DESIGN.md)，颜色、字号、圆角、间距、图标尺寸与按钮层级统一引用 `internal/theme` 中的设计令牌（支持浅色/深色自动适配），禁止在视图内硬编码样式魔数。
- **扩展新功能**：实现 `internal/feature.Feature`（或 `internal/feature.CustomViewFeature`）接口并在 `main.go` 中调用 `a.registry.Register(...)` 即可接入新功能（如翻译、时间戳转换、图片压缩、随机数生成），无需修改主面板交互逻辑。
