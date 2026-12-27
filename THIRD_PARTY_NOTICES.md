# Third-Party Notices

ATools bundles the following precompiled third-party command-line tools and shared libraries for macOS (`arm64`) under `internal/feature/imgcompress/tools/darwin-arm64/` to perform visually-lossless image compression without cgo:

## pngquant
- **Version**: 3.0.3 (Homebrew `pngquant--3.0.3.arm64_tahoe.bottle.1`)
- **Homepage**: https://pngquant.org/
- **License**: GPL-3.0-or-later (with HPND / BSD-2-Clause components)
- **Bundled file**: `pngquant`

## Mozilla mozjpeg (`cjpeg` & `libjpeg.62.dylib`)
- **Version**: 4.1.5 (Homebrew `mozjpeg--4.1.5.arm64_tahoe.bottle`)
- **Homepage**: https://github.com/mozilla/mozjpeg
- **License**: BSD-3-Clause / IJG / zlib
- **Bundled files**: `cjpeg`, `libjpeg.62.dylib`

## libpng
- **Version**: 1.6.x (Homebrew `libpng` runtime library required by `pngquant` and `cjpeg`)
- **Homepage**: http://www.libpng.org/pub/png/libpng.html
- **License**: libpng License (PNG Reference Library License)
- **Bundled file**: `libpng16.16.dylib`

## Little CMS (`little-cms2`)
- **Version**: 2.x (Homebrew `little-cms2` runtime library required by `pngquant`)
- **Homepage**: https://www.littlecms.com/
- **License**: MIT License
- **Bundled file**: `liblcms2.2.dylib`

## imaging (Go library for image resizing)
- **Version**: v1.6.2
- **Homepage**: https://github.com/disintegration/imaging
- **License**: MIT License (Copyright (c) 2012 Grigory Dryapak)

## nativewebp
- **Version**: v1.3.0
- **Homepage**: https://github.com/HugoSmits86/nativewebp
- **License**: MIT License (Copyright (c) 2024 Hugo Smits)

## gozxing (Go library for QR code encoding and decoding)
- **Version**: v0.1.1
- **Homepage**: https://github.com/makiuchi-d/gozxing
- **License**: MIT License (Copyright (c) 2018 Daisuke MAKIUCHI)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
