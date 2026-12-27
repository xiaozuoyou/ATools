#!/usr/bin/env python3
"""ATools Logo 源生成脚本。

产出：
  logo/logo-v*.svg     4 个抽象字母 A 方向的 Logo（1024×1024）
  logo/logo-v*.html    透明底渲染页（无头 Chrome 截图用）

工具图标已改为图像模型生成的插画（见 build_icons 说明与 prep_icons），
本脚本只负责 Logo。

用法：python3 build_brand.py
"""
import math
import pathlib

ROOT = pathlib.Path(__file__).resolve().parent

# ---- 品牌色 -------------------------------------------------------------
BLUE = "#2563EB"      # 主色（= theme.Accent）
BLUE_L = "#4F7CFF"    # 亮蓝（深底上的强调色，沿用托盘图标墨色）
NAVY = "#1B2438"      # 深底
NAVY_D = "#121A2B"    # 深底渐变下端
WHITE = "#FFFFFF"

# ---- Logo ---------------------------------------------------------------
def squircle(size: int = 1024, inset: int = 64, n: float = 5.0,
             steps: int = 360) -> str:
    """超椭圆近似 macOS 图标外形。"""
    c = size / 2
    r = size / 2 - inset
    pts = []
    for i in range(steps):
        t = 2 * math.pi * i / steps
        ct, st = math.cos(t), math.sin(t)
        x = c + r * math.copysign(abs(ct) ** (2 / n), ct)
        y = c + r * math.copysign(abs(st) ** (2 / n), st)
        pts.append(f"{x:.1f},{y:.1f}")
    return " ".join(pts)


def logo_v1() -> str:
    """方框 A：延续托盘图标基因（方框 + 尖顶 A + 亮蓝横杠）。"""
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
  <defs>
    <linearGradient id="bg1" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#22304C"/>
      <stop offset="1" stop-color="{NAVY_D}"/>
    </linearGradient>
  </defs>
  <polygon points="{squircle()}" fill="url(#bg1)"/>
  <rect x="248" y="248" width="528" height="528" rx="116" fill="none" stroke="{WHITE}" stroke-width="56"/>
  <path d="M408 590h208" stroke="{BLUE_L}" stroke-width="60" stroke-linecap="round"/>
  <path d="M368 684 512 348 656 684" fill="none" stroke="{WHITE}" stroke-width="60"
        stroke-linecap="round" stroke-linejoin="round"/>
</svg>
"""


def logo_v2() -> str:
    """实心 A：粗壮实心人字 + 亮蓝横杠，最像现代效率工具。"""
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
  <defs>
    <linearGradient id="bg2" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#22304C"/>
      <stop offset="1" stop-color="{NAVY_D}"/>
    </linearGradient>
  </defs>
  <polygon points="{squircle()}" fill="url(#bg2)"/>
  <path d="M512 236 788 790H660L512 440 364 790H236Z" fill="{WHITE}" stroke="{WHITE}"
        stroke-width="28" stroke-linejoin="round"/>
  <rect x="356" y="604" width="312" height="76" rx="38" fill="{BLUE_L}"/>
</svg>
"""


def logo_v3() -> str:
    """双色 A：无边框，左白右蓝的极简字母。"""
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
  <defs>
    <linearGradient id="bg3" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#22304C"/>
      <stop offset="1" stop-color="{NAVY_D}"/>
    </linearGradient>
  </defs>
  <polygon points="{squircle()}" fill="url(#bg3)"/>
  <path d="M432 600h160" stroke="{WHITE}" stroke-width="76" stroke-linecap="round"/>
  <path d="M352 730 512 300" stroke="{WHITE}" stroke-width="84" stroke-linecap="round"/>
  <path d="M512 300 672 730" stroke="{BLUE_L}" stroke-width="84" stroke-linecap="round"/>
</svg>
"""


def logo_v4() -> str:
    """亮蓝底 A：品牌色铺满，白色人字 + 深色横杠。"""
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
  <defs>
    <linearGradient id="bg4" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#3B7BF6"/>
      <stop offset="1" stop-color="#1D4FD6"/>
    </linearGradient>
  </defs>
  <polygon points="{squircle()}" fill="url(#bg4)"/>
  <path d="M512 236 788 790H660L512 440 364 790H236Z" fill="{WHITE}" stroke="{WHITE}"
        stroke-width="28" stroke-linejoin="round"/>
  <rect x="356" y="604" width="312" height="76" rx="38" fill="{NAVY}"/>
</svg>
"""


LOGOS = {
    "logo-v1": ("V1 方框 A", logo_v1()),
    "logo-v2": ("V2 实心 A", logo_v2()),
    "logo-v3": ("V3 双色 A", logo_v3()),
    "logo-v4": ("V4 亮蓝底 A", logo_v4()),
}


# ---- 预览页 -------------------------------------------------------------
def inline_icon(key: str, size: int, color: str = "#FFFFFF") -> str:
    body = (ICONS.get(key) or ALT_ICONS[key])[1]
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" '
            f'stroke="{color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" '
            f'width="{size}" height="{size}">{body}</svg>')


def tile(key: str, box: int, glyph: int, radius: int, bg: str = BLUE,
         color: str = "#FFFFFF") -> str:
    return (f'<div class="tile" style="width:{box}px;height:{box}px;border-radius:{radius}px;'
            f'background:{bg};color:{color}">{inline_icon(key, glyph, color)}</div>')


def write_outputs() -> None:
    out = ROOT / "logo"
    out.mkdir(parents=True, exist_ok=True)
    for key, (_, svg) in LOGOS.items():
        (out / f"{key}.svg").write_text(svg, encoding="utf-8")
        # 透明底渲染页（Chrome 无头截图用）
        (out / f"{key}.html").write_text(
            "<!doctype html><meta charset=utf-8>"
            "<style>html,body{margin:0;padding:0;background:transparent}</style>"
            + svg, encoding="utf-8")
    print("written:", out)


if __name__ == "__main__":
    write_outputs()
