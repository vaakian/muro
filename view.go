package main

import (
	"fmt"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	msg "github.com/vaakian/muro/locales"
)

// colors of the app in one look, over the toolkit's theme.
type colors struct {
	bg, side, panel, raised, hover, line, text, muted, faint, accent, accentSoft, scrim s.Color
	dark                                                                                bool
}

var (
	lightColors = colors{
		bg: s.Hex("#f4f4f1"), side: s.Hex("#ececea"), panel: s.Hex("#fafaf8"), raised: s.Hex("#ffffff"),
		hover: s.RGBA(0, 0, 0, 0.055), line: s.RGBA(0, 0, 0, 0.08), text: s.Hex("#18181b"),
		muted: s.Hex("#6b6b74"), faint: s.Hex("#a1a1aa"), accent: s.Hex("#4f5bd5"),
		accentSoft: s.RGBA(79, 91, 213, 0.12), scrim: s.RGBA(250, 250, 248, 0.97),
	}
	darkColors = colors{
		bg: s.Hex("#0c0c0e"), side: s.Hex("#121215"), panel: s.Hex("#141418"), raised: s.Hex("#1e1e23"),
		hover: s.RGBA(255, 255, 255, 0.06), line: s.RGBA(255, 255, 255, 0.07), text: s.Hex("#ececf1"),
		muted: s.Hex("#8d8d98"), faint: s.Hex("#5c5c66"), accent: s.Hex("#8ea2ff"),
		accentSoft: s.RGBA(142, 162, 255, 0.14), scrim: s.RGBA(6, 6, 8, 0.96), dark: true,
	}
	// pal is the app's colors, which follow the look the window shows.
	pal = func() colors {
		l, d := lightColors, darkColors
		ld := s.LightDark
		return colors{
			bg: ld(l.bg, d.bg), side: ld(l.side, d.side), panel: ld(l.panel, d.panel), raised: ld(l.raised, d.raised),
			hover: ld(l.hover, d.hover), line: ld(l.line, d.line), text: ld(l.text, d.text),
			muted: ld(l.muted, d.muted), faint: ld(l.faint, d.faint), accent: ld(l.accent, d.accent),
			accentSoft: ld(l.accentSoft, d.accentSoft), scrim: ld(l.scrim, d.scrim),
		}
	}()
	// pressedBg is a quiet button's color as it is pressed.
	pressedBg = s.LightDark(lightColors.hover.Mix(lightColors.text, 0.05), darkColors.hover.Mix(darkColors.text, 0.05))
	white     = s.RGB(255, 255, 255)
)

// dark reports whether the window looks dark: as chosen, or as the
// system; dark without a window.
func (a *app) dark() bool {
	switch a.set().Appearance {
	case AppearanceLight:
		return false
	case AppearanceDark:
		return true
	}
	if a.c == nil {
		return true
	}
	return a.c.Theme().Dark
}

// theme is the toolkit's theme in the app's colors k.
func theme(k colors) *ui.Theme {
	var t *ui.Theme
	if k.dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t = t.WithAccent(k.accent)
	t.Background = k.bg
	t.Text, t.TextMuted = k.text, k.muted
	t.Surface = k.raised
	t.SurfaceHover = k.raised.Mix(k.text, 0.06)
	t.SurfacePressed = k.raised.Mix(k.text, 0.1)
	t.Border = k.line
	t.Radius = 8
	t.InactiveAccent = k.accent
	if k.dark {
		t.AccentText = s.Hex("#0c0c0e")
	}
	return t
}

// view makes the window: the walls at the left, the wall shown in the
// middle, the library at the right to take media from.
func (a *app) view() {
	c := ui.Current()
	a.c = c
	lt, dt := theme(lightColors), theme(darkColors)
	ui.Watch(func() Appearance { a.r(); return a.set().Appearance }, func(ap, _ Appearance) {
		switch ap {
		case AppearanceLight:
			c.SetTheme(lt)
		case AppearanceDark:
			c.SetTheme(dt)
		default:
			c.SetThemes(lt, dt)
		}
	})
	if len(a.pendingToast) > 0 {
		c.Post(func() {
			for _, m := range a.pendingToast {
				c.Toast(m)
			}
			a.pendingToast = nil
		})
	}
	a.shortcuts()

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(pal.bg)).
		OnFileDrop(act(a, a.addPaths)).
		Children(func() {
			a.sidebar()
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				a.toolbar()
				a.canvasView()
			})
			a.show(func() bool { return a.set().Drawer }, a.drawer)
		})

	a.show(func() bool { return a.viewer != nil }, a.viewerView)
	a.prefsSheet()
	a.commandPalette()
}

// ---- Sidebar ----

// Widths of the sidebar, open and folded to a rail of icons.
const (
	sideW = 228
	railW = 60
)

var (
	sideRowStyle = s.Of(s.Padding(6, 10), s.Radius(7), s.Gap(10), s.Align(s.Stretch), s.Justify(s.Start),
		s.Hover(s.Background(pal.hover)), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}))
	onRow     = s.Of(s.Background(pal.accentSoft), s.Hover(s.Background(pal.accentSoft)))
	dropRow   = s.Of(s.Background(pal.accentSoft), s.BorderWidth(1), s.BorderColor(pal.accent))
	iconStyle = s.Of(s.Padding(6), s.Radius(7), s.NoShrink(true),
		s.Hover(s.Background(pal.hover)), s.Pressed(s.Background(pressedBg)),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}))
	iconOn = s.Of(s.Background(pal.accentSoft), s.Hover(s.Background(pal.accentSoft)), s.Pressed(s.Background(pal.accentSoft)))
)

// sidebar is the walls and the library at the left: a column of names,
// or folded, a rail of covers and icons.
func (a *app) sidebar() {
	ui.Column().Style(s.NoShrink(true), s.Overflow(s.Clip),
		s.Width(a.num(func() float32 { return b2f(a.set().Sidebar, sideW, railW) })),
		ui.Animate(&ui.Transition{Size: true})).
		Children(func() {
			a.show(func() bool { return a.set().Sidebar }, a.sideFull, a.sideRail)
		})
}

func (a *app) sideFull() {
	bar := a.c.TitleBar()
	ui.Column().Style(s.Width(sideW), s.Grow(1), s.Background(pal.side), s.BorderWidth(0, 1, 0, 0), s.BorderColor(pal.line)).Children(func() {
		// The title bar's room, with the traffic lights.
		ui.Row().DragWindow().Style(s.NoShrink(true), s.Height(func() float32 { return max(bar.Get().Bottom+10, 44) }))
		ui.ScrollView().DragWindow().Style(s.Grow(1), s.PaddingX(10), s.PaddingBottom(12)).Children(func() {
			ui.Row().Style(s.Gap(9), s.Padding(2, 8, 14, 8), s.Align(s.Center)).Children(func() {
				ui.Icon(icLogo).Style(s.Width(20), s.Height(20), s.TextColor(pal.accent))
				ui.Text("Muro").Style(s.FontSize(17), s.FontWeight(650), s.LetterSpacing(-0.2))
			})
			a.sideHeader(msg.SideWalls(), func() {
				b := a.newBoard("")
				a.startRename(b)
			})
			list(a, a.boardIDs, a.boardItem)

			ui.Box().Style(s.Height(14), s.NoShrink(true))
			a.sideHeader(msg.SideLibrary(), nil)
			for _, it := range librarySources() {
				a.sourceItem(it.src, it.ic, it.label, func(n sourceCounts) int { return it.count(n) })
			}

			ui.Box().Style(s.Height(14), s.NoShrink(true))
			a.sideHeader(msg.SideFolders(), a.chooseFolders)
			a.show(func() bool { return len(a.store.Roots) == 0 }, func() {
				ui.Text(msg.SideFoldersEmpty()).Style(s.FontSize(12), s.TextColor(pal.faint), s.Padding(4, 10))
			})
			list(a, func() []string { return a.store.Roots }, func(r string) {
				a.sourceItem(source{srcFolder, r}, icFolder, filepath.Base(r), func(n sourceCounts) int { return n.roots[r] }).
					Tooltip(r).
					ContextMenu(func(m *ui.Menu) {
						m.Item(msg.RevealInFinder()).OnClick(func() { go openInFinder(r) })
						m.Item(msg.Rescan()).OnClick(a.do(func() { a.scanRoot(r, nil) }))
						m.Separator()
						m.Item(msg.RemoveFromLibrary()).OnClick(a.do(func() { a.removeRoot(r) }))
					})
			})
		})
		a.sideFooter()
	})
}

// libSource is a part of the library the sidebar lists.
type libSource struct {
	src   source
	ic    *ui.SVG
	label string
	count func(sourceCounts) int
}

func librarySources() []libSource {
	return []libSource{
		{source{srcAll, ""}, icAll, msg.SourceAll(), func(n sourceCounts) int { return n.all }},
		{source{srcPhotos, ""}, icImage, msg.SourcePhotos(), func(n sourceCounts) int { return n.photos }},
		{source{srcVideos, ""}, icFilm, msg.SourceVideos(), func(n sourceCounts) int { return n.videos }},
		{source{srcFavorites, ""}, icHeart, msg.SourceFavorites(), func(n sourceCounts) int { return n.favs }},
	}
}

// boardIDs are the walls' IDs, in their order.
func (a *app) boardIDs() []string {
	ids := make([]string, len(a.store.Boards))
	for i, b := range a.store.Boards {
		ids[i] = b.ID
	}
	return ids
}

// boardOf returns the wall of id, or an empty one when it is gone, for
// the bindings of a row about to go with it.
func (a *app) boardOf(id string) *Board {
	if b := a.store.board(id); b != nil {
		return b
	}
	return &Board{ID: id}
}

// startRename edits the name of b in the sidebar.
func (a *app) startRename(b *Board) {
	a.store.Settings.Sidebar = true
	a.renaming = b.ID
	a.draftName.Set(b.Name)
}

func (a *app) sideHeader(title string, add func()) {
	ui.Row().Style(s.Padding(4, 6, 4, 10), s.Align(s.Center)).Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(pal.faint), s.LetterSpacing(0.4), s.Grow(1))
		if add != nil {
			ui.ButtonBase().Label(msg.AddTo()+" "+title).Tooltip(msg.Add()).
				Style(s.Padding(3), s.Radius(6), s.Hover(s.Background(pal.hover))).
				OnClick(a.do(add)).
				Children(func() { ui.Icon(icPlus).Style(s.Width(14), s.Height(14), s.TextColor(pal.muted)) })
		}
	})
}

// sideRow is a row of the sidebar: an icon, a label and a count, shown
// chosen while on says so.
func (a *app) sideRow(ic *ui.SVG, label func() string, n func() int, on func() bool) ui.Element {
	on = a.is(on)
	return ui.ButtonBase().Label(a.str(label)).Style(sideRowStyle, s.When(on, onRow)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(ic).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(pal.muted), s.When(on, s.TextColor(pal.accent)))
			ui.Text(a.str(label)).Style(s.FontSize(13), s.SingleLine(true), s.Grow(1), s.When(on, s.FontWeight(600)))
			ui.Text(a.str(func() string {
				if k := n(); k > 0 {
					return fmt.Sprint(k)
				}
				return ""
			})).Style(s.FontSize(11), s.TextColor(pal.faint), s.NoShrink(true))
		})
	})
}

// sourceItem is a part of the library, which opens in the drawer.
func (a *app) sourceItem(src source, ic *ui.SVG, label string, count func(sourceCounts) int) ui.Element {
	row := a.sideRow(ic, func() string { return label }, func() int { return count(a.counts()) },
		func() bool { return a.set().Drawer && a.src == src })
	row.OnClick(a.do(func() {
		if a.set().Drawer && a.src == src {
			a.store.Settings.Drawer = false
		} else {
			a.goTo(src)
		}
		a.store.save()
	}))
	if src.kind == srcFavorites {
		key := "src-" + src.id()
		row.Style(s.When(a.is(func() bool { return a.dropOn == key }), dropRow))
		row.OnDrop(act2(a, func(d *dragMedia, _ ui.Point) {
			for _, id := range d.ids {
				a.store.Favorites[id] = true
			}
			a.dropOn = ""
			a.store.save()
		}))
		row.OnDragOver(act2(a, func(_ *dragMedia, over bool) { a.dropOver(key, over) }))
	}
	return row
}

// dropOver follows media dragged over a row of the sidebar.
func (a *app) dropOver(key string, over bool) {
	if over {
		a.dropOn = key
	} else if a.dropOn == key {
		a.dropOn = ""
	}
}

// act2 is act for handlers given two values.
func act2[T, U any](a *app, fn func(T, U)) func(T, U) {
	return func(v T, w U) { fn(v, w); a.dirty() }
}

// dragMedia is media dragged within the window, from the library.
type dragMedia struct{ ids []string }

func (a *app) boardItem(id string) {
	a.show(func() bool { return a.renaming == id }, func() {
		done := false
		commit := func() {
			if done || a.renaming != id {
				return
			}
			done = true
			if name := a.draftName.Peek(); name != "" {
				if b := a.store.board(id); b != nil {
					b.Name = name
					a.store.save()
				}
			}
			a.renaming = ""
			a.dirty()
		}
		ui.TextInput(a.draftName).OnSubmit(commit).Label(msg.Rename()).
			Style(s.FontSize(13), s.Margin(1, 0)).
			AutoFocus().
			OnFocusLeave(commit).
			OnShortcut(0, ui.KeyEscape, func() {
				done = true
				a.renaming = ""
				a.dirty()
			})
	}, func() {
		key := "board-" + id
		row := a.sideRow(icBoard, func() string { return a.boardOf(id).Name }, func() int { return len(a.boardOf(id).Items) },
			func() bool { return a.set().LastBoard == id })
		row.Style(s.When(a.is(func() bool { return a.dropOn == key }), dropRow))
		row.OnClick(a.do(func() { a.openBoard(id) }))
		row.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
				if b := a.store.board(id); b != nil {
					a.startRename(b)
					a.dirty()
				}
			}
		})
		// Media from the library dropped on another wall go onto it.
		row.OnDrop(act2(a, func(d *dragMedia, _ ui.Point) {
			a.dropOn = ""
			if b := a.store.board(id); b != nil {
				a.place(b, d.ids, a.emptySpot(b))
				a.toast(msg.AddedToWall(len(d.ids), b.Name))
			}
		}))
		row.OnDragOver(act2(a, func(_ *dragMedia, over bool) { a.dropOver(key, over) }))
		row.ContextMenu(func(m *ui.Menu) { a.boardMenu(m, id) })
	})
}

// boardMenu is the context menu of a wall in the sidebar.
func (a *app) boardMenu(m *ui.Menu, id string) {
	b := a.store.board(id)
	if b == nil {
		return
	}
	m.Item(msg.Rename()).OnClick(a.do(func() { a.startRename(b) }))
	m.Item(msg.DuplicateWall()).OnClick(a.do(func() {
		nb := a.newBoard(msg.WallCopyName(b.Name))
		for _, p := range b.Items {
			p.UID = newUID()
			nb.Items = append(nb.Items, p)
		}
		nb.Placed = true
	}))
	m.Item(msg.PlaySlideshow()).OnClick(a.do(func() { a.openViewer(a.boardMedia(b), 0, true) }))
	m.Separator()
	m.Item(msg.DeleteWall()).OnClick(a.do(func() { a.deleteBoard(b.ID) }))
}

func (a *app) sideFooter() {
	ui.Column().Style(s.Padding(10, 12), s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.line), s.NoShrink(true)).Children(func() {
		a.show(func() bool { return a.lib.scanning > 0 }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Style(s.Width(12), s.Height(12))
				ui.Text(a.str(func() string { return msg.Scanning(a.lib.scanned) })).Style(s.FontSize(11), s.TextColor(pal.muted))
			})
		})
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			a.iconButton(icFolderAd, tip(msg.AddFolder(), "⌘O"), nil).OnClick(a.chooseFolders)
			a.iconButton(icRefresh, msg.RescanLibrary(), nil).OnClick(a.do(a.rescan))
			ui.Spacer()
			a.iconButton(icCommand, tip(msg.Commands(), "⌘K"), nil).OnClick(func() { a.palette.Open.Set(true) })
			a.iconButton(icGear, tip(msg.SettingsTitle(), "⌘,"), a.prefs.Get).OnClick(func() { a.prefs.Set(true) })
		})
	})
}

// iconButton is a quiet square button with an icon, shown chosen while on
// says so (nil: never).
func (a *app) iconButton[I ui.SVGValue, T ui.StringValue](ic I, tip T, on func() bool) ui.Element {
	return a.iconButtonIn(ic, tip, on, pal.muted)
}

// barButton is an icon button on the glass of the wall's bars: round, and
// its icon in the text's color, which reads over whatever shows through.
func (a *app) barButton[I ui.SVGValue, T ui.StringValue](ic I, tip T, on func() bool) ui.Element {
	return a.iconButtonIn(ic, tip, on, pal.text).Style(s.Radius(99))
}

// iconButtonIn is an icon button whose icon is of color ink until hovered.
func (a *app) iconButtonIn[I ui.SVGValue, T ui.StringValue](ic I, tip T, on func() bool, ink s.Color) ui.Element {
	b := ui.ButtonBase().Label(tip).Tooltip(tip).Group().Style(iconStyle)
	if on != nil {
		on = a.is(on)
		b.Style(s.When(on, iconOn))
	}
	return b.Children(func() {
		i := ui.Icon(ic).Style(s.Width(17), s.Height(17), s.TextColor(ink), s.GroupHover(s.TextColor(pal.text)))
		if on != nil {
			i.Style(s.When(on, s.TextColor(pal.accent), s.GroupHover(s.TextColor(pal.accent))))
		}
	})
}

// ---- Toolbar ----

func (a *app) toolbar() {
	bar := a.c.TitleBar()
	ui.Row().DragWindow().Style(s.NoShrink(true), s.Gap(6), s.Align(s.Center),
		a.dyn(func() s.Attr {
			b := bar.Get()
			left := float32(14)
			if !a.set().Sidebar {
				// The traffic lights reach over the rail.
				left = max(14, b.Left+8-railW)
			}
			right := float32(12)
			if !a.set().Drawer {
				right += b.Right
			}
			return s.Of(s.Height(max(b.Height, 52)), s.Padding(0, right, 0, left))
		})).Children(func() {
		a.iconButton(icSidebar, a.str(func() string {
			if a.set().Sidebar {
				return tip(msg.CollapseSidebar(), "⌘\\")
			}
			return tip(msg.ExpandSidebar(), "⌘\\")
		}), nil).OnClick(a.do(func() {
			a.store.Settings.Sidebar = !a.store.Settings.Sidebar
			a.store.save()
		}))
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MarginLeft(4), s.MinWidth(0), s.Shrink(1)).Children(func() {
			ui.Text(a.str(func() string { return a.board().Name })).Tooltip(msg.WallRenameTip()).
				Style(s.FontSize(15), s.FontWeight(650), s.SingleLine(true)).
				OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
						a.startRename(a.board())
						a.dirty()
					}
				})
			ui.Text(a.str(func() string {
				b := a.board()
				if n := len(a.cv.sel); n > 0 {
					return msg.WallSelected(n, len(b.Items))
				}
				return msg.WallItems(len(b.Items))
			})).Style(s.FontSize(12), s.TextColor(pal.faint), s.SingleLine(true), s.NoShrink(true))
		})
		ui.Spacer()
		a.wallButtons()
	})
}

// wallButtons are the buttons of the title bar.
func (a *app) wallButtons() {
	a.settingsButton()
	a.iconButton(icPresent, tip(msg.PresentWall(), "P"), nil).OnClick(a.do(func() { a.run("slideshow") }))
	a.iconButton(icDrawer, tip(msg.Library(), "⇧⌘L"), func() bool { return a.set().Drawer }).OnClick(a.do(func() { a.run("drawer") }))
}

// cycleNames goes to the next mode of the items' names.
func (a *app) cycleNames() {
	st := &a.store.Settings
	st.Names = (st.Names + 1) % NameMode(len(nameModes))
	a.toast(msg.NamesToast(st.Names.name()))
	a.store.save()
}

// settingSwitch is a switch of a setting of the store, which after
// follows as the user turns it.
func (a *app) settingSwitch(label string, v *bool, after func()) ui.Element {
	on := ui.NewSignal(*v)
	ui.Watch(func() bool { a.r(); return *v }, func(x, _ bool) { on.Set(x) })
	return ui.Switch(on, "").Label(label).OnChange(a.do(func() {
		*v = on.Peek()
		if after != nil {
			after()
		}
		a.store.save()
	}))
}

// settingSlider is a slider of a setting of the store.
func (a *app) settingSlider(label string, v *float64, lo, hi, step float64) ui.Element {
	at := ui.NewSignal(*v)
	ui.Watch(func() float64 { a.r(); return *v }, func(x, _ float64) { at.Set(x) })
	var el ui.Element
	if step > 0 {
		el = ui.StepSlider(at, lo, hi, step)
	} else {
		el = ui.Slider(at, lo, hi)
	}
	return el.Label(label).OnChange(a.do(func() {
		*v = at.Peek()
		a.store.save()
	}))
}

func (a *app) settingsButton() {
	b := a.iconButton(icSliders, msg.Options(), a.settings.Get).OnClick(func() { a.settings.Set(!a.settings.Peek()) })
	ui.Popover(b, a.settings, func(panel ui.Element) {
		glassPanel(panel)
		st := &a.store.Settings
		ui.Column().Style(s.Width(260), s.Padding(14), s.Gap(12)).Children(func() {
			ui.Text(msg.Options()).Style(s.FontWeight(650), s.FontSize(13))
			toggle := func(label string, v *bool, after func()) {
				ui.Row().Style(s.Align(s.Center)).Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.Grow(1))
					a.settingSwitch(label, v, after)
				})
			}
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(msg.Names()).Style(s.FontSize(12), s.TextColor(pal.muted))
				ui.Row().Style(s.Padding(2), s.Gap(2), s.Radius(8), s.Background(pal.hover)).Children(func() {
					for i, nm := range nameModes {
						name := nm.name()
						on := a.is(func() bool { return st.Names == NameMode(i) })
						ui.ButtonBase().Label(msg.Names()+" "+name).
							Style(s.Grow(1), s.Padding(5, 0), s.Radius(6), s.Hover(s.Background(pal.hover)),
								s.When(on, s.Background(pal.raised), s.Hover(s.Background(pal.raised)),
									s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.2)}))).
							OnClick(a.do(func() {
								st.Names = NameMode(i)
								a.store.save()
							})).
							Children(func() {
								ui.Text(name).Style(s.FontSize(12), s.TextColor(pal.muted), s.When(on, s.FontWeight(600), s.TextColor(pal.text)))
							})
					}
				})
			})
			toggle(msg.OptionSnap(), &st.Snap, nil)
			toggle(msg.OptionPlayWall(), &st.WallVideos, a.wallVideosChanged)
			toggle(msg.OptionKenBurns(), &st.KenBurns, nil)
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Row().Children(func() {
					ui.Text(msg.OptionSlideshow()).Style(s.FontSize(12), s.TextColor(pal.muted), s.Grow(1))
					ui.Text(a.str(func() string { return fmt.Sprintf("%.0fs", st.Interval) })).Style(s.FontSize(12), s.TextColor(pal.faint))
				})
				a.settingSlider(msg.OptionSlideshow(), &st.Interval, 2, 15, 0)
			})
			ui.Divider()
			ui.ButtonBase().Label(msg.AllSettings()).Style(s.Padding(6, 8), s.Radius(7), s.Hover(s.Background(pal.hover))).
				OnClick(func() {
					a.settings.Set(false)
					a.prefs.Set(true)
				}).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(icGear).Style(s.Width(14), s.Height(14), s.TextColor(pal.muted))
						ui.Text(msg.AllSettings()).Style(s.FontSize(12), s.Grow(1))
						ui.Text("⌘,").Style(s.FontSize(11), s.TextColor(pal.faint))
					})
				})
		})
	})
}

// ---- Commands ----

func (a *app) commands() []command.Item {
	items := []command.Item{
		{ID: "add-folder", Title: msg.AddFolder(), Keywords: "open import library", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyO}},
		{ID: "add-files", Title: msg.AddFiles(), Keywords: "open import photos videos"},
		{ID: "new-wall", Title: msg.NewWall(), Keywords: "board create moodboard canvas", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyN}},
		{ID: "slideshow", Title: msg.PresentWall(), Keywords: "slideshow play", Shortcut: command.Shortcut{Key: ui.KeyP}},
		{ID: "drawer", Title: msg.CmdToggleLibrary(), Keywords: "drawer media browse", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyL}},
		{ID: "sidebar", Title: msg.ToggleSidebar(), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}},
		{ID: "fit", Title: msg.ZoomToFit(), Keywords: "view all", Shortcut: command.Shortcut{Mods: ui.Shift, Key: ui.Key1}},
		{ID: "undo", Title: msg.Undo(), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyZ}},
		{ID: "redo", Title: msg.Redo(), Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyZ}},
		{ID: "snap", Title: msg.CmdToggleSnapping(), Keywords: "guides align"},
		{ID: "names", Title: msg.CmdNames(), Keywords: "captions labels titles file names", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyN}},
		{ID: "clear-wall", Title: msg.CmdClearWall(), Keywords: "remove all empty"},
		{ID: "theme", Title: msg.CmdToggleTheme(), Keywords: "appearance theme"},
		{ID: "fullscreen", Title: msg.CmdToggleFullScreen(), Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Ctrl, Key: ui.KeyF}},
		{ID: "rescan", Title: msg.RescanLibrary(), Keywords: "refresh reload"},
		{ID: "play-pause", Title: msg.CmdPlayPause(), Keywords: "video gif play pause stop", Shortcut: command.Shortcut{Key: ui.KeyK}},
		{ID: "settings", Title: msg.SettingsTitle(), Keywords: "preferences options language appearance", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyComma}},
	}
	for _, g := range toolGroups {
		for _, t := range g.tools {
			items = append(items, command.Item{ID: "tool-" + string(t.tool), Title: t.name(), Detail: msg.Arrange(), Keywords: "arrange tidy " + g.name()})
		}
	}
	for i, o := range orders {
		items = append(items, command.Item{ID: fmt.Sprint("order-", i), Title: msg.OrderByItem(o.name()), Detail: msg.Arrange(), Keywords: "sort arrange"})
	}
	for _, b := range a.store.Boards {
		items = append(items, command.Item{ID: "board-" + b.ID, Title: b.Name, Detail: msg.WallDetail(len(b.Items)), Keywords: "wall board go"})
	}
	for _, r := range a.store.Roots {
		items = append(items, command.Item{ID: "folder-" + r, Title: filepath.Base(r), Detail: r, Keywords: "folder library go"})
	}
	return items
}

func (a *app) commandPalette() {
	a.palette.Label, a.palette.Placeholder = msg.Commands(), msg.CommandsPlaceholder()
	command.Palette(a.palette, func() []command.Item { a.r(); return a.commands() }, a.run)
}

// run runs the command id, from a handler.
func (a *app) run(id string) {
	st := &a.store.Settings
	b := a.board()
	switch id {
	case "add-folder":
		a.chooseFolders()
	case "add-files":
		a.chooseFiles()
	case "new-wall":
		a.startRename(a.newBoard(""))
	case "slideshow":
		a.openViewer(a.boardMedia(b), 0, true)
	case "drawer":
		st.Drawer = !st.Drawer
	case "sidebar":
		st.Sidebar = !st.Sidebar
	case "fit":
		if cm := a.cams[b.ID]; cm != nil {
			a.flyFit(b, cm, nil)
		}
	case "undo":
		a.undo(b)
	case "redo":
		a.redo(b)
	case "snap":
		st.Snap = !st.Snap
	case "names":
		a.cycleNames()
	case "clear-wall":
		if len(b.Items) > 0 {
			a.checkpoint(b)
			a.animate()
			b.Items = nil
			a.cv.sel = map[string]bool{}
			a.toast(msg.ClearedWall())
		}
	case "theme":
		if a.dark() {
			st.Appearance = AppearanceLight
		} else {
			st.Appearance = AppearanceDark
		}
	case "settings":
		a.prefs.Set(true)
	case "play-pause":
		a.togglePlayback(b, a.movingItems(b))
	case "fullscreen":
		if a.win != nil {
			a.win.ToggleFullScreen()
		}
	case "rescan":
		a.rescan()
	default:
		switch {
		case len(id) > 5 && id[:5] == "tool-":
			a.applyTool(b, Tool(id[5:]))
		case len(id) > 6 && id[:6] == "order-":
			var i int
			fmt.Sscan(id[6:], &i)
			st.Order = Order(i)
		case len(id) > 6 && id[:6] == "board-":
			a.openBoard(id[6:])
		case len(id) > 7 && id[:7] == "folder-":
			a.goTo(source{srcFolder, id[7:]})
		}
	}
	a.store.save()
	a.dirty()
}

// shortcuts of the window; the wall's own keys are in canvasKeys.
func (a *app) shortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.prefs.Set(true) })
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.palette.Open.Set(!a.palette.Open.Peek()) })
	ui.Shortcut(ui.Cmd, ui.KeyO, func() { a.run("add-folder") })
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.run("new-wall") })
	ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() { a.run("sidebar") })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyL, func() { a.run("drawer") })
	ui.Shortcut(ui.Cmd|ui.Ctrl, ui.KeyF, func() { a.run("fullscreen") })
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyN, func() { a.run("names") })
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		a.store.Settings.Drawer = true
		a.dirty()
		ui.Flush()
		if a.search.Valid() {
			a.search.Focus()
		}
	})
}
