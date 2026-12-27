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
