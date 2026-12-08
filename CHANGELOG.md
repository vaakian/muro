# Changelog

## Unreleased

- Liquid Glass: the wall's floating bars, the Arrange and Options popovers, the Settings sheet, and the viewer's buttons, arrows and video controls are glass that the wall, the photo or the video shows through, frosted and bent along their edges. So are the play button and the Locked badge of items on a wall.
- Fixed: photos between 1024 and 2048 pixels long (and between 480 and 960) no longer show green stripes and a green band on walls and in the library. Their thumbnails are made anew.

## v1.0.2

A new icon, and a README in Chinese.

- New app icon: the masonry mark from the sidebar, on an indigo tile.
- The Chinese introduction is now a full README of its own (README.zh-CN.md).

## v1.0.1

HDR videos stay in their frames.

- Fixed: an HDR video on a wall, turned in a circle or rounded frame, no longer shows outside its frame over another HDR video under it.

## v1.0.0

True HDR on walls, on MyGo 1.0.

- **True HDR on walls**: HDR videos on walls play in the system's player, as bright as an EDR screen allows, turned, flipped and framed like any item (rounded, circle and polaroid frames clip the video too), at any zoom, and they select, drag, resize and rotate like any item. Up to eight play in HDR at once; others play the tone mapped copy.
- Built on MyGo 1.0 (1.0.0-beta.4): the interface is retained and updates only what changes, instead of rebuilding the window every frame.
- Fixed: in the viewer, clicking an HDR video plays and pauses it, and double-clicking an HDR photo zooms in, as for any other.
- Fixed: the info panel's buttons wrap instead of running past its edge.

## v0.3.0

Play and pause, and HDR.

- **Play and pause videos on walls**: hover over a video or GIF for a play/pause button, press K, or tap Space with videos selected (K with nothing selected toggles every video on the wall). The selection bar and the context menu have Play/Pause too, and each item remembers its state. Settings → Walls chooses whether walls play videos by default.
- **HDR in the viewer**: HDR videos (iPhone HLG, HDR10/PQ, Dolby Vision) play with the system's player and HDR photos (gain-map HEIC/JPEG, PQ/HLG AVIF) show with the system's image view, both as bright as an EDR screen allows, marked with an HDR badge.
- **HDR on walls**: native UI draws in standard range, where HDR looked dim and flat. Walls now play a copy that macOS tone maps to standard range, made once in the background and cached.
- Video posters come from AVFoundation, tone mapped and without FFmpeg; FFmpeg remains the fallback.
- A Swift native module (`modules/av`) does the above through AVFoundation, AVKit and ImageIO.
- Fixed: pressing Space on the wall no longer clears the selection.

## v0.2.0

The wall becomes a free canvas.

- **Free placement**: move, resize from any corner, rotate with a knob (Shift snaps to 15°), flip, and layer any photo or video on an infinite wall.
- **Frames**: plain, rounded, polaroid, circle and floating.
- **Names**: off, on hover or always, borderless over the picture or in a polaroid's strip (⌥⌘N).
- **Selection**: click, Shift/⌘-click and marquee; snapping guides to other items' edges and centers (hold ⌘ to move freely).
- **Editing**: unlimited undo/redo, duplicate, copy/paste between walls, lock, nudge with the arrow keys.
- **Arrange panel**: grid, masonry, rows, line, column, circle, fan, pile and scatter layouts; spread apart, straighten, tilt, same size, smaller/larger; align and distribute. Order by placement, name, date, kind, size, color or at random.
- **Library drawer**: browse, search and sort the library beside the wall; drag or double-click to add, with ✓ on what's already placed.
- Smooth camera: pinch, ⌘-scroll, Space-drag, middle-button pan, and gliding zoom to fit.
- **Zero-lag dragging**: a dragged item stays exactly under the pointer, every frame; handles stay held on fast moves, and items drop exactly where you let go.
- **English and Simplified Chinese**: Muro follows the system language and falls back to English. Switch it live in Settings or View → Language.
- **Settings** (⌘,): language, appearance (system, light or dark), names, the frame of new items, snapping, the dot grid, wall videos, slideshow timing, library folders, the thumbnail cache and FFmpeg status, and About.
- **Foldable sidebar** (⌘\\): folds to a rail of wall covers and library icons, and back.
- Circle frames cast round shadows.

## v0.1.0

- First version: a native media library with masonry, justified, grid, mosaic and live-wall layouts, a full-screen viewer with video playback and slideshows, favorites, folders and walls.
