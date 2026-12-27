<div align="center">

<img src="resources/icon.png" width="88" height="88" alt="ATools Logo" />

# ATools

**轻量级桌面效率启动器 · 纯 Go 原生 UI 构建的 uTools 替代品**

![Go](https://img.shields.io/badge/Go-1.27.3-00ADD8?logo=go&logoColor=white)
![MyGo](https://img.shields.io/badge/MyGo-Native%20UI-111827)
![Platform](https://img.shields.io/badge/macOS-Native-000000?logo=apple&logoColor=white)
![pngquant](https://img.shields.io/badge/pngquant-3.0.3-10B981)
![mozjpeg](https://img.shields.io/badge/mozjpeg-4.1.5-F59E0B)

[核心特性](#核心特性) · [内置工具](#内置工具) · [技术栈](#技术栈与开源技术) · [安装与使用](#安装与快速使用) · [源码构建](#从源码构建) · [开发文档](AGENTS.md)

</div>

---

ATools 是一款面向 macOS 的轻量桌面效率工具箱，采用纯 Go 原生界面实现（无 Electron、无 WebView、无 cgo），启动迅速、内存占用低，自动适配系统浅色与深色外观。

## 核心特性

- **唤醒即用，智能识别剪贴板**：呼出面板时自动读取系统剪贴板最新内容——图片自动挂载预览并推荐压缩，本地路径、网址、色值、JSON、Base64、算式等直接给出可执行建议；普通文本或空剪贴板则保持清爽的首页导航，随时打字即可无缝搜索。
- **按需启用的内置插件市场**：默认仅启用「剪贴板」，其余官方小工具可在首页「插件市场」一键添加或移除，禁用工具不会干扰首页、最近使用和上下文推荐。
- **可定制的全局唤醒方式**：默认连续按两次 `Ctrl` 呼出或隐藏；可在内置「设置」中热切换为双击 `Option` / `Shift` / `Cmd`，或录制/选用组合快捷键（如 `⌥Space`、`⌃⇧Space`、`⌘⇧Space`），无需重启立即生效。
- **无边框原生面板与后台常驻**：居中毛玻璃面板支持按住空白区域自由拖拽移动（同屏记住位置、切屏自动居中）；关闭窗口后常驻菜单栏不退出，内置网络代理配置与登录时自启开关。

## 内置工具

### 官方插件（插件市场按需启用）

| 工具 | 关键词 | 默认启用 | 能力说明 |
| :--- | :--- | :---: | :--- |
| **剪贴板** | `剪贴板` `clip` `jqb` | 是 | 后台记录文本、图片（截图/复制像素）与 Finder 复制的单个/多个文件（保留 200 条、去重置顶、防自写循环），顶部支持「全部 / 文本 / 图片 / 文件」分类切换与搜索，回车一键写回系统剪贴板 |
| **时间戳转换** | `时间戳` `ts` `unix` | 否 | 秒/毫秒/纳秒与多时区日期双向转换、当前时间戳实时刷新与暂停、首页输入日期/时间戳直达 |
| **URL 编解码** | `url` `编码` `解码` | 否 | Query / Path 双向编解码，首页识别 `%XX` 与链接直接给出建议 |
| **随机数生成** | `随机数` `uuid` `pwd` | 否 | 随机密码（长度/字符集/排除相似字符/强度提示）、随机整数、UUID v4 与 Hex 生成 |
| **图片压缩** | `图片压缩` `压图` `tinypng` | 否 | 零配置视觉无损批量压缩（PNG 用 `pngquant`，JPEG 自动矫正 EXIF 方向并用 `mozjpeg`），支持逐张复制和批量另存为；仅对压缩后变小的本地文件提供覆盖操作，需二次确认 |
| **翻译** | `翻译` `translate` `fy` | 否 | 支持 **Google** 与 **有道** 双翻译源切换（记住默认源）、中英自动检测、多段拼接与代理配置 |

### 内置系统入口与唤醒快捷动作（始终可用）

- **插件市场 / 设置**：固定在首页导航中；「设置」统一管理唤醒快捷键、网络代理（跟随系统 / 手动代理 / 不使用）、登录时自动启动及应用版本。
- **唤醒自动识别动作**（不依赖插件开关）：
  - **本地存在路径**（支持 `~` 展开与引号清理）→「在文件夹中显示」（定位并选中），或按路径类型「打开目录」或「打开文件」
  - **网页链接**（`http://` / `https://`）→「在浏览器中打开」（协同 URL 编解码）
  - **邮箱地址** →「发送邮件」
  - **十六进制色值**（`#RGB` / `#RRGGBB` / `#RRGGBBAA`）→ 色块预览并复制 RGB
  - **合法 JSON** → 一键格式化并复制
  - **Base64 文本** → 解码预览并复制
  - **四则数学表达式** → 即时计算并复制结果

## 技术栈与开源技术

| 组件 | 标识 | 用途 |
| :--- | :--- | :--- |
| **[Go](https://go.dev/)** | ![Go](https://img.shields.io/badge/Go-1.27.3-00ADD8?style=flat-square&logo=go&logoColor=white) | 核心应用与全部业务逻辑，纯 Go 编译（`CGO_ENABLED=0`） |
| **[MyGo](https://github.com/egoist/mygo)** | ![MyGo](https://img.shields.io/badge/MyGo-Native%20UI-111827?style=flat-square) | 跨平台原生控件渲染、毛玻璃无边框窗口、托盘菜单与系统剪贴板/Shell 集成（无 WebView） |
| **[purego](https://github.com/ebitengine/purego)** | ![purego](https://img.shields.io/badge/purego-No%20cgo-2563EB?style=flat-square) | 无 cgo 调用 macOS CoreGraphics `CGEventTap` 实现低开销双击修饰键监听 |
| **[pngquant](https://pngquant.org/)** | ![pngquant](https://img.shields.io/badge/pngquant-3.0.3-10B981?style=flat-square) | 基于 `libimagequant` 的视觉无损 PNG 颜色量化与元数据剥离（内置 macOS arm64） |
| **[Mozilla mozjpeg](https://github.com/mozilla/mozjpeg)** | ![mozjpeg](https://img.shields.io/badge/mozjpeg-4.1.5-F59E0B?style=flat-square) | `cjpeg` 视觉无损渐进式 JPEG 压缩优化（内置 macOS arm64） |
| **翻译接口** | ![Google Translate](https://img.shields.io/badge/Google%20Translate-4285F4?style=flat-square&logo=googletranslate&logoColor=white) ![Youdao](https://img.shields.io/badge/Youdao%20Translate-FF6A00?style=flat-square) | 可插拔双翻译源，支持手动代理与 macOS 系统代理自动跟随 |
| **macOS 原生能力** | ![macOS](https://img.shields.io/badge/macOS-Native-000000?style=flat-square&logo=apple&logoColor=white) | `CGEventTap`、`scutil --proxy`、Finder 定位打开、登录项自启与明暗主题自适应 |
| **[GitHub Actions](https://github.com/xiaozuoyou/ATools/actions)** | ![GitHub Actions](https://img.shields.io/badge/GitHub%20Actions-CI-2088FF?style=flat-square&logo=githubactions&logoColor=white) | 自动化静态检查、竞态测试、跨平台编译与 macOS `.app` 打包校验 |

## 安装与快速使用

### 安装与首次打开（macOS）

- **从 Releases 下载**：推送 `v*` 版本标签后，GitHub Actions 会自动构建并发布 `.dmg` 安装镜像、`.app.zip` 与 `SHA256SUMS.txt` 至 [GitHub Releases](https://github.com/xiaozuoyou/ATools/releases)。
- **本机构建运行**：执行 `make build-app` 后，直接双击或运行 `open build/darwin-arm64/ATools.app` 即可启动。
- **下载的未公证应用**：当前版本使用 ad-hoc 签名、暂未接入 Apple Developer 公证。若通过浏览器或 Releases 下载后首次打开提示「无法验证开发者」，请在访达中**右键应用 → 打开**，或在 **系统设置 → 隐私与安全性** 底部点击 **仍要打开** 放行一次。
- **双击修饰键权限**：使用「双击 Ctrl / Option / Shift / Cmd」全局唤醒时，需在 **系统设置 → 隐私与安全性 → 输入监控** 中勾选 **ATools**（未授权时面板顶部会自动显示引导条；重新编译后如签名指纹变化需重新勾选）。切换为「组合快捷键」模式则不依赖输入监控权限。

### 常用操作

| 操作 | 按键 / 交互 |
| :--- | :--- |
| 呼出 / 隐藏面板 | 连续按两次 `Ctrl`（可在「设置」中修改） |
| 选择与执行 | 方向键 `←` `→` `↑` `↓` 选择，`Enter` 或单击进入/执行 |
| 忽略唤醒建议 / 返回首页 | 点击顶栏芯片 `×`，或在空搜索框按 `Backspace` |
| 隐藏窗口（后台常驻） | `Esc`、`Cmd+W` 或点击窗口外部 |
| 自由移动窗口 | 按住面板空白背景、页眉页脚或磁贴间隙拖动 |

配置文件与剪贴板历史默认保存在 `~/Library/Application Support/ATools/`（可通过菜单栏「打开数据目录」快速直达）。

## 从源码构建

需要 Go `1.27.3+`（建议在 macOS 上打包 `.app`）：

```bash
# 本地直接运行
CGO_ENABLED=0 go run .

# 打包 macOS .app（输出至 build/darwin-arm64/ATools.app 并自动校验签名）
make build-app

# 运行静态检查与全量测试（含 -race）
make vet && make test
```

发版采用 CalVer（`vYY.MMDD.R`）：维护者运行 `make bump-version` → 提交 → 按 `VERSION` 打 `v*` 标签并推送到 GitHub 后，`.github/workflows/release.yml` 会自动校验版本、打包 macOS `.dmg` 并发布到 GitHub Releases（仅推送仓库后才会触发；详细步骤见 [AGENTS.md](AGENTS.md)）。

## 文档与声明

- **开发与贡献指南**：架构说明、插件扩展接口、CalVer 发版、CI 策略与工程约定请见 [AGENTS.md](AGENTS.md)。
- **UI 设计规范**：视觉与组件设计令牌请见 [DESIGN.md](DESIGN.md)。
- **第三方开源声明**：内置的 `pngquant`、`mozjpeg` 及运行库版本与许可证请见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **仓库许可证**：当前仓库暂未指定开源许可证（未包含 `LICENSE` 文件）。
