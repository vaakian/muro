# AGENTS.md

Guidance for coding agents working on Muro, a macOS media wall built with MyGo's **native** UI (`github.com/egoist/mygo/ui`). Never add a web view or a frontend: native UI is a hard requirement.

## Commands

```sh
go build ./...                      # compile
go test ./...                       # unit + headless UI tests (ui.Tester)
go vet ./... && go tool mygo vet .  # vet, plus MyGo's native-UI lifetime checks
gofmt -l .                          # must print nothing (CI fails otherwise)
go run . /path/to/folder            # run the app, adding a folder
go tool mygo build -platform darwin/universal   # build/darwin-universal/Muro.app + .dmg
go tool mygo generate               # regenerate locales/catalog_gen.go after editing locales/*.json
go tool mygo i18n check             # validate the catalogs
go tool mygo native check modules/av                  # generate, build and vet the Swift module
go tool mygo native build -target host ./modules/av   # build it for go run / go build -tags e2e
```

The MyGo CLI is pinned as a Go tool in `go.mod`. Read the pinned source before using an API: `go list -m -f '{{.Dir}}' github.com/egoist/mygo`, then `ui/api_gen.go` (documented element API) and `ui/doc.go`. The repo ships MyGo agent skills in `.agents/skills/` (`mygo-maintenance`); follow them.

## Architecture

The UI is immediate mode: `app.view(c)` rebuilds the whole window every frame from app state. State lives on `*app` (`app.go`) and `*canvas` (`canvas.go`), never in elements.

- **Store** (`model.go`): `Store` holds roots, walls (`Board`), favorites and `Settings`. It is saved as JSON to the user data dir with a debounced `store.save()`. Call `save()` after every persistent change, on the main thread.
- **Library** (`library.go`, `probe.go`): folder scans run on goroutines. Results come back to the main thread through `win.Update`. The index is cached in the cache dir.
- **Thumbnails** (`thumbs.go`): `Pictures.get(m, size)` returns a bitmap or nil and queues work. Workers decode off-thread and `deliver()` batches results through `win.Update`. Entries are main-thread only.
- **Wall** (`canvas.go`): a `Board` has `[]Placement`. Each placement has `UID`, `MediaID`, `X/Y/W` in canvas units, `Z`, `Rot` in degrees about the center, `Flip`, `Frame` and `Locked`. Height comes from `Placement.shape`: the media's aspect ratio plus the frame. A `camera` maps canvas ↔ screen (`p*zoom + t`). Items render in a world box scaled by the camera, sorted by `Z`. Selection outlines and handles render in an overlay above all items.
- **Arrange** (`arrange.go`): pure functions over `[]box`. `arrange(tool, boxes, gap, seed)` returns new boxes and keeps the group's center. Keep these pure and add tests for new tools.
- **Drawer** (`drawer.go`): a virtualized masonry of `a.items` (library source + query + sort, see `refreshItems`). It drags `*dragMedia` onto the canvas, where `ui.Drop[*dragMedia]` places them.
- **Viewer** (`viewer.go`): full-screen overlay over a `[]*Media` list.
- **Settings and rail** (`settings.go`): the Settings sheet (`a.prefs`, `a.prefsTab`; ⌘,) and the sidebar folded to a rail (`Settings.Sidebar` false). Language changes go through `a.chooseLocale`, which calls `mygo.App.SetLocale` (nil in tests).
- **Native module** (`modules/av`, `hdr.go`): Swift (AVFoundation, AVKit, ImageIO) behind Go interfaces. `av.go` is the contract; `av_native.go` and `Av.mygo.swift` are generated (commit them, never edit). `avTools` is nil when the library isn't built, as in tests and CI's `go test`: every caller falls back (FFmpeg posters, standard-range playback). The viewer plays through `vplayer`: `uiPlayer` (native UI's) or `hdrPlayer` (the system's AVPlayerLayer view, for `Media.HDR`); HDR photos show in `av.Photo`. Walls play a tone mapped copy of HDR videos (`Pictures.toneMap`, `sdrPath`). Universal builds of Swift need Xcode, not just the Command Line Tools; build `-platform darwin/arm64` locally.
- **Playback** (`canvas.go`): `Placement.Play` is `PlayDefault` (follow `Settings.WallVideos`), `PlayOn` or `PlayOff`; `a.plays(p)` decides. Wall players are pooled per placement (`"w:"+UID`), so the same media can play and pause apart.
- **HDR detection** (`probe.go`): the `colr` box of the video sample entry (transfer 16 PQ, 18 HLG) or Dolby Vision boxes; 10-bit HEVC/AV1 without `colr` asks AVFoundation, else ffprobe. Bump `probeVersion` when probing learns more, so indexed files are probed again.
- **Strings** (`locales/`): every user-visible string is a message in `locales/en.json` (the source) and `locales/zh-Hans.json`, in ICU MessageFormat (`{count, plural, one {# item} other {# items}}`; English needs a `one` case). Call the generated functions, imported as `msg "github.com/vaakian/muro/locales"`: `msg.WallItems(n)`. Never concatenate or `Sprintf` sentences; add a message with placeholders. Names of enums come from `name()` methods (`Frame`, `NameMode`, `Sort`, `Order`, `Appearance`), and lists that loop over them (`frames`, `nameModes`, ...) keep menus in order. Tooltips with keys use `tip(label, keys)`. Dates go through `i18n.FormatDate`.

## Rules that bit us

- **Holding a press**: use `holding(e)` (`PressedButton`), not `Pressed()`, for drags, handles and the marquee. `Pressed()` turns false as soon as a fast pointer leaves the element, which dropped the resize and rotate handles mid-gesture.
- **Fast clicks**: a press and release can land in one frame, so `Pressed()` is never seen. Selection also reacts to `Clicked()`; `canvas.lastPress` stops it from applying twice.
- **No motion after direct manipulation**: items and overlays animate position and size only while `cv.animating()`. Call `a.animate()` before discrete edits (arrange, undo/redo, menu edits). Never animate after a pointer drag, and don't lift, scale or raise items while dragging: it makes them jitter on release.
- **Transitions**: an `ElementTransition` that names none of `Position`, `Size`, `Colors` and `Shadows` animates all of them. A transition meant for an enter/exit motion or a color fade must name `Colors: true`, or the element trails the pointer during drags.
- **Space and focus**: a focused element is pressed by Space as it goes up. Controls on the wall that Space shouldn't press (the play button) are plain boxes with `Clicked`, not buttons, and the stage ignores the "click" Space gives it (`spaceClick`).
- **Native views**: `ui.NativeView` shows an NSView under native UI; automation screenshots draw a placeholder there. Check native views with `screencapture -l <window id>`.
- **Undo**: call `a.checkpoint(b)` once before every change to `b.Items`. Direct-manipulation ops checkpoint when they start.
- **Focus**: the canvas stage is focusable, and a focused element takes Return. Check keys with both `c.Shortcut` and `stage.Shortcut` where that matters (see `canvasKeys`). Wall keys are ignored while `c.FocusTakesText()`.
- **Keys and identity**: give stateful elements stable keys (`c.Key(...)`). Items are keyed by `Placement.UID`, not `MediaID`, because the same media can appear twice.
- **Threads**: touch app state only on the main thread. Background work hands results back with `a.win.Update(func(){...})`.
- **Video**: a `ui.VideoPlayer` only starts once a `ui.Video` element shows it. Build the `ui.Video` whenever the player is non-nil, with the poster under it. `players.go` pools players and closes unused ones.

## Testing and verification

- Add or extend tests in `main_test.go`. Tests build an app with `newTestApp(t)` (four generated JPEGs) and drive the real view with `ui.NewTester(a.view, w, h)`. Use `Press/Move/Release`, `Key` and `Frame`. Tests see English (the source language) unless they use `msg.In(tag)`. Compute item screen positions from the camera (`a.cams[b.ID]`, `a.cv.stageBounds`): `Find(label)` may hit the drawer tile of the same name.
- For visual checks, build with `-tags e2e` (links `plugins/automation`), run with `MYGO_AUTOMATION=/tmp/app.sock`, and drive it with the `mygo-automation` CLI (`open`, `snapshot -i`, `press`, `click x y`, `pointer down/move/up`, `key`, `screenshot`). Use a throwaway `HOME=/tmp/...` so you don't touch the user's library. Never put personal media in screenshots committed to the repo. README screenshots are whole windows with their rounded corners and shadow on a transparent background: `screencapture -l <CGWindowID> -x out.png` (find the ID with `CGWindowListCopyWindowInfo` by owner name), then `sips -Z 1600`.

## Conventions

- Comments and identifiers follow the existing style: short doc comments in plain English saying what something is.
- Keep `README.md` (features, keyboard table) and `CHANGELOG.md` in sync with user-visible changes.
- Commits: imperative subject, a body explaining why. CI (`.github/workflows/ci.yml`) runs gofmt, vet, `mygo vet`, tests and a build on macOS.
- Releases: bump `version` in `mygo.json`, add a `## vX.Y.Z` section to `CHANGELOG.md`, then push a tag `vX.Y.Z`. `.github/workflows/release.yml` builds the universal `.dmg` and zip and publishes the GitHub release with that changelog section.
