# ATools 品牌与图标资源

Logo、App 图标与 22 个工具图标的源文件与处理工具。

## 目录

| 路径 | 内容 |
| :--- | :--- |
| `build_brand.py` | Logo 源（`logo/logo-v1…v4.svg`，已选 V3 双色 A） |
| `logo/` | Logo SVG 与 `logo-v3-1024.png`（App 图标源） |
| `prep_icons/` | 图标归一化工具：按透明内容裁切 → 居中 → 缩放 |
| `icons-png/` | 22 个图标的 256×256 透明底 PNG（最终产物，复制到 `internal/icons/`） |
| `render/` | 真实 UI 离屏渲染截图（首页 / 插件市场 / 搜索结果，浅色与深色） |
| `tray-32.png` | 菜单栏图标（模板图标，32×32） |

## 图标怎么来的

工具图标是**图像模型生成的 3D 拟物插画**，不是矢量线性 icon：

1. 用图像模型逐个生成 1024×1024 透明底 PNG（每个工具一个自己的主体与配色；
   主体必须对应工具的真实用途，例如「插件市场」用购物袋而不是礼盒、
   「URL 编解码」用链条链接而不是百分号——百分号会让用户误以为是别的东西）；
2. 用 `prep_icons` 归一化后复制进 `internal/icons/`。

原始生成图（1536×1536，约 24MB）没有放进仓库，需要时重新生成即可。

## 重新处理图标

```bash
# 1. 把生成好的透明底 PNG 放进任意目录（文件名即图标名）
#    clipboard timestamp urlencode random imgcompress translate settings market
#    folder file web mail swatch json base64 calc
#    calculator launcher imgconvert removebg crop imgresize
# 2. 归一化（默认 256×256，内容长边占 86%）
go run ./design/brand/prep_icons <源目录> design/brand/icons-png 256 0.86
# 3. 复制进内嵌目录
cp design/brand/icons-png/*.png internal/icons/
```

`prep_icons` 会跳过没有透明通道的图片并报错——图标必须是透明背景、无底板。

## 约定

- 图标 256×256、透明底、**无底板**（`internal/appview` 按 `iconMaxPx = 256` 解码，无需更大）。
- 主体颜色要在浅色 `#FFFFFF` 与深色 `#18181B` 背景上都看得清，避免大面积纯白/纯黑主体。
- 图标内不要出现文字（20~42px 下必然糊掉）。
- 质感统一用**哑光 3D**，不要玻璃/水晶质感；生成提示词只写「主体 + 配色 + 哑光 3D 风格 + 透明背景生成」。
- 主体语义要一眼可懂，宁可用通用符号（链条链接、购物袋）也不要自造符号。
- App 图标：`resources/icon.png`（1024×1024），由 `logo/logo-v3.svg` 渲染；菜单栏图标由 `internal/trayicon` 按同一套 Logo 几何生成（模板图标，32×32，右腿半调呼应 Logo 蓝腿）。
