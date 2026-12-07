<div align="center">

# Muro

**A native wall for your photos and videos.**
Pin them anywhere, layer them, turn and resize them like prints on a studio wall, then tidy up in one click.

[Download for macOS](https://github.com/vaakian/muro/releases/latest) · [What's new](CHANGELOG.md) · [中文](#中文简介)

![Muro: a moodboard wall with the library drawer](docs/wall.png)

</div>

Muro is built with [MyGo](https://github.com/egoist/mygo)'s native UI: no web view, one Go binary, GPU-drawn, and fast on libraries of thousands of files.

## Features

**A free canvas**
- Put photos, videos and GIFs anywhere on an infinite wall: drag them from the library drawer, double-click them, or drop files from Finder.
- Move, resize from any corner (proportions kept, the opposite corner fixed), rotate with the knob (Shift snaps to 15°), and flip.
- Layer them: bring to front, send to back, or one step at a time.
- Frames: plain, rounded, polaroid, circle, or floating with a deep shadow.
- Names: off, on hover, or always, shown borderless over the picture or in a polaroid's strip.
- Lock items in place, duplicate them, copy and paste them, even between walls.
- Select with a click, Shift/⌘-click or a marquee. Snapping guides align items to each other's edges and centers.
- Unlimited undo and redo for every change.
- Pan with two fingers, Space-drag or the middle button. Zoom by pinching or with ⌘-scroll.

**Arrange in one click**

![The Arrange panel](docs/arrange.png)

- **Layouts**: grid, masonry, rows, line, column, circle, fan, pile, scatter.
- **Tidy**: spread overlapping items apart, straighten, tilt, same width or height, smaller or larger.
- **Align and distribute** the items you've selected.
- **Order by**: as placed, name, date, kind, size, **color**, or at random.

Tools apply to the selection, or to the whole wall when nothing is selected.

**Library and viewing**
- Add folders: Muro scans them in the background, keeps an index, and caches thumbnails on disk. It reads JPEG, PNG, WebP, HEIC, GIF, MP4, MOV, MKV and more.
- The library drawer browses All Media, Photos, Videos, Favorites or a single folder, with search and sorting. A ✓ marks what's already on the wall.
- Videos and GIFs play on the wall. Hover over one to play or pause it, or press K (Space with videos selected); hover over a selected video to hear it.
- **HDR**: HDR videos (iPhone HLG, HDR10, Dolby Vision) and HDR photos (gain-map HEIC and JPEG, PQ/HLG AVIF) show in true HDR on screens with extended dynamic range: in the viewer, and HDR videos on walls too, turned and framed like any item. Past eight HDR videos at once, the others play from a copy macOS tone maps to standard range, so their colors stay true.
- A full-screen viewer with zoom, pan, a filmstrip, video controls and a slideshow with Ken Burns motion.
- Keep as many walls as you like. A command palette (⌘K) reaches every action.

**Made to fit in**

![Settings](docs/settings.png)

- **Settings** (⌘,): language, appearance, names, the frame of new items, snapping, the dot grid, slideshow timing, library folders and the thumbnail cache.
- **English and 简体中文**: Muro follows the system language, falls back to English, and switches live.
- **Light, dark or the system's** appearance.
- The **sidebar folds** to a slim rail of wall covers and library icons (⌘\\).

## Install

Download the latest `.dmg` from [Releases](https://github.com/vaakian/muro/releases/latest), open it, and drag **Muro** to Applications.

The app is ad-hoc signed and not notarized, so on first launch macOS may refuse to open it. Right-click Muro → **Open**, or run:

```sh
xattr -dr com.apple.quarantine /Applications/Muro.app
```

Muro works without extra tools. If [FFmpeg](https://ffmpeg.org) is installed (`brew install ffmpeg`), it is used for video posters and for videos that macOS can't preview.

## Keyboard

| Action | Keys |
| --- | --- |
| Command palette | ⌘K |
| Add folder · New wall | ⌘O · ⌘N |
| Settings | ⌘, |
| Library drawer · Fold sidebar | ⇧⌘L · ⌘\ |
| Undo · Redo | ⌘Z · ⇧⌘Z |
| Select all · Deselect | ⌘A · Esc |
| Duplicate · Copy · Cut · Paste | ⌘D · ⌘C · ⌘X · ⌘V |
| Remove from wall | ⌫ |
| Bring forward · Send backward | ] · [ |
| Bring to front · Send to back | ⌘] · ⌘[ |
| Rotate 15° · Flip | R / ⇧R · H |
| Frame (plain … floating) | ⌥1 – ⌥5 |
| Lock / unlock | ⌘L |
| Names: off / hover / always | ⌥⌘N |
| Nudge | Arrows (Shift: ×10) |
| Zoom in · out · 100% | = · − · ⌘0 |
| Fit all · Fit selection | ⇧1 · ⇧2 |
| Pan | Space-drag, two fingers |
| Move without snapping | Hold ⌘ while dragging |
| Open in viewer · Present | Return · P |
| Play / pause videos | K · tap Space (selected) |

## Build from source

You need Go 1.27 or later and Swift 6 (the Xcode Command Line Tools) on macOS. MyGo needs no cgo; its CLI is pinned in `go.mod` as a tool. HDR and system posters come from a small Swift native module, `modules/av`: build it once for `go run`, or Muro runs without it, in standard range.

```sh
git clone https://github.com/vaakian/muro && cd muro
go tool mygo native build -target host ./modules/av   # the Swift module, for go run
go run . ~/Pictures                 # run, adding a folder to the library
go test ./...                       # tests
go tool mygo build -platform darwin/universal   # Muro.app and a .dmg in build/ (universal needs Xcode)
```

## How it's made

| File | What it does |
| --- | --- |
| `main.go` | App, window and menus |
| `model.go` | Media, walls, placements, settings, and the JSON store |
| `library.go`, `probe.go` | Folder scanning, the index, and image/video probing (MP4 boxes, EXIF) |
| `thumbs.go` | Thumbnail pipeline: disk cache, decode workers, HEIC and video posters |
| `canvas.go` | The wall: camera, selection, drag, snapping, resize, rotate, layers, history |
| `canvasui.go` | Floating selection bar, bottom toolbar, Arrange panel |
| `arrange.go` | Pure layout and tidy algorithms behind Arrange |
| `drawer.go` | The library drawer |
| `settings.go` | The Settings sheet and the folded sidebar rail |
| `locales/` | English and Chinese catalogs; `catalog_gen.go` is generated by `go tool mygo generate` |
| `viewer.go` | Full-screen viewer and slideshow |
| `hdr.go`, `players.go` | HDR: the system's player and photo views in the viewer and on walls, tone mapped copies past the limit; the pool of wall players |
| `modules/av/` | Swift native module: AVFoundation/AVKit/ImageIO for HDR playback, HDR photos, tone mapping and posters |
| `view.go`, `app.go` | Window layout, sidebar, commands, actions |

Releases are built by GitHub Actions: pushing a tag `vX.Y.Z` tests, builds a universal `.dmg` and zipped `.app`, and publishes them with the notes from [CHANGELOG.md](CHANGELOG.md).

## 中文简介

![中文界面，浅色外观，折叠的边栏](docs/zh.png)

Muro 是一款用 [MyGo](https://github.com/egoist/mygo) 原生 UI 编写的 macOS 媒体墙应用。图片、视频、GIF 可以在无限画布上自由摆放、叠放、旋转和缩放，可以加相框（拍立得、圆形、悬浮阴影等），名称支持隐藏、悬停显示或始终显示，所有操作都能撤销和重做。

底部的「整理」提供一键排版（网格、瀑布流、环形、扇形、堆叠、散落等）和整理工具（推开重叠、摆正、对齐、等距分布），可以按名称、日期、大小或颜色排序。右侧抽屉浏览资料库，拖进来或双击就能上墙。界面支持简体中文和英文，默认跟随系统语言，可在「设置」（⌘,）或「显示 → 语言」中随时切换；外观可选跟随系统、浅色或深色，左侧边栏可折叠成图标栏（⌘\\）。墙上的视频和 GIF 悬停即可播放/暂停，也可以按 K 或在选中视频时轻点空格。支持 HDR：查看器中 HDR 视频（iPhone HLG、HDR10、杜比视界）和 HDR 照片（带增益图的 HEIC/JPEG）会在支持 EDR 的屏幕上以真正的高动态范围显示；墙上的 HDR 视频同样以真正的 HDR 播放，可以像其他内容一样旋转和加相框；同时超过八个时，其余的播放经 macOS 色调映射的标准动态范围副本，色彩准确不发灰。从 [Releases](https://github.com/vaakian/muro/releases/latest) 下载 `.dmg` 安装即可。
