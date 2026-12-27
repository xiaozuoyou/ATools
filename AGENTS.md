# AGENTS.md — ATools 开发与架构指南

本文档面向后续开发者与 AI Agent，约定 ATools 的架构边界、扩展接口、工程规范、构建测试与发版流程。用户向产品介绍见 [README.md](README.md)。

---

## 1. 核心约束（不可违背）

- **纯 Go + 原生 UI，零 cgo、零 WebView**：主程序与业务模块必须保持 `CGO_ENABLED=0` 可编译，UI 使用 `github.com/egoist/mygo`（`package ui` / `style`），系统底层调用仅在必要时通过 `purego` 或 `mygo` 原生能力实现。
- **强制遵守设计规范**：所有原生 UI 变更必须先阅读 [DESIGN.md](DESIGN.md)，颜色、字号、圆角、间距、图标尺寸与按钮层级统一引用 `internal/theme` 令牌（自动适配浅色/深色主题），**禁止在视图内硬编码十六进制色值、RGB/RGBA 或裸字号**。
- **克制文案**：界面默认不堆砌解释性副标题与冗长说明，保持 uTools 风格的低噪声操作感。
- **不要造轮子**：复杂编解码/视觉无损压缩等基础算法优先使用成熟业界工具或标准库，不手写简化版替代算法。
- **Git 纪律**：
  - 提交标题遵循 `中文类型: 简短中文描述`（例如 `新增: ...`、`修复: ...`、`重构: ...`、`文档: ...`）。
  - 未经用户明确指示，不执行 `git push`，不修改或删除已有 Git tag。

---

## 2. 项目架构与目录职责

```text
ATools/
├── main.go                       # 应用生命周期、单实例、窗口/托盘、全局快捷键管理、剪贴板监听与依赖注入
├── main_test.go                  # mygo/apptest 集成测试（常驻不退出、快捷键热切换、配置持久化）
├── version.go / VERSION          # 单一版本源（CalVer: vYY.MMDD.R，//go:embed VERSION）
├── mygo.json                     # MyGo 打包配置（identifier、LSUIElement；不手写版本号）
├── Makefile                      # vet / test / build / build-app / build-dmg / bump-version / verify-app-sign
├── DESIGN.md                     # 强制 UI 设计系统规范
├── THIRD_PARTY_NOTICES.md        # 内置第三方二进制版本与许可证声明
├── cmd/bumpversion/              # CalVer 校验与按日递增版本号脚本
├── resources/icon.png            # 应用图标
└── internal/
    ├── appview/                  # uTools 风格主面板（首页磁贴、插件市场、搜索结果、唤醒剪贴板识别、自由拖拽）
    ├── clipboard/                # 剪贴板防自写循环协调器（Coordinator）
    ├── config/                   # config.json 原子读写、旧配置兼容、快捷键与代理 URL 校验
    ├── feature/                  # 统一功能注册表（Registry）与扩展接口定义
    │   ├── clipboard/            # 剪贴板历史插件（默认启用）
    │   ├── timestamp/            # 时间戳转换插件（自定义视图 + 上下文识别）
    │   ├── urlencode/            # URL 编解码插件（列表交互 + 上下文识别）
    │   ├── random/               # 随机数/密码/UUID 生成插件（自定义视图）
    │   ├── imgcompress/          # 视觉无损图片压缩插件（内置 darwin-arm64 pngquant + mozjpeg）
    │   ├── translate/            # 翻译插件（Google + 用户/环境/macOS 系统代理）
    │   └── settings/             # 内置系统设置页（BuiltInSystem，固定展示在首页末尾）
    ├── history/                  # 剪贴板历史持久化（纯文本 + PNG 文件）
    ├── hotkey/                   # 无 cgo 双击修饰键监听（macOS CGEventTap，支持 Ctrl/Option/Shift/Cmd 热切换）
    ├── icons/                    # 内嵌工具图标 PNG（256×256 透明底插画，来源 design/brand/prep_icons）
    ├── quickaction/              # 不依赖插件开关的系统级智能快捷动作（本地路径、URL、邮件、色值、JSON、Base64、算式）
    ├── recent/                   # 首页「最近使用」MRU 顺序持久化
    ├── theme/                    # Light/Dark 设计令牌与通用控件样式
    └── version/                  # 运行期版本变量（支持 -ldflags 注入）
```

---

## 3. 扩展新功能（插件与系统动作接口）

所有功能通过 `internal/feature` 中的接口接入，在 `main.go` 的 `ready()` 中注册，无需修改主面板核心交互逻辑：

| 接口 | 适用场景 | 关键约定 |
| :--- | :--- | :--- |
| `feature.Feature` | 所有内置工具的基础接口（`Meta()`、`Match()`、`MatchScoped()`） | `Metadata` 需填全 `ID`、`Name`、`Description`、`Version`、`Keywords`、`IconPNG`；图标用 `icons.PNG("<name>")`（`internal/icons`，256×256 透明底 PNG，没有图片就不显示图标）；非默认插件不放进 `config.DefaultEnabledPlugins` |
| `feature.ContextMatcher` | 需要根据首页输入或唤醒剪贴板内容主动推荐入口的插件（`MatchInput(InputPayload)`） | 仅在插件已启用时由 `Registry.SearchInput` / `SearchContext` 调用；禁用插件绝不出建议 |
| `feature.CustomViewFeature` | 进入后展示独立原生交互界面的工具（`RenderView(ViewHost)`） | 通过 `ViewHost.InitialInput` 接收带入内容；必须遵守 `DESIGN.md` 与 `internal/theme`；使用 `ui.OnCleanup` 清理副作用 |
| `feature.ContextActionProvider` | 不依赖插件开关、不显示在首页磁贴或插件市场的系统级快捷动作 | 通过 `Registry.AddContextActionProvider(...)` 注册（如 `internal/quickaction`），需保持高信噪比、避免误报 |

- **系统固定页面**：将 `Metadata.BuiltInSystem = true`（如 `settings`），会固定排在首页导航末尾、支持搜索，且不出现在插件市场开关列表中。
- **MyGo UI 注意事项**：
  - `ui.Watch` 在首次挂载时就会触发，需要在闭包中维护 `lastVal` 防止初始化误写状态；
  - `mygo.Dialog.Open/Save` 必须在后台 goroutine 中调用并用 `dialogOpen.Store(true)` 暂时屏蔽 `w.OnBlur` 隐藏，再通过 `postMain` 回调主线程；
  - 涉及后台 goroutine 读写配置或状态时必须加锁（如 `main.go` 的 `cfgMu`），确保 `go test -race` 零竞态。

---

## 4. 开发、测试与构建命令

```bash
# 校验 VERSION 格式 + go vet + mygo vet
make vet

# 全量离线单测 + 竞态检测（-race）
make test

# 编译本地命令行/主程序二进制（build/atools）
make build

# 打包 macOS .app（build/darwin-arm64/ATools.app）并自动执行 codesign 严格校验
make build-app

# 打包 macOS .app 与 .dmg 并校验签名
make build-dmg

# 跨平台编译验证（与 CI 一致）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/atools-linux . && rm -f /tmp/atools-linux
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./...
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ./...
```

### 测试规范

- **完全离线可测**：禁止测试依赖公网或本地监听真实端口（沙盒环境会阻止 `127.0.0.1` TCP 绑定）；HTTP 测试统一使用 `httptest.NewRecorder()` + 自定义 `http.RoundTripper`，系统能力（快捷键、剪贴板、打开文件/URL、开机启动）通过 `Options` 依赖注入替身。
- **UI 反应式健壮性**：使用 `ui.NewTester` 测试界面交互时，必须断言 `tt.Untracked()` 和 `tt.StaticEffects()` 均为空。
- **视觉检查**：新增或大幅调整原生视图后，建议检查 `internal/theme` 使用是否零硬编码，并可通过 `ui.NewTester` 2x 离屏渲染检查浅色/深色布局（检查完毕删除临时文件和图片，不提交到仓库）。

---

## 5. 版本管理与发版（CalVer）

- **格式**：`vYY.MMDD.R`（例如 `v26.1227.1`）——两位年份 + 四位月日 + 当日递增序号（跨天归 `1`）。
- **单一版本源**：仓库根目录 `VERSION` 是唯一来源，禁止在 `mygo.json` 或业务代码中硬编码版本号：
  - Go 代码通过 `version.go` 的 `//go:embed VERSION` 与 `Makefile` 的 `-ldflags` 注入 `atools/internal/version.Current`；
  - `make build-app` / `make build-dmg` 通过 `mygo build -version $(VERSION)` 自动写入 `Info.plist`（`CFBundleShortVersionString` / `CFBundleVersion`）及产物名。
- **升级与发版**：

```bash
make version                         # 查看当前版本
go run ./cmd/bumpversion -dry-run    # 预览下一个版本
make bump-version                    # 按当天日期生成下一版本并写回 VERSION

# 验证与打包
make vet && make test && make build-app

# 确认无误后手动提交并打 tag（不要在未获授权时自动 push）
VER=$(cat VERSION)
git add VERSION
git commit -m "发布: ${VER}"
git tag "${VER}"

# 维护者手动推送代码与标签到 GitHub 后，自动触发 .github/workflows/release.yml 打包发布
git push origin main "${VER}"
```

---

## 6. CI / CD 触发策略（`.github/workflows/`）

日常集成与版本发布拆分管理，平时 `push/PR` 不触发 macOS 打包：

- **CI（`.github/workflows/ci.yml`）**：
  - 日常 `push`（`main`）与 `pull_request`：仅运行 `ubuntu-latest`，执行 `bumpversion -check`、`go vet ./...`、`GOOS=darwin GOARCH=arm64 go vet ./...`、`mygo vet .`、`go test -count=1 ./...`、`go test -race -count=1 ./...`、`make build` + `-version` 断言，以及 `darwin/arm64` & `darwin/amd64` 交叉编译检查。
  - 手动触发（`workflow_dispatch`）：在 Linux 检查通过后追加运行 `macos-latest`，演练 `make build-app` 打包并校验版本号与签名。
- **CD 发布（`.github/workflows/release.yml`）**：
  - 仅在向 GitHub 推送 `v*` 标签（如 `v26.1227.1`）时触发（本地打 tag 未推送前不会运行）。
  - `verify`（`ubuntu-latest`）：强制校验 Git tag 与根目录 `VERSION` 完全一致（不一致直接失败），并跑通 vet / test (`-race`) / 交叉编译检查。
  - `release`（`macos-latest`，`needs: verify`，`permissions: contents: write`）：执行 `make build-dmg` 产出 `build/darwin-<arch>/atools-<short_version>-<arch>.dmg` 并做 `codesign --verify --deep --strict`、Info.plist 与包内二进制 `-version` 断言，同时用 `ditto` 打包 `.app.zip` 与 `SHA256SUMS.txt`，最后通过 `gh release create`（已存在时自动回退 `gh release upload --clobber`）幂等发布到 GitHub Releases。

---

## 7. macOS 签名与第三方内置二进制

### 应用签名（`Makefile` `verify-app-sign`）

- 当前未接入 Apple Developer 账号，`mygo build` 自动附加 **ad-hoc 签名**（`Signature=adhoc`，`Identifier=com.atools.app`，`LSUIElement=true`）。
- `make build-app` / `make build-dmg` 完成后会自动运行 `codesign --verify --deep --strict --verbose=2` 并校验 `Signature=` 字段存在。
- 重新编译后 ad-hoc 签名指纹（CDHash）会变化，macOS 可能再次提示授权「输入监控」，属无开发者证书时的正常现象。

### 图片压缩内置二进制（`internal/feature/imgcompress`）

- **引擎选型**：PNG 使用 `pngquant 3.0.3`（`--quality=65-95 --speed 3 --strip`，保留透明通道），JPEG 使用纯 Go 读取 EXIF 方向矫正后调用 `Mozilla mozjpeg 4.1.5 (cjpeg -quality 82 -optimize -progressive)`；压缩后未变小自动保留原图。
- **打包方式**：`internal/feature/imgcompress/tools/darwin-arm64/` 通过 `go:embed` 内置自包含的 `pngquant`、`cjpeg` 及运行库（`libjpeg.62.dylib`、`libpng16.16.dylib`、`liblcms2.2.dylib`），运行期释放至临时缓存目录通过 `exec.Command` 调用，主程序仍保持零 cgo。
- **跨平台降级**：非 `darwin/arm64` 环境回退查找系统 `PATH` 中的 `pngquant`/`cjpeg`，缺失时跳过实际压缩测试但核心逻辑测试保持运行。
- **许可证合规**：修改或更新内置二进制时必须同步维护 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)（含 `pngquant` GPL-3.0-or-later、`mozjpeg` BSD-3-Clause/IJG/zlib、`libpng`、`little-cms2` MIT）。

---

## 8. 持久化配置格式（`config.json`）

位于应用数据目录（macOS：`~/Library/Application Support/ATools/config.json`），读写均由 `internal/config` 保证原子写入与旧版本缺省字段向后兼容：

```json
{
  "trigger_mode": "double_ctrl",
  "trigger_shortcut": "",
  "double_ctrl_ms": 300,
  "max_items": 200,
  "clipboard_context_max_age_seconds": 600,
  "enabled_plugins": ["clipboard"],
  "proxy_mode": "system",
  "proxy_addr": ""
}
```

- 新增配置字段时必须使用 `omitempty` 并在 `config.normalize` 中补齐合理默认值，保证旧 `config.json` 无痛升级。

### 唤醒剪贴板上下文

- 仅限制自动识别。`clipboard_context_max_age_seconds` 缺失、非正或超出时长范围时取 600 秒；超过时限或已消费时，唤醒跳过内容读取。成功执行建议、带入工具、× / Backspace 清除均消费当次复制；Esc、执行失败、普通搜索不消费。
- MyGo 主线程串行处理监听、唤醒和消费。macOS 以启动会话和 NSPasteboard.changeCount 区分复制，监听与唤醒取先观察到的时间，同文重复制也重置。clipboard-context.json 仅保存版本、观察时间和状态，不存内容；同一版本重启沿用。无有效状态时首次识别按类型和哈希匹配历史 UpdatedAt，未知用首次观察时间。应用退出期间的新复制只能从重启观察时估算。无原生计数平台依赖变更通知，仅保证运行期跟踪。
