<div align="center">

<img src="resources/icon.png" width="88" height="88" alt="ATools Logo" />

# ATools

**macOS 原生效率工具箱**

![Release](https://img.shields.io/github/v/release/xiaozuoyou/ATools?label=release)
![Go](https://img.shields.io/badge/Go-1.27.3-00ADD8?logo=go&logoColor=white)
![MyGo](https://img.shields.io/badge/MyGo-Native%20UI-111827)
![Platform](https://img.shields.io/badge/macOS-Apple%20Silicon-000000?logo=apple&logoColor=white)

[下载安装](#下载与安装) · [快速上手](#快速上手) · [内置工具](#内置工具) · [进阶说明](#进阶说明) · [源码构建](#从源码构建) · [更新日志](CHANGELOG.md)

</div>

ATools 是用 **Go + MyGo** 开发的 macOS 原生效率工具箱，体积小、内存占用少、运行流畅。无需注册登录，数据只保存在本机（仅翻译联网），支持深浅色主题和菜单栏常驻；目前提供内置工具，暂不支持第三方插件。

## 下载与安装

到 [GitHub Releases](https://github.com/xiaozuoyou/ATools/releases) 下载最新 `.dmg` 并拖入「应用程序」（仅支持 Apple Silicon 芯片）。应用未做 Apple 公证，首次打开若提示「无法验证开发者」，右键应用选择**打开**，或在**系统设置 → 隐私与安全性**点击**仍要打开**即可。

## 快速上手

呼出快捷键可在「设置」中自由修改（双击修饰键或任意组合键均可，即改即用，无需输入监控或辅助功能权限）。呼出后会自动识别最近复制的剪贴板内容并推荐对应工具；也可以直接输入关键词搜索，方向键选择、`Enter` 执行。

| 常用操作 | 按键 / 方式 |
| :--- | :--- |
| 呼出 / 隐藏面板 | 按设置的呼出快捷键 |
| 选择与执行 | 方向键 + `Enter`，或鼠标点击 |
| 返回上一步 / 清空输入 | `Esc`（有输入时先清空，再按返回首页） |
| 忽略剪贴板建议 / 回首页 | 点顶栏 `×`、在空搜索框按 `Backspace`，或按 `Esc` 后退 |
| 隐藏窗口（后台常驻） | 首页按 `Esc`、任意页按 `Cmd+W` 或点击窗口外部 |
| 分离独立窗口 | 进入自定义视图工具后点顶栏分离按钮；独立窗口默认屏幕居中、带自定义标题栏与右上角置顶按钮，失焦不隐藏，支持缩放与全屏 |
| 移动 / 调整窗口 | 拖动面板空白处移动；拖边缘或角落缩放（最小 680×400） |

## 内置工具

官方插件默认全部启用，可在首页「插件市场」随时移除或加回；移除后不会再出现在首页、最近使用和剪贴板推荐里。

| 工具 | 能干什么 |
| :--- | :--- |
| 剪贴板 | 记下最近复制的文字、图片和文件，方便随时找回复用 |
| 应用启动器 | 输应用名、中文全拼或拼音首字母，快速打开 App（仅 macOS） |
| 文件搜索 | 按文件名找本地文件和文件夹，能直接打开或在访达中定位 |
| 时间戳转换 | 时间戳和日期互转，支持不同时区 |
| URL 编解码 | 把链接里的 `%XX` 还原成可读文字，或反向编码 |
| Base64 编解码 | 上下布局实时 Base64 解码与标准编码，自动兼容标准、URL-safe 与无填充格式，支持首页识别预览 |
| JSON 格式化 | 树形预览与折叠 JSON、折叠摘要、节点搜索、方向键展开折叠、Path/Key/Value 详情面板与快捷复制，支持格式化与压缩 |
| 随机数生成 | 生成随机密码、随机整数、UUID 和 Hex |
| 计算器 | 边输边出结果的计算稿纸，可以用 `ans` 接着上一题算 |
| 翻译 | 中英互译、朗读原文和译文，支持配置代理（需联网） |
| 二维码 | 输入文字或链接生成二维码，也能识别图片里的二维码 |
| 图片压缩 | 批量压缩 PNG、JPEG，尽量压小体积又不明显损画质 |
| 图片剪裁 | 按像素或 1:1、4:3、16:9 预设裁剪图片 |
| 图片调整尺寸 | 按像素或百分比批量缩放图片 |
| 图片格式转换 | 批量转 PNG / JPEG / WebP，也支持导入 HEIC 图片 |
| 去除背景 | 用系统能力离线抠图，导出透明背景 PNG（需 macOS 14+） |

## 进阶说明

<details>
<summary><b>剪贴板识别与窗口细节</b></summary>

- 剪贴板自动识别只看应用观察到的最近变更：已执行过建议、点 `×` 关闭、按 `Esc` / `Backspace` 后退或超过默认时限（60 秒）的内容不再自动推荐；普通文本和空剪贴板回到首页导航。粘贴、拖入单张图片或唤醒识别到剪贴板图片时，系统级内置「识别图片中的文字」动作会直接出现在图片建议中（基于 macOS Vision 离线识别中英文，提取后自动复制并弹出 Toast 轻提示，无需插件开关与独立页面）；首页上下文建议会记住实际执行次数，把常用工具和快捷动作排在前面（未用过时保持默认顺序）。时效可在 `~/Library/Application Support/ATools/config.json` 中改 `clipboard_context_max_age_seconds`（秒，重启生效；旧默认值 600 会自动按 60 处理）。
- 外观默认跟随系统，可在「设置 → 外观」固定浅色或深色。
- 窗口在同一显示器上记住拖动位置，换显示器自动居中；隐藏再唤出保持当前大小，重启恢复 680×460。搜索框有文字时，上下拖动移窗、左右拖动选字。
- 自定义视图工具（时间戳转换、翻译、计算器、文件搜索、随机数生成、二维码、图片处理及设置等）均在视图内部自持输入与操作控件，主面板顶栏仅保留工具标签与分离/返回按钮；点顶栏分离按钮可弹出独立窗口，默认在当前屏幕居中（同工具多开自动微调错位）。独立窗口采用自定义标题栏（左上角展示圆角工具图标与标题、右上角固定置顶图标按钮，保留原生红黄绿按钮、拖动缩放、双击标题栏与原生全屏），失焦不隐藏，手动关闭（红灯或 `Cmd+W`）时自动清理后台任务与朗读，可与主面板同时运行且状态互不干扰。
- 主题色为浅灰底、白色卡片、墨色文字与靛蓝强调色。

</details>

<details>
<summary><b>系统兼容、卸载与自动更新</b></summary>

- Intel Mac 可自行从源码构建，但图片压缩不内置二进制，需在 `PATH` 中自备 `pngquant` 和 `cjpeg`；「去除背景」需 macOS 14+。Release 页另附 `.app.zip` 和 `SHA256SUMS.txt` 校验文件。
- **卸载**：在菜单栏图标菜单里退出 ATools，把应用拖进废纸篓；如需清除配置和剪贴板历史，再删除 `~/Library/Application Support/ATools/`。
- 默认在启动约 10 秒后检查更新，常驻期间每天检查一次，也可在「设置」或菜单栏图标里手动检查、关闭自动检查。发现新版本后可选择立即安装、稍后提醒或跳过；确认后自动下载、验签并提示重启。只有在更新窗口勾选自动安装后，后续版本才会在后台直接安装。
- 「设置」里可查看版本和检查状态、开关自动检查；稳定版只收正式版，Beta 版接收更高的 Beta 或正式版，升到正式版后回到稳定通道。
- 请把应用放在可写目录（如 `~/Applications`），不要直接从 DMG 运行。旧版没有更新入口需手动装一次；更新依赖访问 GitHub，更新后 macOS 可能要求重新放行。

</details>

<details>
<summary><b>各工具的详细规则与边界</b></summary>

- **应用启动器**：索引 `/Applications`、`/System/Applications`（含 Utilities）、`~/Applications`、CoreServices 和 Cryptex 的 Applications 目录（向下两层、不跟随目录链接）。首页最多显示 8 条，缓存超过一分钟自动刷新；也可进入工具输入「刷新」回车。
- **文件搜索**：调用系统 `mdfind`（Spotlight），不自行扫全盘；仅在首页手动输入/粘贴搜索时在后台低优先级异步联想并显示「正在搜索文件…」状态提示，不会在唤醒剪贴板文本时抢占首页或默认选中项。首页最多显示 6 条，工具页最多 50 条；支持回车打开、`Cmd+Enter` 在文件夹中显示、`Cmd+Shift+C` 复制路径。
- **图片剪裁**：支持粘贴、拖入或选择单张 PNG / JPEG（最多 5000 万像素）。另存 PNG 保留透明通道；覆盖原格式需二次确认（JPEG 会重新编码）。
- **图片调整尺寸**：支持多图批量缩放、锁定比例和预设，可逐张复制或另存到指定目录；覆盖原图需确认。
- **图片压缩**：arm64 内置 `pngquant`（PNG，`--quality=65-95`）与 `mozjpeg`（JPEG，自动矫正 EXIF 方向后质量 82 编码），按 CPU 核数并发处理 1–5 张。压完没变小会保留原图；可逐张复制、批量另存或确认后覆盖原图，退出工具或隐藏窗口会取消未完成任务。
- **图片格式转换**：支持 PNG、JPEG、WebP 和 GIF（仅首帧），工具内可导入 HEIC / HEIF（依赖系统 `sips`）。PNG 和无损 WebP 保留透明度；JPEG 用白底、质量 90；复制到剪贴板统一为 PNG。单图最多 5000 万像素，不保留原始元数据。
- **文件保存规则**：另存到原目录或批量另存遇到重名会自动加序号。「覆盖同名文件」需确认，只替换已存在的同名目标文件（例如 `a.png` 转 JPEG 时覆盖已有的 `a.jpg`、保留 `a.png`；同格式才会替换原图本身）。
- **去除背景**：仅用 macOS 14+ 的 Vision 离线抠图，不联网。单张 PNG / JPEG 最多 3200 万像素，可对照原图预览，复制或另存原尺寸透明 PNG；也可在原目录另存 `-cutout.png`（不覆盖已有文件）。主体不清晰时可能识别失败。
- **计算器**：本地使用 [Expr](https://expr-lang.org/) 求值，支持四则运算、括号、幂（`^`）、百分比（`200*15%`）、`pi`、`sqrt` 和三角函数（弧度）。回车或 `=` 记录，右侧点击算式或结果可填回输入框，最近 200 条存在应用数据目录的 `calculator.json`。

</details>

## 从源码构建

需要 Go `1.27.3+` 和 `make`；MyGo 通过 `go.mod` 的 tool 指令调用（`go tool mygo`），不用单独装 CLI。打包 `.app` 需在 macOS 上执行。

```bash
# 本地直接运行
CGO_ENABLED=0 go run .

# 打包 macOS .app（输出到 build/darwin-$(go env GOARCH)/ATools.app 并校验签名）
make build-app

# 静态检查与全量测试（含 -race）
make vet && make test
```

维护者发版：在 Mac 上用 `gh auth login` 登录后，运行 `make bump-version` 更新版本号（`vYY.MMDD.R`），更新 `CHANGELOG.md` 并提交、打同名标签，手动推送提交和标签；等 GitHub Actions（仅 Ubuntu）CI 通过后，在该提交上执行 `make release`（默认 Beta）或 `make release STABLE=1`（稳定版）。`make release DRY_RUN=1` 只打包校验不上传。发布需要本机更新签名私钥，产物在 `build/release/`，详见 [AGENTS.md](AGENTS.md)。

## 文档与声明

- [CHANGELOG.md](CHANGELOG.md)：版本更新记录
- [AGENTS.md](AGENTS.md)：架构、扩展接口、工程约定与发版指南
- [DESIGN.md](DESIGN.md)：UI 设计规范
- [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)：内置 `pngquant`、`mozjpeg` 等组件版本与许可证
- [GitHub Issues](https://github.com/xiaozuoyou/ATools/issues/new/choose)：Bug 反馈与功能建议

> 当前仓库暂未指定开源许可证（未包含 `LICENSE` 文件）。
