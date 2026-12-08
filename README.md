<div align="center">

# Muro

**A native wall for your photos and videos.**
Pin them anywhere, layer them, turn and resize them like prints on a studio wall, then tidy up in one click.

[Download for macOS](https://github.com/vaakian/muro/releases/latest) · [What's new](CHANGELOG.md) · [简体中文](README.zh-CN.md)

![Muro: a moodboard wall with the library drawer](docs/wall.png)

</div>

Muro is built with [MyGo](https://github.com/egoist/mygo)'s native UI: no web view, a single Go binary, drawn on the GPU, and fast with libraries of thousands of files.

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
- Videos and GIFs play on the wall. Hover over one to play or pause it, or press K (or tap Space with videos selected). Hover over a selected video to hear it.
- **HDR**: HDR videos (iPhone HLG, HDR10, Dolby Vision) and HDR photos (gain-map HEIC and JPEG, PQ/HLG AVIF) show in true HDR on screens with extended dynamic range: in the viewer, and HDR videos on walls too, turned and framed like any item. Past eight HDR videos at once, the others play from a copy macOS tone maps to standard range, so their colors stay true.
- A full-screen viewer with zoom, pan, a filmstrip, video controls and a slideshow with Ken Burns motion.
- Keep as many walls as you like. A command palette (⌘K) reaches every action.

**Made to fit in**

![Settings](docs/settings.png)

- **Settings** (⌘,): language, appearance, names, the frame of new items, snapping, the dot grid, slideshow timing, library folders and the thumbnail cache.
- **English and 简体中文**: Muro follows the system language, falls back to English, and switches live.
- **Light, dark or the system's** appearance.
- **Liquid Glass**: the wall's bars, popovers, the Settings sheet and the viewer's controls are glass that the wall, the photo or the video shows through.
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

You need macOS with Go 1.27 or later and Swift 6 (the Xcode Command Line Tools). MyGo needs no cgo, and its CLI is pinned in `go.mod` as a tool. HDR playback and system posters come from a small Swift module, `modules/av`: build it once before `go run`. Without it Muro still runs, in standard range only.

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
