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

MyGo 1.0's UI is retained: `app.view()` runs once and builds the window; bindings (functions given to styles, texts, `ui.Show`, `ui.For`, `ui.Watch`) run again as the signals they read change. State lives in plain fields on `*app` (`app.go`) and `*canvas` (`canvas.go`), as the store saves it, never in elements. `react.go` ties the two:

- `a.rev` counts changes of that state. Bindings read it through `a.r()`, or the wrappers `a.str`, `a.is`, `a.num`, `a.col`, `a.dyn` (styles), `a.show` (`ui.Show`), `rebuild` (`ui.DynamicOn`, for parts whose shape changes) and `list` (`ui.For`, keyed rows).
- Handlers call `a.dirty()` after changing state, or are wrapped: `a.do(fn)`, `act(a, fn)`, `act2`, `actOK`. Goroutines hand results back with `a.post(fn)`, which runs fn on the main thread and dirties. `a.onMain` posts without dirtying.
- `dirty()` also starts a new generation for `Pictures` and `playerPool`: what no binding asks for again (`get`) is evicted or closed, after a short delay (`sweepSoon`). Ask for players with `get` in bindings and look with `peek`/`has` elsewhere.
- A `Size()`/`TitleBar()` reader is a new signal per call: take it once, outside the binding.
- Viewer-local signals (`viewer.progress`, `clock`, `volume`) change many times a second without dirtying the whole app.

- **Store** (`model.go`): `Store` holds roots, walls (`Board`), favorites and `Settings`. It is saved as JSON to the user data dir with a debounced `store.save()`. Call `save()` after every persistent change, on the main thread.
- **Library** (`library.go`, `probe.go`): folder scans run on goroutines. Results come back to the main thread through `a.post`. The index is cached in the cache dir.
- **Thumbnails** (`thumbs.go`): `Pictures.get(m, size)` returns a bitmap or nil and queues work. Workers decode off-thread and `deliver()` batches results through `post` (`a.post`). Entries are main-thread only.
- **Wall** (`canvas.go`): a `Board` has `[]Placement`. Each placement has `UID`, `MediaID`, `X/Y/W` in canvas units, `Z`, `Rot` in degrees about the center, `Flip`, `Frame` and `Locked`. Height comes from `Placement.shape`: the media's aspect ratio plus the frame. A `camera` maps canvas ↔ screen (`p*zoom + t`). Items render sorted by `Z`, each laid out at its canvas size, centered where it shows and posed with `Scale(zoom)` and `Rotate` (not inside a scaled world box: MyGo places a `NativeView` by its box before poses). Selection outlines and handles render in a world box scaled by the camera, above all items; guides, the marquee and the multi-selection box are drawn by an overlay `Draw`. The camera glides per frame through `cv.glider` (`ui.OnFrame`).
- **Arrange** (`arrange.go`): pure functions over `[]box`. `arrange(tool, boxes, gap, seed)` returns new boxes and keeps the group's center. Keep these pure and add tests for new tools.
- **Drawer** (`drawer.go`): a virtualized masonry of `a.items` (library source + query + sort, see `refreshItems`). Only the tiles in view are made (`ScrollState`). It drags `*dragMedia` (`DragFrom`) onto the canvas, where `OnDrop[*dragMedia]` places them.
- **Viewer** (`viewer.go`): full-screen `ui.Overlay` over a `[]*Media` list, made anew per opening (`rebuild` on `a.viewer`). `viewer.go_` opens the player of the item synchronously (`ensurePlayer`); its keys are `ui.Shortcut`s that last as long as it shows.
- **Glass** (`glass.go`): Liquid Glass from MyGo's `plugins/glass`, whose shader samples what the window painted under an element (`Element.Material`). Not `NativeGlass` or `Glass{Native: true}`: the system's `NSGlassEffectView` lies under the window's surface and sees none of the wall. `barGlass` for the wall's bars, `panelGlass` (tinted to the background) for popovers (`glassPanel`) and the Settings sheet, `mediaGlass`/`mediaButtonGlass` (clear, tinted dark, white on it) over photos and video. Text and icons on glass take `pal.text`, not `pal.muted`, which does not read over bright photos (`barButton`). The shader sees nothing of a `NativeView` (HDR on walls and in the viewer).
- **Settings and rail** (`settings.go`): the Settings sheet (`a.prefs`, `a.prefsTab`; ⌘,) and the sidebar folded to a rail (`Settings.Sidebar` false). Language changes go through `a.chooseLocale`, which calls `mygo.App.SetLocale` (nil in tests).
- **Native module** (`modules/av`, `hdr.go`): Swift (AVFoundation, AVKit, ImageIO) behind Go interfaces. `av.go` is the contract; `av_native.go` and `Av.mygo.swift` are generated (commit them, never edit). `avTools` is nil when the library isn't built, as in tests and CI's `go test`: every caller falls back (FFmpeg posters, standard-range playback). The viewer plays through `vplayer`: `uiPlayer` (native UI's) or `hdrPlayer` (the system's AVPlayerLayer view, for `Media.HDR`); HDR photos show in `av.Photo`. On walls, HDR videos play in the system's player too (`wallHDR`, up to `maxWallHDR`, keyed `"w:"+UID`): an `av.Player` view per item, muted and looping, told only what changed (`setPlaying`, `setMuted`, `setTurn`). The view covers the item's picture and turns the video inside to match it (`PlayerView.place`, which undoes the uneven scale of MyGo's pane). It is a child of the item, outside the picture's clip, laid out at the size it shows and scaled back by the zoom (`itemHDR`), so that its box before poses is where it shows even for huge items far out. Its poster is a child of the `NativeView` until a frame shows. Past the limit, or without the module, walls play a tone mapped copy (`Pictures.toneMap`, `sdrPath`). Universal builds of Swift need Xcode, not just the Command Line Tools; build `-platform darwin/arm64` locally.
- **Playback** (`canvas.go`): `Placement.Play` is `PlayDefault` (follow `Settings.WallVideos`), `PlayOn` or `PlayOff`; `a.plays(p)` decides. Wall players are pooled per placement (`"w:"+UID`), so the same media can play and pause apart.
- **HDR detection** (`probe.go`): the `colr` box of the video sample entry (transfer 16 PQ, 18 HLG) or Dolby Vision boxes; 10-bit HEVC/AV1 without `colr` asks AVFoundation, else ffprobe. Bump `probeVersion` when probing learns more, so indexed files are probed again.
- **Strings** (`locales/`): every user-visible string is a message in `locales/en.json` (the source) and `locales/zh-Hans.json`, in ICU MessageFormat (`{count, plural, one {# item} other {# items}}`; English needs a `one` case). Call the generated functions, imported as `msg "github.com/vaakian/muro/locales"`: `msg.WallItems(n)`. Never concatenate or `Sprintf` sentences; add a message with placeholders. Names of enums come from `name()` methods (`Frame`, `NameMode`, `Sort`, `Order`, `Appearance`), and lists that loop over them (`frames`, `nameModes`, ...) keep menus in order. Tooltips with keys use `tip(label, keys)`. Dates go through `i18n.FormatDate`.

## Rules that bit us

- **Pointer gestures**: drags, handles and the marquee use `OnPointer`: a press captures the pointer, so moves keep coming however fast it leaves the element. Positions come from `ev.Window` through the camera (`a.worldAt`), not the element's box, which moves as it is dragged.
- **No motion after direct manipulation**: items animate position, size and pose only while `cv.animating()` and the camera stays where it was (`cv.animCam`). Call `a.animate()` before discrete edits (arrange, undo/redo, menu edits); starting a drag, resize or rotate clears it. Never animate after a pointer drag, and don't lift, scale or raise items while dragging: it makes them jitter on release. Enter/exit motions of items fade only: a `Scale` there fights the zoom pose.
- **Transitions**: a `ui.Transition` that names none of its properties animates all of them. One meant for an enter/exit motion or a color fade must name what it animates (`Colors: true`, `Opacity: true`), or the element trails the pointer during drags. Attributes inside `s.Enter`/`s.Exit` must be constants (`mygo vet` says so); wrap the whole `s.Exit(...)` in `a.dyn` to vary it.
- **Space and focus**: a focused element is pressed by Space as it goes up. Controls on the wall that Space shouldn't press (the play button) are plain boxes with `OnClick`, not buttons. A tap of Space on the wall is a `ui.Watch` on `c.KeyDown(ui.KeySpace)`.
- **Native views**: `ui.NativeView` shows an NSView under native UI; automation screenshots draw a placeholder there. Check native views with `screencapture -l <window id>`. MyGo 1.0.0-beta.4 does not place a native view whose element is not painted (opacity 0), nor one whose box before poses is outside its clip; a modal dialog's scrim does not dim it, so wall HDR items show their poster while `a.modal()`. AppKit gives the pointer to a native view wherever nothing that takes the pointer paints over it, and MyGo's clip views swallow it: put a `pointerCover()` inside every `NativeView`, so clicks, drags and scrolls stay the window's and reach the elements under it.
- **Undo**: call `a.checkpoint(b)` once before every change to `b.Items`. Direct-manipulation ops checkpoint when they start.
- **Keys**: wall keys are `ui.Shortcut`s inside `ui.Show(viewer == nil)` (`canvasKeys`), the viewer's inside the viewer; modal dialogs hold the keys while they show. The focused element takes a key first, and wall keys are ignored while `c.FocusTakesText()`.
- **Identity**: `list` keys rows by their value. Items are keyed by `Placement.UID`, not `MediaID`, because the same media can appear twice; a row looks its placement up by UID each time (`a.placement`), as the slice moves.
- **Writes in bindings**: computes and `rebuild` bodies only read. Play, pause, seek or set state in a `ui.Watch` apply or a handler.
- **Threads**: touch app state only on the main thread. Background work hands results back with `a.post(func(){...})`.
- **Video**: a `ui.VideoPlayer` only starts once a `ui.Video` element shows it. Build the `ui.Video` whenever the player is non-nil, with the poster under it. `players.go` pools players and closes unused ones.

## Testing and verification

- Add or extend tests in `main_test.go`. Tests build an app with `newTestApp(t)` (four generated JPEGs) and drive the real view with `ui.NewTester(a.view, w, h)`. Use `Press(p, mods)`/`MoveTo`/`Release`, `ClickCount`, `Key`, `KeyPress`/`KeyRelease`, `Frame` and `Advance`, and call `a.dirty()` after changing state directly. Tests see English (the source language) unless they use `msg.In(tag)`. Compute item screen positions from the camera (`a.cams[b.ID]`, `a.cv.stageBounds`): `Find(label)` may hit the drawer tile of the same name.
- For visual checks, build with `-tags e2e` (links `plugins/automation`), run with `MYGO_AUTOMATION=/tmp/app.sock`, and drive it with the `mygo-automation` CLI (`open`, `snapshot -i`, `press`, `click x y`, `pointer down/move/up`, `key`, `screenshot`). Use a throwaway `HOME=/tmp/...` so you don't touch the user's library. Never put personal media in screenshots committed to the repo. README screenshots are whole windows with their rounded corners and shadow on a transparent background: `screencapture -l <CGWindowID> -x out.png` (find the ID with `CGWindowListCopyWindowInfo` by owner name), then `sips -Z 1600`.

## Conventions

- Comments and identifiers follow the existing style: short doc comments in plain English saying what something is.
- Keep `README.md` (features, keyboard table) and `CHANGELOG.md` in sync with user-visible changes.
- Commits: imperative subject, a body explaining why. CI (`.github/workflows/ci.yml`) runs gofmt, vet, `mygo vet`, tests and a build on macOS.
- Releases: bump `version` in `mygo.json`, add a `## vX.Y.Z` section to `CHANGELOG.md`, then push a tag `vX.Y.Z`. `.github/workflows/release.yml` builds the universal `.dmg` and zip and publishes the GitHub release with that changelog section.
