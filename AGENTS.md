# AGENTS.md — ATools 开发指南

面向开发者与 AI Agent 的架构约定与工程规范。用户向介绍见 [README.md](README.md)。

---

## 1. 硬约束（不可违背）

- **纯 Go + 原生 UI，零 cgo、零 WebView**：必须保持 `CGO_ENABLED=0` 可编译；UI 用 `github.com/egoist/mygo`，系统调用仅在必要时通过 `purego` 或 mygo 原生能力实现。
- **设计规范强制**：所有 UI 变更必须先读 [DESIGN.md](DESIGN.md)，颜色/字号/圆角/间距统一引用 `internal/theme` 令牌（自动适配浅色/深色），**禁止硬编码色值与裸字号**。
- **克制文案**：界面默认不加解释性副标题与冗长说明。
- **不造轮子**：编解码、压缩等基础算法优先用成熟工具或标准库。
- **Git 纪律**：`main` 保持线性历史（禁止 merge commit，合入前先 rebase / fast-forward）；未经用户明确指示，不执行 `git push`，不修改或删除已有 tag。提交标题与分组规则遵循 git-commit skill。

---

## 2. 扩展新功能

接口定义与用途以 `internal/feature/feature.go` 的 godoc 为准，此处只记代码里看不出来的约定：

- 新功能实现 `internal/feature` 相应接口后，必须在 `main.go` 的 `ready()` 注册；新增官方插件还要把 ID 加进 `config.DefaultEnabledPlugins`。
- 图标统一用 `icons.PNG("<name>")`（256×256 透明底 PNG）。
- **后台并发任务统一用 `internal/async`**（Pool / RunBatch / Runner），不要各自手写 goroutine 状态机。
- **MyGo 注意事项**（易踩坑）：
  - `ui.Watch` 首次挂载即触发，需用 `lastVal` 防初始化误写；
  - `mygo.Dialog.Open/Save` 必须在后台 goroutine 调用，用 `dialogOpen.Store(true)` 屏蔽 `OnBlur` 隐藏，再 `postMain` 回主线程；
  - 视图层防抖/定时统一用 `c.After`（走 MyGo 虚拟时钟，便于测试确定性推进），避免在 `RenderView` 内手写 `time.AfterFunc` + `c.Post`；
  - `ui.List` 是虚拟化列表，测试不得假设视口外行已挂载，断言非首屏条目须先滚动/键盘导航带入视口；
  - 后台 goroutine 读写共享状态必须加锁，保证 `go test -race` 零竞态。

---

## 3. 构建与测试

```bash
make vet        # VERSION 校验 + go vet + mygo vet
make test       # 本机全量单测 + -race
make test-linux # Docker Linux 全量测试（无 CJK 对齐 CI + -race + CJK 字体）
make build      # build/atools
make build-app  # 打包 .app + codesign 严格校验
make build-dmg  # .app + .dmg
# 跨平台验证（与 CI 一致）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ./...
```

测试规范：

- **完全离线**：禁止依赖公网或绑定真实端口；HTTP 用 `httptest.NewRecorder` + 自定义 `RoundTripper`，系统能力经依赖注入替身。
- **分层与门禁**：CI 只有 Linux runner（无 CJK 字体、Pango 文本塑形）；macOS 能力优先用注入/子进程桩做跨平台覆盖，真实系统行为用 `*_darwin_test.go` 本机离线验证。涉及 UI/布局/异步视图改动在合入前、以及每次发版前**必须运行 `make test-linux`**，提前在本地拦截 Linux 字体度量与时序差异（日常开发 `make test` 保持纯本机快速运行）。
- `ui.NewTester` 测试必须断言 `tt.Untracked()` 与 `tt.StaticEffects()` 均为空；异步等待超时必须打印 `tt.Texts()` 便于定位。

---

## 4. 版本与发版（CalVer）

- 格式 `vYY.MMDD.R`；`VERSION` 文件是唯一来源，禁止在 `mygo.json` 或代码中硬编码。
- 发版流程：

```bash
make bump-version
# 同步更新 CHANGELOG.md：归档 [Unreleased] 并补底部对比链接
make vet && make test && make test-linux
git add VERSION CHANGELOG.md && git commit -m "发布: vXX.XXXX.X"
git tag "$(cat VERSION)"
git push origin main "refs/tags/$(cat VERSION)"   # 仅维护者确认后手动执行
make release        # 默认 Beta；稳定版 make release STABLE=1
```

- `make release` 要求工作区干净、标签指向 HEAD；Release 说明自动读取 CHANGELOG 当前版本段落，缺失会中止。

### 自动更新密钥（重要）

Ed25519 私钥在 `~/Library/Application Support/mygo/update-keys/ATools/mygo-update.key`（权限 600，禁止入库），**已有密钥不要重新生成**；丢失私钥则旧用户无法自动更新。公钥固定在 `mygo.json`。

---

## 5. 其他约定

- **签名**：无 Apple Developer 账号，`mygo build` 自动 ad-hoc 签名；`make build-app`/`build-dmg` 自动验签。
- **内置二进制**：图片压缩内置 `pngquant` + `mozjpeg`（darwin/arm64，`go:embed` + `exec`）；修改内置二进制必须同步 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **配置**：config.json 新增字段必须带 `omitempty` 并在 `config.normalize` 补默认值，保证旧配置无痛升级。
