<div align="center">

<img src="resources/icon.png" width="88" height="88" alt="ATools Logo" />

# ATools

**轻量级桌面效率启动器 · 纯 Go 原生 UI 构建的 uTools 替代品**

![Release](https://img.shields.io/github/v/release/xiaozuoyou/ATools?label=release)
![Go](https://img.shields.io/badge/Go-1.27.3-00ADD8?logo=go&logoColor=white)
![MyGo](https://img.shields.io/badge/MyGo-Native%20UI-111827)
![Platform](https://img.shields.io/badge/macOS-Apple%20Silicon-000000?logo=apple&logoColor=white)

[核心特性](#核心特性) · [安装与使用](#安装与快速使用) · [内置工具](#内置工具) · [更新日志](CHANGELOG.md) · [技术栈](#技术栈与开源技术) · [源码构建](#从源码构建) · [开发文档](AGENTS.md)

</div>

---

ATools 是一款面向 macOS 的轻量桌面效率工具箱：连续按两次 `Ctrl` 呼出面板，自动识别剪贴板内容并给出可执行动作。

**与 uTools 的差异**：界面与逻辑全部原生实现，不依赖 Electron / WebView，启动快、内存占用低；无需注册登录，配置与剪贴板历史只保存在本机（仅翻译需要联网）。代价是目前仅提供内置插件，暂不支持第三方插件生态。

## 核心特性

- **唤醒即用**：呼出面板时自动读取最近 10 分钟内尚未使用或关闭的剪贴板内容——图片按已启用的插件给出压缩、剪裁、去除背景等建议，本地路径、网址（含裸域名）、色值、JSON、Base64、算式直接给出可执行动作；已使用、点 `×` 关闭或超过 10 分钟的内容不再重复识别，普通文本或空剪贴板则回到清爽的首页导航。
- **插件按需启用**：官方插件默认全部启用，可在首页「插件市场」随时移除或加回；被禁用的工具不会出现在首页、最近使用和上下文推荐中。
- **唤醒方式可定制**：默认双击 `Ctrl`，可在「设置」中热切换为双击 `Option` / `Shift` / `Cmd`，或录制组合快捷键（如 `⌥Space`、`⌃⇧Space`），无需重启立即生效。双击唤醒不需要「输入监控」或「辅助功能」授权。
- **原生面板，后台常驻**：居中的不透明浅灰无边框窗口（白色卡片、墨色文字、靛蓝强调色），按住空白处可自由拖拽（同屏记住位置、切屏自动居中）；关闭窗口后常驻菜单栏不退出。
- **明暗自适应**：默认跟随系统浅色 / 深色外观，可在「设置 → 外观」里强制浅色或深色，切换后立即生效并记住选择。

## 安装与快速使用

### 系统要求

- **Apple Silicon（arm64）macOS**：官方 Releases 产物为 arm64，开箱即用。
- **Intel Mac**：可自行从源码构建，但「图片压缩」不内置二进制，需自行在 `PATH` 中提供 `pngquant` 与 `cjpeg`，否则 PNG / JPEG 不会被压缩。

### 安装与首次打开

- **下载安装**：前往 [GitHub Releases](https://github.com/xiaozuoyou/ATools/releases) 下载最新 `.dmg`，挂载后把 ATools 拖入「应用程序」；同页还提供 `.app.zip` 与 `SHA256SUMS.txt` 校验文件。
- **未公证应用**：当前为 ad-hoc 签名、暂未接入 Apple Developer 公证。首次打开提示「无法验证开发者」时，在访达中**右键应用 → 打开**，或在 **系统设置 → 隐私与安全性** 底部点击 **仍要打开** 放行一次。

### 自动更新

首次安装支持更新的版本后，ATools 默认在启动约 10 秒后检查更新，常驻期间每天检查。发现新版时，可选择安装、稍后提醒或跳过。确认安装后下载并验签，按提示重启即可；只有在更新窗口另行勾选自动安装后，后续版本才会在后台安装。

在「设置」查看版本和检查状态、关闭自动检查，或从设置和托盘点「检查更新」。稳定版只接收正式版；Beta 接收更高版本的 Beta 或正式版，升级到正式版后转为稳定通道。

请将应用放在可写目录（如个人的 `~/Applications`），不要直接从 DMG 运行。旧版没有更新入口，需手动升级一次。更新依赖 GitHub 网络连接；更新后 macOS 可能要求重新放行。

### 常用操作

| 操作 | 按键 / 交互 |
| :--- | :--- |
| 呼出 / 隐藏面板 | 连续按两次 `Ctrl`（可在「设置」中修改） |
| 选择与执行 | 方向键 `←` `→` `↑` `↓` 选择，`Enter` 或单击进入/执行 |
| 忽略唤醒建议 / 返回首页 | 点击顶栏芯片 `×`，或在空搜索框按 `Backspace` |
| 返回上一步 | 工具内按 `Esc` 返回首页；有搜索或筛选时先清空输入，剪贴板建议可临时收起 |
| 隐藏窗口（后台常驻） | 在无输入、无提示的首页按 `Esc`；任意页面按 `Cmd+W` 或点击窗口外部 |
| 调整窗口大小 | 拖动窗口边缘或角落，最小 680×400；隐藏再唤出沿用当前大小，重启恢复 680×460 |
| 自由移动窗口 | 拖动面板空白处、页眉页脚、磁贴间隙或顶部搜索框。搜索框为空时可向任意方向拖动；有文字时，先上下拖动移窗，左右拖动选字 |

> 唤醒剪贴板建议的时效可通过数据目录 `config.json` 的 `clipboard_context_max_age_seconds` 调整（秒，默认 `600`，重启生效）；服务本身不提供复制时间，以应用观察到变化的时间估算。

### 卸载与重置

- **卸载**：菜单栏图标 →「退出」，再把应用从「应用程序」拖到废纸篓。
- **清除数据**：删除 `~/Library/Application Support/ATools/`（含 `config.json` 与剪贴板历史）即可恢复初始状态。

## 内置工具

### 官方插件（默认全部启用，可在插件市场移除）

| 工具 | 关键词 | 能力说明 |
| :--- | :--- | :--- |
| **剪贴板** | `剪贴板` `clip` `jqb` | 后台记录文本、图片与 Finder 复制的文件；保留 200 条、去重置顶，支持「全部 / 文本 / 图片 / 文件」分类与搜索，回车写回系统剪贴板 |
| **时间戳转换** | `时间戳` `ts` `unix` | 秒 / 毫秒 / 纳秒与多时区日期双向转换，当前时间戳实时刷新，首页输入日期或时间戳直达 |
| **URL 编解码** | `url` `编码` `解码` | Query / Path 双向编解码，首页识别 `%XX` 与链接直接给出建议 |
| **随机数生成** | `随机数` `uuid` `pwd` | 随机密码（长度 / 字符集 / 强度提示）、随机整数、UUID v4 与 Hex |
| **图片剪裁** | `剪裁` `裁剪` `裁切` `切割` `crop` | 粘贴、拖入或选择单张 PNG / JPEG（最多 5000 万像素），按左上角 X、Y 和宽高实时预览；支持居中 1:1、4:3、16:9 预设。复制或另存为 PNG 保留透明度，二次确认后可按原格式覆盖（JPEG 会重新编码） |
| **图片调整尺寸** | `调整尺寸` `改大小` `resize` `缩放` | 粘贴、拖入或选择多图，按宽、高或百分比批量缩放；支持锁定比例、预设、逐张复制和选择目录另存，覆盖原图需确认 |
| **图片压缩** | `图片压缩` `压图` `tinypng` | 零配置视觉无损批量压缩（PNG 用 `pngquant`，JPEG 自动矫正 EXIF 方向并用 `mozjpeg`），支持逐张复制与批量另存为；覆盖原文件需二次确认 |
| **图片格式转换** | `格式转换` `convert` `heic` `webp` | 粘贴、拖入或多选图片，批量转 PNG / JPEG / WebP，逐张复制或批量保存 |
| **应用启动器** | `应用` `打开应用` `app` `launcher` | 首页或工具内输入 Finder 显示名、应用包名、中文全拼或首字母，回车或点击打开 |
| **文件搜索** | `文件搜索` `文件` `找文件` `file` `filesearch` `spotlight` | 基于 macOS Spotlight 按文件名快速查找本地文件与文件夹，支持首页联想、默认打开、在文件夹中显示与复制路径 |
| **去除背景** | `去除背景` `抠图` `removebg` `bg` | macOS 14+，用系统 Vision 离线提取前景，无需密钥。拖入、粘贴或选择单张 PNG / JPEG（最多 3200 万像素），对照原图预览，复制或另存为原尺寸透明 PNG；文件还可在原目录保存 `-cutout.png` 副本，不覆盖已有文件。主体不明显时可能无法识别 |
| **二维码** | `二维码` `qrcode` `qr` `扫码` | 离线生成与识别二维码：输入文本、网址或联系方式实时生成（支持 L/M/Q/H 纠错与 256/512/1024 尺寸），支持复制图片与保存 PNG；支持选择、拖入或粘贴图片解析二维码并一键复制文本 |
| **计算器** | `计算器` `计算` `calc` `calculator` `算式` | 计算稿纸，实时预览，回车或 `=` 记录，`ans` 引用本张上一条结果 |
| **翻译** | `翻译` `translate` `fy` | Google 翻译，左侧输入原文、右侧查看译文，两栏可独立滚动；支持中英自动检测、原文与译文语音朗读、多段拼接、代理配置和 `Cmd+Enter` 立即翻译 |

启用图片格式转换后，首页粘贴图片即可进入。支持 PNG、JPEG、WebP 和 GIF（仅首帧）；工具内还可导入 HEIC / HEIF（依赖 macOS 自带的 `sips`，不可用时仅该项失败）。PNG 与无损 WebP 保留透明度，JPEG 使用白底、质量 90。单图最多 5000 万像素，转换不保留原始元数据。复制到剪贴板使用 PNG。

「保存到原目录」和批量「另存为」遇到重名自动编号。「覆盖同名文件」需确认，仅替换原目录中已存在的目标文件，例如将 `a.png` 转为 JPEG 会覆盖已有的 `a.jpg`，保留 `a.png`；同格式时会替换原图。

应用启动器仅在 macOS 提供。后台索引 /Applications、/System/Applications（含 Utilities）、~/Applications、系统 CoreServices 和 Cryptex 的 Applications 目录，最多向下两层，不跟随目录链接。首页最多展示 8 个匹配项。缓存超过一分钟后再次搜索会自动更新，也可进入工具输入「刷新」并回车。

文件搜索仅在 macOS 可用，调用系统自带 `mdfind`（Spotlight）按文件名异步检索并防抖刷新，不自行遍历全盘。首页最多展示 6 条匹配并可一键进入工具页查看更多（最多 50 条），支持上下键选择、回车打开、`Cmd+Enter` 在文件夹中显示与 `Cmd+Shift+C` 复制路径。非 macOS 平台显示不支持提示。

去除背景仅在 macOS 14+ 提供，使用系统 Vision 前景蒙版离线处理，不联网、不引入额外模型；单张 PNG/JPEG 最多 3200 万像素，主体不清晰时可能识别失败。

计算器使用 [Expr](https://expr-lang.org/) 在本地求值，支持四则运算、括号、幂（`^`）、数字百分比（`200*15%`）、`pi`、`sqrt` 和三角函数（弧度）。新建稿纸保留历史；点击右侧算式或结果可填回顶栏。最近 200 条保存在应用数据目录的 `calculator.json`，可逐条删除或清空。

## 技术栈与开源技术

ATools 以 **Go** 编写全部业务逻辑，通过 [MyGo](https://github.com/egoist/mygo) 渲染原生控件与不透明面板窗口，并借助 [purego](https://github.com/ebitengine/purego) 在不引入 cgo 的前提下调用 macOS 系统能力（`CGEventSourceFlagsState` 修饰键轮询、代理读取、Finder 定位等）。

图片调整尺寸使用纯 Go [imaging](https://pkg.go.dev/github.com/disintegration/imaging) 的 Lanczos 重采样，无需安装外部工具。锁定比例时以最后修改的宽或高为准，每张图片分别保持原比例；输入框显示首张尺寸，列表按像素面积估算文件大小。PNG 保留透明度，JPEG 缩放时校正方向并以质量 95 编码，缩放后不保留原始元数据。GIF 和动态 PNG 仅导出首帧 PNG，不覆盖动图。另存副本自动避开同名文件。

图片压缩先按导入顺序显示列表，再在后台逐张处理。根据可用 CPU 核数自动同时处理 1–5 张，单核和双核串行。已完成的图片可立即复制或另存，整批完成后显示节省空间，并可二次确认覆盖有源文件的压缩结果。清空、退出工具或隐藏面板会取消未完成的任务。

图片压缩内置 [pngquant](https://pngquant.org/) 3.0.3 与 [Mozilla mozjpeg](https://github.com/mozilla/mozjpeg) 4.1.5（macOS arm64），翻译基于 Google 翻译接口；各组件版本与许可证详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 从源码构建

需要 Go `1.27.3+` 与 `make`；MyGo 通过 `go.mod` 的 tool 指令调用（`go tool mygo`），无需单独安装 CLI。打包 `.app` 需在 macOS 上执行。

```bash
# 本地直接运行
CGO_ENABLED=0 go run .

# 打包 macOS .app（输出至 build/darwin-$(go env GOARCH)/ATools.app 并自动校验签名）
make build-app

# 静态检查与全量测试（含 -race）
make vet && make test
```

## 检查与发版

GitHub Actions 仅在 Linux 上检查 main 推送、面向 main 的 PR 和手动运行。推送标签不会打包或发布。

维护者在 Mac 上用 `gh auth login` 登录 GitHub CLI。运行 `make bump-version` 更新 CalVer（`vYY.MMDD.R`），提交后按 `VERSION` 打标签，手动推送提交与标签。确认 CI 通过、工作区干净后，在该提交上发布：

- `make release`：默认发布 Beta 预发布版。
- `make release STABLE=1`：发布稳定版。
- `make release DRY_RUN=1`：只打包校验，不上传，可在打标签前演练。

发布和演练均需本机更新签名私钥。除安装包外，还会生成签名更新归档及按架构区分的 JSON 清单。产物在 `build/release/`。重复发布会覆盖同名附件并更新标题和预发布状态，详见 [发版指南](AGENTS.md)。

## 文档与声明

- **更新日志**：各版本功能变更与修复记录请见 [CHANGELOG.md](CHANGELOG.md)。
- **开发与贡献指南**：架构说明、插件扩展接口、CalVer 发版、CI 策略与工程约定请见 [AGENTS.md](AGENTS.md)。
- **UI 设计规范**：视觉与组件设计令牌请见 [DESIGN.md](DESIGN.md)。
- **第三方开源声明**：内置的 `pngquant`、`mozjpeg` 及运行库版本与许可证请见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **问题反馈**：Bug 反馈与功能建议请通过 [GitHub Issues](https://github.com/xiaozuoyou/ATools/issues/new/choose) 表单提交。
- **仓库许可证**：当前仓库暂未指定开源许可证（未包含 `LICENSE` 文件）。
