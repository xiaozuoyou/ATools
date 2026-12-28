# ATools 设计规范（Design System）

ATools 的视觉与交互设计规范。**所有原生 UI 页面与新增内置工具（包括后续扩展模块）必须统一引用 `internal/theme` 中的设计令牌（Design Tokens），禁止在业务或视图文件中硬编码颜色（Hex/RGB/RGBA）、字号、圆角或间距魔数。**

---

## 1. 设计原则

- **轻盈克制**：延续 uTools / macOS 原生启动器的清爽层次，用浅灰/柔和中性色区分结构，不用高饱和大色块压迫视觉。
- **不透明、安静的中性画布**：主窗口是不透明面板（`mygo.WindowOptions` 不设置 `Transparent` / `Vibrancy`，不使用毛玻璃材质）。所有层次都由令牌绘制：浅灰画布 + 白色卡片 + 墨色文字 + 克制的靛蓝强调色 + 暖色提示，任何桌面背景上观感一致。
- **对比度优先**：所有文字与背景（含选中态、悬停态、禁用态）必须保证可读性，禁止依赖 UI 框架的默认反白配色（例如浅底白字）。
- **单一数据源**：颜色、字体层级、圆角、间距、组件尺寸和按钮样式全部收口于 [`internal/theme/theme.go`](internal/theme/theme.go)。
- **焦点可预期**：通用搜索列表与插件市场列表通过 `.KeepFocus()` 保留顶栏输入焦点，不抢占键盘，不绘制突兀的蓝色焦点外框。

---

## 2. 颜色语义体系（浅色 + 深色）

代码通过 `theme.*` 语义色（底层由 `style.LightDark(light, dark)` 驱动）自动跟随系统外观。**所有令牌都是不透明色值**，不依赖窗口材质或半透明叠加。

### 2.1 画布与表面层级

| Token | 浅色模式 | 深色模式 | 用途 |
| --- | --- | --- | --- |
| `BgWindow` | `#F2F2F3` | `#1B1B1D` | 面板画布底色（窗口背景） |
| `BgSurface` | `#FFFFFF` | `#242427` | 工具卡片、次按钮与危险按钮常态底色、缩略图底框 |
| `BgSurfaceSubtle` | `#E8E8EB` | `#2B2B2F` | 顶栏分段容器、禁用按钮底色 |
| `BgSurfaceStrong` | `#DCDCE0` | `#34343A` | 顶栏左侧工具分段标签底色、粘贴图片芯片底色 |
| `BgResultField` | `#F4F4F6` | `#1F1F22` | 卡片内只读结果展示框（相对卡片略微内凹） |
| `BgFooter` | `#EDEDF0` | `#1F1F22` | 页脚提示条底色（不透明，仅比画布略深/略浅） |
| `BgBannerWarn` | `#FDF6E3` | `#2A2413` | 警告横幅背景（暖色提示） |
| `BgToast` | `#1F1F23` | `#34343B` | Toast 轻提示胶囊底色（浅色反色墨底，深色抬升石墨底） |

### 2.2 交互状态色（悬停 / 选中 / 按下 / 危险悬停）

| Token | 浅色模式 | 深色模式 | 用途 |
| --- | --- | --- | --- |
| `BgHover` | `#E9E9EC` | `#2E2E33` | 磁贴、列表行、次按钮悬停底色 |
| `BgHoverStrong` | `#D9D9DE` | `#3C3C43` | 顶栏关闭按钮 `×` 悬停底色 |
| `BgSelected` | `#E4E4E8` | `#35353B` | 列表选中行、首页选中磁贴底色（中性灰，不带强调色偏色） |
| `BgPressed` | `#DCDCE1` | `#3A3A41` | 次按钮按下底色 |
| `BgDangerHover` | `#FCEDED` | `#3A1F22` | 移除/危险次按钮悬停与按下底色、错误提示条底色 |
| `BgSearchMatch` | `#FCF3D6` | `#2C2616` | 树形搜索命中行浅暖色底色（非当前定位项） |
| `BgSearchMatchCurrent` | `#FBE7AC` | `#3C3218` | 树形搜索当前定位命中行强调底色 |

### 2.3 边框与分割线

| Token | 浅色模式 | 深色模式 | 用途 |
| --- | --- | --- | --- |
| `BorderDivider` | `#E2E2E6` | `#2E2E33` | 顶栏/内容区/页脚 1px 分割线 |
| `BorderSubtle` | `#E4E4E8` | `#333338` | 卡片、顶栏胶囊、结果框 1px 细边框 |
| `BorderControl` | `#D2D2D8` | `#44444C` | 次按钮与输入控件边框 |
| `BorderSelected` | `#D8D8DE` | `#3E3E45` | 首页选中磁贴 1px 边框 |
| `BorderDangerHover` | `#F2B8B8` | `#7A2B2B` | 移除/危险按钮悬停边框 |
| `BorderSearchMatchCurrent` | `#D49B1A` | `#C99220` | 树形搜索当前定位命中行 1px 强调边框 |
| `BorderToast` | `#2E2E34` | `#4B4B55` | Toast 轻提示胶囊 1px 轮廓边 |

### 2.4 文字与语义状态色（对比度约束）

所有正文/辅助文字在对应底色与 `BgSelected` / `BgHover` 上须满足 **WCAG AA ≥ 4.5:1**（`internal/theme/theme_test.go` 自动校验）：

| Token | 浅色模式 | 深色模式 | 用途 |
| --- | --- | --- | --- |
| `TextPrimary` | `#1C1C1E` | `#F3F3F4` | 主标题、选中行标题、按钮主文字（严禁在浅底上变白） |
| `TextSecondary` | `#55555C` | `#B4B4BC` | 插件简介、次级按钮辅助文字 |
| `TextMuted` | `#66666E` | `#9A9AA3` | 副标题、版本号、表单标签、页脚提示、占位提示 |
| `TextDisabled` | `#85858D` | `#7A7A83` | 禁用按钮与不可操作态文字 |
| `TextOnAccent` | `#FFFFFF` | `#FFFFFF` | 仅用于实心 `Accent` 主按钮及彩色图标内白色 SVG |
| `TextToast` | `#F5F5F7` | `#F5F5F7` | Toast 轻提示正文（在 `BgToast` 上满足 AAA ≥ 7:1 对比度） |
| `ToastIconSuccess` | `#4ADE80` | `#5FD28F` | Toast 成功态对勾图标 |
| `ToastIconError` | `#F87171` | `#F5A3A3` | Toast 错误态警示图标 |
| `Accent` | `#4C51D9` | `#5A60E0` | 主按钮底色、列表选中左侧细条、密码最高强度（靛蓝，仅用于少量焦点） |
| `AccentHover` | `#4348C4` | `#6B70EA` | 主按钮悬停底色 |
| `AccentPressed` | `#3A3FAE` | `#4E54CF` | 主按钮按下底色 |
| `Success` | `#2F9E5E` | `#3FBF74` | 密码「强」指示条 |
| `SuccessBg` | `#E9F7EF` | `#16301F` | 「已添加」状态徽章底色 |
| `SuccessText` | `#0F6B3C` | `#5FD28F` | 「已添加」状态徽章文字、体积减小反馈 |
| `Warning` | `#D08700` | `#E0A021` | 密码「中」强度指示条 |
| `WarningText` | `#8A5A00` | `#E8B84A` | 体积增大警告文字（满足 AA 对比度） |
| `Danger` | `#D64545` | `#E5484D` | 密码「弱」强度指示条 |
| `DangerText` | `#A62B2B` | `#F5A3A3` | 移除/危险按钮悬停文字 |
| `SyntaxKey` | `#3B42B0` | `#9BA3FA` | JSON 等结构化视图的键名着色 |
| `SyntaxString` | `#136F40` | `#6AD496` | 字符串字面量着色 |
| `SyntaxNumber` | `#A24B08` | `#F0A95C` | 数值字面量着色 |
| `SyntaxBool` | `#8B2D7B` | `#DE9CEB` | 布尔字面量着色 |
| `SyntaxNull` | `#585E6B` | `#A1A8B5` | `null` 字面量着色 |

---

## 3. 字体与字号层级

| 层级 Token | 字号 (DIP) | 推荐字重 | 使用场景 |
| --- | --- | --- | --- |
| `FontSizeDisplay` | `20` | Regular / Semibold | 首页万能搜索框、实时时间戳大数字、随机结果主展示 |
| `FontSizeTitle` | `16` | Semibold | 较长随机结果（UUID / 64 位字符） |
| `FontSizeBody` | `13.5` | Medium / Semibold | 搜索列表标题、插件市场标题 |
| `FontSizeControl` | `13` | Regular / Semibold | 顶栏工具名与输入、标准操作按钮、转换结果框 |
| `FontSizeSub` | `12` | Regular / Medium | 分区标题（最近使用）、插件描述、表单标签、紧凑按钮 |
| `FontSizeMeta` | `11.5` | Regular | 首页磁贴名称、列表副标题、实时日期副文本 |
| `FontSizeMicro` | `11` | Regular / Medium | 页脚快捷键提示、版本号、状态徽章、强度标签 |

**数字对齐规则**：凡会高频跳变或列对齐的数值（实时时间戳、转换输入/输出、长度输入框、生成结果），必须附加 `style.FontFeatures("tnum")` 启用等宽数字。

---

## 4. 间距、圆角与组件尺寸

### 4.1 间距阶梯（4pt 基准）

- `Space2XS = 2`、`SpaceXS = 4`、`SpaceSM = 6`、`SpaceMD = 8`、`SpaceLG = 10`、`SpaceXL = 12`、`Space2XL = 14`、`Space3XL = 16`、`Space4XL = 18`、`Space5XL = 20`
- 页面主容器统一水平内边距：`18`（工具页/页脚/顶栏）或 `20`（首页磁贴网格）。
- 顶栏有内容预览时，芯片距窗口左侧 12、顶部 8，建议列表水平留白 8，行内上下留白 6。
- 卡片内部标准留白：`Padding(10, 14)` 或 `Padding(12, 14)`，卡片间距 `Gap(10)`。

### 4.2 圆角规范

- `RadiusXS = 2`：列表左侧选中细条、密码强度条
- `RadiusIconSM = 5`：顶栏粘贴图片芯片缩略图
- `RadiusSM = 6`：按钮、状态徽章、结果展示框、关闭按钮、剪贴板缩略图
- `RadiusBadge = 7`：顶栏左侧工具分段标签
- `RadiusMD = 8`：通用列表行、`32×32` 列表图标
- `RadiusLG = 9`：插件市场行容器
- `RadiusXL = 10`：顶栏分段外框、工具卡片、首页磁贴
- `RadiusToast = 16`：Toast 轻提示胶囊圆角
- `RadiusWindow = 16`：主窗口圆角

### 4.3 图标与标准尺寸

工具图标是 `internal/icons` 内嵌的 **256×256 透明底 PNG 图片**：图像模型生成的哑光 3D 插画，经 `design/brand/prep_icons` 归一化（按透明内容裁切、居中、内容长边占 86%、盒式降采样）后复制进来。图标是图片资源，不受主题令牌约束，但**必须是透明背景、无底板、无文字**，主体颜色在浅色画布（`#F2F2F3` / 卡片 `#FFFFFF`）与深色画布（`#1B1B1D` / 卡片 `#242427`）上都要看得清。图标只有图片一种形式，没有 PNG 的条目不显示图标。

- 顶栏工具图标：`20×20`
- 列表行图标：`32×32`
- 首页磁贴 & 插件市场图标：`42×42`
- 首页磁贴宽度：`76`（单行最多 `7` 列，水平间距 `14`）
- 首页磁贴名称：最多两行（超出以 `…` 截断），固定行高 `15`、名称区固定两行高度 `30`（`TileNameMaxLines` / `TileNameLineHeight` / `TileNameHeight`）；名称区始终占满两行，保证同一行磁贴等高，单行名称与两行名称的首行对齐。磁贴水平内边距 `2`，让 6 字名称保持单行。
- 剪贴板图片缩略图：`56×36`；顶栏粘贴图片芯片缩略图：`24×24`；图片压缩列表缩略图：`32×32`（`IconSizeRow`）；图片缩放侧边栏宽：`192`（`ResizeSidebarWidth`），网格卡片宽 / 缩略图区高：`148` / `124`（`ResizeCardWidth` / `ResizeThumbSize`）；尺寸数值输入框宽度：`80`（`SizeInputWidth`）
- 按钮标准高度：列表/表单小按钮 `26`、常规按钮 `28`、底部主操作按钮 `30`
- 图标按钮尺寸：工具栏紧凑图标按钮 `26×26`（`IconBtnSizeCompact`，内嵌 `14×14` SVG `IconSizeButton`）、行内迷你图标按钮 `22×22`（`IconBtnSizeMini`，内嵌 `13×13` SVG `IconSizeMini`）
- 分离窗口自定义标题栏：最小高度 `40`（`DetachedTitleBarHeight`）、图标按钮 `28×28`（`TitleBarBtnSize`）、按钮内图标 `14×14`（`TitleBarIconSize`）、最小拖拽留白 `48`（`TitleBarDragMinWidth`）
- 工具内置主输入栏：固定高度 `36`（`ToolInputHeight`），用于文件搜索关键词栏、计算器算式栏等工具内嵌单行主输入区

---

## 5. 按钮层级规范

| 层级 | Style Token | 适用场景 | 样式要点 |
| --- | --- | --- | --- |
| **Primary（主操作）** | `ButtonPrimaryCompactStyle` / `ButtonPrimaryActionStyle` | 添加插件、复制主结果 | `Accent` 实心底 + `TextOnAccent` 白字 + 无边框；禁用时切换 `BgSurfaceSubtle` + `TextDisabled` |
| **Secondary（次操作）** | `ButtonSecondaryCompactStyle` / `ButtonSecondaryActionStyle` | 暂停/继续、重新生成、填入当前、重新检查 | `BgSurface` 底 + `TextPrimary` + `1px BorderControl`；悬停 `BgHover` |
| **Danger（移除/破坏性）** | `ButtonDangerCompactStyle` | 插件市场「移除」等撤销操作 | 常态同弱化次按钮（`TextSecondary`），悬停时切换 `BgDangerHover` + `DangerText` + `BorderDangerHover` |
| **Icon（纯图标操作）** | `IconButtonCompactStyle` / `IconButtonMiniStyle` / `IconButtonDangerCompactStyle` | 复制、展开/折叠全部、搜索、切换面板、清空、朗读等高辨识度高频操作 | 无边框透明底 + `TextSecondary` 线框 SVG（`currentColor` 继承主题色，统一 `16×16` viewBox、`1.4` 线宽）；悬停切 `BgHover` + `TextPrimary`（破坏性操作切 `BgDangerHover` + `DangerText`）；按下 `BgPressed`；激活态叠加 `IconButtonCompactActiveStyle`（`BgSelected` + `TextPrimary` + `1px BorderSelected`）；禁用态保持透明底 + `TextDisabled` + `Opacity(0.42)` 以便与可用图标一眼区分。**必须配 `Label` 与 `Tooltip`**；语义容易混淆或属于主操作的动作保留文字按钮 |
| **Disabled（禁用态）** | 内置 `s.Disabled(...)` | 结果无效时禁用「复制」 | 保持 `Opacity(1)`，使用 `BgSurfaceSubtle` 底色 + `TextDisabled` 文字 + `BorderSubtle` 边框，清晰传达不可点击 |

插件市场同一行内的「添加」与「移除」按钮必须保持完全一致的高度（`26pt`）、最小宽度（`60pt`）、字号（`12pt`）与圆角（`6pt`）。

---

## 6. 列表、选中态与交互规范

### 6.1 列表与选中态（强制约束）

使用 `ui.List` 构建任意可选列表时，**必须同时设置**：

```go
list.Select(sel).
    SelectionColor(s.Transparent).
    SelectionTextColor(theme.TextPrimary).
    KeepFocus().
    KeepOffset(true)
list.FocusRing(false)
```

禁止省略 `SelectionColor` / `SelectionTextColor` 导致 `ui.List` 将 `AccentText`（白色）继承给浅灰行，也禁止在列表或列表行外围显示蓝色焦点框。

选中与悬停反馈规则：
- **未选中悬停**：背景切换 `BgHover`，文字保持 `TextPrimary` / `TextSecondary`。
- **选中态（键盘与鼠标一致）**：背景切换 `BgSelected`，左侧显示 `3×18` 圆角 `Accent` 细条（未选中时用透明占位条避免文字抖动），文字显式使用 `TextPrimary` / `TextSecondary` / `TextMuted`。

### 6.2 顶栏、工具内嵌输入栏、页脚与提示条

- **顶栏**：
  - 首页为极简无边框 `20pt` 搜索框（无多余放大镜）。
  - 进入列表型工具（插件市场、剪贴板、URL 编解码、应用启动器）时，显示横向撑满整行（`Grow(1)`）的浅灰分段圆角胶囊：左侧 `BgSurfaceStrong` 承载 `20×20` 彩色图标 + 工具名，中间 `/` + 撑满剩余宽度的 `13pt` 输入框，最右侧 `24×24` 的 `×` 返回按钮。
  - 进入自定义视图工具（`CustomViewFeature`）时，宿主顶栏不再提供输入框，恢复纯标签样式：左侧浅灰圆角标签承载 `20×20` 彩色图标 + 工具名，中间为可拖拽空白区，最右侧为分离窗口图标按钮与 `24×24` 的 `×` 返回按钮；所有输入能力由工具视图自行内聚，确保主面板与分离独立窗口体验一致。
- **工具内嵌主输入栏**：工具视图顶部承担主输入职责的单行输入栏统一复用 `theme.ToolInputWrapStyle` / `theme.ToolInputFocusedStyle` / `theme.ToolInputFieldStyle`：`36pt` 高度（`ToolInputHeight`）、`RadiusMD (8)` 圆角、`BgSurface` 底色、`1px BorderControl` 描边（聚焦态切 `Accent`）、`FontSizeBody (13.5pt)` 正文（数值/算式附加 `tnum`）、内部无边框且关闭默认蓝色焦点外框；有内容时在右侧显示 `IconButtonMiniStyle` 清空按钮，按 `Esc` 优先清空输入，空输入时再冒泡返回首页。
- **页脚**：顶部 `1px BorderDivider`，`BgFooter` 轻底色，左右均使用 `11pt TextMuted`，快捷键以 ` · ` 分隔，低调但清晰。
- **警告提示条**：`BgBannerWarn` 轻暖底色 + `12pt TextPrimary` 说明 + 紧凑 `26pt` 按钮组。

### 6.3 交互反馈与拖拽

- 复制与保存成功等瞬时确认反馈统一使用顶部 Toast 轻提示（见 [6.5 Toast 轻提示规范](#65-toast-轻提示规范)），按钮文字保持固定，禁止通过临时改成「已复制」引起按钮宽度跳动。
- 窗口非交互空白区（背景、顶栏空白、页脚）支持拖拽移动，交互控件不得被直接拖窗拦截。首页及工具页的顶部搜索框允许鼠标主键移动达到 5 DIP 后拖窗；有文字时按起拖方向区分纵向移窗与横向选字。

### 6.4 分离窗口自定义标题栏

- **窗口形态**：独立分离窗口采用 `TitleBarStyle: mygo.TitleBarHidden` + `TitleBarHeight: 40`（`DetachedTitleBarHeight`），隐藏系统标题栏文字区，保留原生窗口控制按钮、四边缩放、圆角阴影与原生全屏能力；底色复用 `BgWindow`，下方以 `1px BorderDivider` 与工具内容分隔。
- **跨平台避让收敛**：标题栏内边距由 `resolveTitleBarLayout(c.TitleBar())` 单点计算。macOS 窗口态左避让原生红绿灯（`bar.Left + SpaceXL`）、右留 `Space2XL`；全屏态控件隐藏时左右对称回落到 `Space2XL`；未来 Windows 等右侧系统三键平台自动按 `bar.Right + SpaceMD` 避让，钉住按钮自然位于系统按钮左侧。
- **元素布局**：从左到右依次为「`20×20` 圆角（`RadiusIconSM`）工具彩色图标 + `FontSizeControl` Semibold 工具名」→「最小 `48pt` 可拖拽空白区（占满中间剩余空间）」→「最右侧 `28×28` 钉住/置顶图标按钮」。
- **置顶按钮状态**：未置顶为透明底 + `TextSecondary` 线框图钉（悬停 `BgHoverStrong` + `TextPrimary`，按下 `BgPressed`）；已置顶切换 `Accent` 实心底 + `TextOnAccent` 实心图钉（悬停 `AccentHover`，按下 `AccentPressed`），并配动态 Tooltip（「置顶窗口」/「取消置顶」）。
- **标题栏交互**：整条标题栏挂载 `DragWindow()`，非交互区支持原生拖窗与系统双击惯例（按 macOS `AppleActionOnDoubleClick` 执行放大/还原或最小化）；`Ctrl+Cmd+F` 切换原生全屏，按钮不触发拖窗。
- **默认位置**：首次分离任意工具在当前屏幕工作区居中打开；同一工具多开时，首个居中，后续以 `(+28, +28)` 避让偏移避免完全重叠。

### 6.5 Toast 轻提示规范

- **定位与层级**：基于 MyGo 原生窗口级顶层覆盖层（`ui.ToastViewportBase` + `Context.AddToast`）挂载在主面板与每个分离独立窗口各自根部；水平居中悬浮于顶栏/标题栏分割线正下方——主面板 `Top(ToastTopOffsetPanel = 64)`，独立窗口 `Top(ToastTopOffsetDetached = 50)`，避免遮挡顶栏输入、红绿灯或置顶按钮。
- **外观令牌**：统一使用 `theme.ToastStyle` / `theme.ToastTextStyle` / `theme.ToastIconStyle`：胶囊圆角 `RadiusToast = 16`、内边距 `Padding(SpaceSM, Space2XL)`、最大宽度 `ToastMaxWidth = 360`、`1px BorderToast` 描边、浅/深色自适应投影 `ShadowToast`（`Y: 4, Blur: 14`）。浅色模式为深墨反色底（`#1F1F23`），深色模式为抬升石墨底（`#34343B`），搭配 `FontSizeSub (12pt)` Medium `TextToast (#F5F5F7)` 与 `14×14` 语义图标（成功 `ToastIconSuccess` / 失败 `ToastIconError`），全场景满足 WCAG 对比度约束。
- **行为与时长**：默认停留 `ToastDuration = 1500ms` 后自动消失；全槽位单例（固定 ID），连续触发时直接替换文案并重置计时，绝不堆叠；整层设置 `IgnoreInput(true)`，不拦截点击、悬停、滚轮或焦点，也不需要用户手动关闭；主面板再次唤出（`PrepareShow`）时立即清理残留提示，窗口关闭时由框架自动取消计时器。
- **轻量动效**：入场 `150ms` `EaseOut`（`Opacity 0 → 1`，`Y -6 → 0`），退场 `100ms` `EaseIn`（`Opacity 1 → 0`，`Y 0 → -6`），配合 `AfterExits` 防止快速连续触发时新旧文字重叠；遵循系统减弱动态效果偏好。
- **使用边界**：仅用于复制成功、保存成功、重新生成等无需停留确认的瞬时反馈；需要用户阅读定位的解析错误、保存失败详情、设置项当前生效说明仍保留在页面内联区域。
