package main

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

// palette of the app, over the toolkit's theme.
type colors struct {
	bg, side, panel, raised, hover, line, text, muted, faint, accent, accentSoft, scrim ui.Color
	dark                                                                                bool
}

func (a *app) colors() colors {
	if a.set().Light {
		return colors{
			bg: ui.Hex("#f4f4f1"), side: ui.Hex("#ececea"), panel: ui.Hex("#fafaf8"), raised: ui.Hex("#ffffff"),
			hover: ui.RGBA(0, 0, 0, 0.055), line: ui.RGBA(0, 0, 0, 0.08), text: ui.Hex("#18181b"),
			muted: ui.Hex("#6b6b74"), faint: ui.Hex("#a1a1aa"), accent: ui.Hex("#4f5bd5"),
			accentSoft: ui.RGBA(79, 91, 213, 0.12), scrim: ui.RGBA(250, 250, 248, 0.97),
		}
	}
	return colors{
		bg: ui.Hex("#0c0c0e"), side: ui.Hex("#121215"), panel: ui.Hex("#141418"), raised: ui.Hex("#1e1e23"),
		hover: ui.RGBA(255, 255, 255, 0.06), line: ui.RGBA(255, 255, 255, 0.07), text: ui.Hex("#ececf1"),
		muted: ui.Hex("#8d8d98"), faint: ui.Hex("#5c5c66"), accent: ui.Hex("#8ea2ff"),
		accentSoft: ui.RGBA(142, 162, 255, 0.14), scrim: ui.RGBA(6, 6, 8, 0.96), dark: true,
	}
}

func (a *app) theme(k colors) *ui.Theme {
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
		t.AccentText = ui.Hex("#0c0c0e")
	}
	return t
}

// view builds the window: the walls at the left, the wall shown in the
// middle, the library at the right to take media from.
func (a *app) view(c *ui.Context) {
	a.frame++
	a.pics.tick()
	a.play.tick()
	k := a.colors()
	c.SetTheme(a.theme(k))
	for _, msg := range a.pendingToast {
		c.Toast(msg)
	}
	a.pendingToast = nil
	a.refreshItems()
	a.shortcuts(c)
	b := a.board()

	root := c.Root()
	if files := root.DroppedFiles(); files != nil {
		a.addPaths(files)
	}
	a.dropHover = root.FileDragOver()

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(k.bg).Children(func() {
		if a.set().Sidebar {
			a.sidebar(c, k)
		}
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			a.toolbar(c, k, b)
			a.canvasView(c, k, b)
		})
		if a.set().Drawer {
			a.drawer(c, k, b)
		}
	})

	if a.viewer != nil {
		a.viewerView(c, k)
	}
	a.commandPalette(c)
	if a.play.sweep() {
		c.After(700 * time.Millisecond)
	}
}

// ---- Sidebar ----

func (a *app) sidebar(c *ui.Context, k colors) {
	bar := c.TitleBar()
	all, photos, videos, favs, roots := a.counts()
	ui.Column(c).Width(228).Shrink(0).Background(k.side).BorderWidth(0, 1, 0, 0).BorderColor(k.line).Children(func() {
		// The title bar's room, with the traffic lights.
		ui.Row(c).Height(max(bar.Bottom+10, 44)).Shrink(0).DragWindow()
		ui.Scroll(c.Key("side")).Grow(1).PaddingX(10).PaddingBottom(12).DragWindow().Children(func() {
			ui.Row(c).Gap(9).Padding(2, 8, 14, 8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icLogo).Size(20, 20).TextColor(k.accent)
				ui.Text(c, "Muro").FontSize(17).FontWeight(650).LetterSpacing(-0.2)
			})
			a.sideHeader(c, k, "Walls", func() {
				b := a.newBoard("")
				a.renaming, a.draftName = b.ID, b.Name
			})
			for _, b := range a.store.Boards {
				a.boardItem(c, k, b)
			}

			ui.Box(c).Height(14)
			a.sideHeader(c, k, "Library", nil)
			a.sourceItem(c, k, source{srcAll, ""}, icAll, "All Media", all)
			a.sourceItem(c, k, source{srcPhotos, ""}, icImage, "Photos", photos)
			a.sourceItem(c, k, source{srcVideos, ""}, icFilm, "Videos", videos)
			a.sourceItem(c, k, source{srcFavorites, ""}, icHeart, "Favorites", favs)

			ui.Box(c).Height(14)
			a.sideHeader(c, k, "Folders", func() { a.chooseFolders() })
			if len(a.store.Roots) == 0 {
				ui.Text(c, "Add a folder of photos and videos").FontSize(12).TextColor(k.faint).Padding(4, 10)
			}
			for _, r := range a.store.Roots {
				row := a.sourceItem(c, k, source{srcFolder, r}, icFolder, filepath.Base(r), roots[r])
				row.Tooltip(r)
				row.ContextMenu(func(m *ui.Menu) {
					if m.Item("Reveal in Finder").Chosen() {
						go openInFinder(r)
					}
					if m.Item("Rescan").Chosen() {
						a.scanRoot(r, nil)
					}
					m.Separator()
					if m.Item("Remove from Library").Chosen() {
						a.removeRoot(r)
					}
				})
			}
		})
		a.sideFooter(c, k)
	})
}

func (a *app) sideHeader(c *ui.Context, k colors, title string, add func()) {
	ui.Row(c).Padding(4, 6, 4, 10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(k.faint).LetterSpacing(0.4).Grow(1)
		if add != nil {
			b := ui.ButtonBase(c.Key("add-" + title)).Padding(3).Radius(6).Label("Add to " + title).Tooltip("Add…")
			if b.Hovered() {
				b.Background(k.hover)
			}
			b.Children(func() { ui.Icon(c, icPlus).Size(14, 14).TextColor(k.muted) })
			if b.Clicked() {
				add()
			}
		}
	})
}

// sideRow is a row of the sidebar.
func (a *app) sideRow(c *ui.Context, k colors, key string, ic *ui.SVG, label string, n int, on bool) ui.Element {
	row := ui.ButtonBase(c.Key(key)).Padding(6, 10).Radius(7).Gap(10).Label(label).AlignItems(ui.Stretch).Justify(ui.Start)
	if on {
		row.Background(k.accentSoft)
	} else if row.Hovered() {
		row.Background(k.hover)
	}
	row.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			col := k.muted
			if on {
				col = k.accent
			}
			ui.Icon(c, ic).Size(16, 16).TextColor(col)
			t := ui.Text(c, label).FontSize(13).SingleLine().Grow(1)
			if on {
				t.FontWeight(600)
			}
			if n > 0 {
				ui.Text(c, fmt.Sprint(n)).FontSize(11).TextColor(k.faint)
			}
		})
	})
	return row
}

// sourceItem is a part of the library, which opens in the drawer.
func (a *app) sourceItem(c *ui.Context, k colors, s source, ic *ui.SVG, label string, n int) ui.Element {
	row := a.sideRow(c, k, s.id(), ic, label, n, a.set().Drawer && a.src == s)
	if row.Clicked() {
		if a.set().Drawer && a.src == s {
			a.store.Settings.Drawer = false
		} else {
			a.goTo(s)
		}
		a.store.save()
	}
	if s.kind == srcFavorites {
		if d, ok := ui.Drop[*dragMedia](row); ok {
			for _, id := range d.ids {
				a.store.Favorites[id] = true
			}
			a.store.save()
		}
		if _, ok := ui.DragOver[*dragMedia](row); ok {
			row.Background(k.accentSoft).Border(1, k.accent)
		}
	}
	return row
}

// dragMedia is media dragged within the window, from the library.
type dragMedia struct{ ids []string }

func (a *app) boardItem(c *ui.Context, k colors, b *Board) {
	if a.renaming == b.ID {
		in := ui.TextInput(c.Key("rename-"+b.ID), &a.draftName).FontSize(13).AutoFocus().Margin(1, 0)
		if in.Submitted() || in.FocusLeft() {
			if a.draftName != "" {
				b.Name = a.draftName
				a.store.save()
			}
			a.renaming = ""
		}
		if in.Shortcut(0, ui.KeyEscape) {
			a.renaming = ""
		}
		return
	}
	row := a.sideRow(c, k, "board-"+b.ID, icBoard, b.Name, len(b.Items), a.set().LastBoard == b.ID)
	if row.Clicked() {
		a.openBoard(b.ID)
	}
	if row.DoubleClicked() {
		a.renaming, a.draftName = b.ID, b.Name
	}
	// Media from the library dropped on another wall go onto it.
	if d, ok := ui.Drop[*dragMedia](row); ok {
		a.place(b, d.ids, a.emptySpot(b))
		a.toast(fmt.Sprintf("Added %s to %s", plural(len(d.ids), "item", "items"), b.Name))
	}
	if _, ok := ui.DragOver[*dragMedia](row); ok {
		row.Background(k.accentSoft).Border(1, k.accent)
	}
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("Rename").Chosen() {
			a.renaming, a.draftName = b.ID, b.Name
		}
		if m.Item("Duplicate Wall").Chosen() {
			nb := a.newBoard(b.Name + " copy")
			for _, p := range b.Items {
				p.UID = newUID()
				nb.Items = append(nb.Items, p)
			}
			nb.Placed = true
		}
		if m.Item("Play Slideshow").Chosen() {
			a.openViewer(a.boardMedia(b), 0, true)
		}
		m.Separator()
		if m.Item("Delete Wall").Chosen() {
			a.deleteBoard(b.ID)
		}
	})
}

func (a *app) sideFooter(c *ui.Context, k colors) {
	ui.Column(c).Padding(10, 12).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
		if a.lib.scanning > 0 {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(12, 12)
				ui.Text(c, fmt.Sprintf("Scanning… %d found", a.lib.scanned)).FontSize(11).TextColor(k.muted)
			})
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, "add-media", icFolderAd, "Add Folder… (⌘O)", false, k).Clicked() {
				a.chooseFolders()
			}
			if a.iconButton(c, "rescan", icRefresh, "Rescan Library", false, k).Clicked() {
				a.rescan()
			}
			ui.Spacer(c)
			ic := icSun
			if a.set().Light {
				ic = icMoon
			}
			if a.iconButton(c, "theme", ic, "Toggle Appearance", false, k).Clicked() {
				a.store.Settings.Light = !a.store.Settings.Light
				a.store.save()
			}
			if a.iconButton(c, "cmdk", icCommand, "Commands (⌘K)", false, k).Clicked() {
				a.palette.Open = true
			}
		})
	})
}

// iconButton is a quiet square button with an icon.
func (a *app) iconButton(c *ui.Context, key string, ic *ui.SVG, tip string, on bool, k colors) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Padding(6).Radius(7).Label(tip).Tooltip(tip)
	switch {
	case on:
		b.Background(k.accentSoft)
	case b.Pressed():
		b.Background(k.hover.Mix(k.text, 0.05))
	case b.Hovered():
		b.Background(k.hover)
	}
	b.Transition(ui.ElementTransition{Colors: true, Duration: 100 * time.Millisecond})
	b.Children(func() {
		col := k.muted
		if on {
			col = k.accent
		} else if b.Hovered() {
			col = k.text
		}
		ui.Icon(c, ic).Size(17, 17).TextColor(col)
	})
	return b
}

// ---- Toolbar ----

func (a *app) toolbar(c *ui.Context, k colors, b *Board) {
	bar := c.TitleBar()
	left := float32(14)
	if !a.set().Sidebar {
		left = bar.Left + 8
	}
	right := float32(12)
	if !a.set().Drawer {
		right += bar.Right
	}
	ui.Row(c).Height(max(bar.Height, 52)).Shrink(0).Padding(0, right, 0, left).Gap(6).AlignItems(ui.Center).DragWindow().Children(func() {
		if a.iconButton(c, "sidebar", icSidebar, "Toggle Sidebar (⌘\\)", false, k).Clicked() {
			a.store.Settings.Sidebar = !a.store.Settings.Sidebar
			a.store.save()
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).MarginLeft(4).MinWidth(0).Shrink(1).Children(func() {
			t := ui.Text(c.Key("wall-title"), b.Name).FontSize(15).FontWeight(650).SingleLine().Tooltip("Double-click to rename")
			if t.DoubleClicked() {
				a.store.Settings.Sidebar = true
				a.renaming, a.draftName = b.ID, b.Name
			}
			sub := plural(len(b.Items), "item", "items")
			if n := len(a.cv.sel); n > 0 {
				sub = fmt.Sprintf("%d of %d selected", n, len(b.Items))
			}
			ui.Text(c, sub).FontSize(12).TextColor(k.faint).SingleLine().Shrink(0)
		})
		ui.Spacer(c)
		a.wallButtons(c, k, b)
	})
}

// wallButtons are the buttons of the title bar, or of the floating bar
// that takes its place.
func (a *app) wallButtons(c *ui.Context, k colors, b *Board) {
	a.settingsButton(c, k)
	if a.iconButton(c, "slideshow", icPresent, "Present Wall (P)", false, k).Clicked() {
		a.openViewer(a.boardMedia(b), 0, true)
	}
	if a.iconButton(c, "drawer", icDrawer, "Library (⇧⌘L)", a.set().Drawer, k).Clicked() {
		a.store.Settings.Drawer = !a.store.Settings.Drawer
		a.store.save()
	}
}

// cycleNames goes to the next mode of the items' names.
func (a *app) cycleNames() {
	s := &a.store.Settings
	s.Names = (s.Names + 1) % NameMode(len(nameModeNames))
	a.toast("Names: " + nameModeNames[s.Names])
	a.store.save()
}

func (a *app) settingsButton(c *ui.Context, k colors) {
	b := a.iconButton(c, "settings", icSliders, "Options", a.settings, k)
	if b.Clicked() {
		a.settings = !a.settings
	}
	ui.Popover(c, b, &a.settings, func() {
		s := &a.store.Settings
		changed := false
		ui.Column(c).Width(260).Padding(14).Gap(12).Children(func() {
			ui.Text(c, "Options").FontWeight(650).FontSize(13)
			toggle := func(label string, v *bool) {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(12).Grow(1)
					if ui.Switch(c.Key(label), v).Label(label).Changed() {
						changed = true
					}
				})
			}
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "Names").FontSize(12).TextColor(k.muted)
				ui.Row(c).Padding(2).Gap(2).Radius(8).Background(k.hover).Children(func() {
					for i, name := range nameModeNames {
						on := s.Names == NameMode(i)
						seg := ui.ButtonBase(c.Key("names-"+name)).Grow(1).Padding(5, 0).Radius(6).Label("Names " + name)
						if on {
							seg.Background(k.raised).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.2))
						} else if seg.Hovered() {
							seg.Background(k.hover)
						}
						seg.Children(func() {
							t := ui.Text(c, name).FontSize(12)
							if on {
								t.FontWeight(600)
							} else {
								t.TextColor(k.muted)
							}
						})
						if seg.Clicked() {
							s.Names = NameMode(i)
							changed = true
						}
					}
				})
			})
			toggle("Snap to other items", &s.Snap)
			toggle("Play videos on the wall", &s.AutoPlay)
			toggle("Ken Burns in slideshows", &s.KenBurns)
			toggle("Light appearance", &s.Light)
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).Children(func() {
					ui.Text(c, "Slideshow").FontSize(12).TextColor(k.muted).Grow(1)
					ui.Text(c, fmt.Sprintf("%.0fs", s.Interval)).FontSize(12).TextColor(k.faint)
				})
				if ui.Slider(c.Key("interval"), &s.Interval, 2, 15).Label("Slideshow").Changed() {
					changed = true
				}
			})
		})
		if changed {
			a.store.save()
		}
	})
}

// ---- Commands ----

func (a *app) commands() []command.Item {
	items := []command.Item{
		{ID: "add-folder", Title: "Add Folder…", Keywords: "open import library", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyO}},
		{ID: "add-files", Title: "Add Files…", Keywords: "open import photos videos"},
		{ID: "new-wall", Title: "New Wall", Keywords: "board create moodboard canvas", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyN}},
		{ID: "slideshow", Title: "Present Wall", Keywords: "slideshow play", Shortcut: command.Shortcut{Key: ui.KeyP}},
		{ID: "drawer", Title: "Toggle Library", Keywords: "drawer media browse", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyL}},
		{ID: "sidebar", Title: "Toggle Sidebar", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}},
		{ID: "fit", Title: "Zoom to Fit", Keywords: "view all", Shortcut: command.Shortcut{Mods: ui.Shift, Key: ui.Key1}},
		{ID: "undo", Title: "Undo", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyZ}},
		{ID: "redo", Title: "Redo", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyZ}},
		{ID: "snap", Title: "Toggle Snapping", Keywords: "guides align"},
		{ID: "names", Title: "Names: Off, On Hover, Always", Keywords: "captions labels titles file names", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyN}},
		{ID: "clear-wall", Title: "Clear Wall", Keywords: "remove all empty"},
		{ID: "theme", Title: "Toggle Light / Dark", Keywords: "appearance theme"},
		{ID: "fullscreen", Title: "Toggle Full Screen", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Ctrl, Key: ui.KeyF}},
		{ID: "rescan", Title: "Rescan Library", Keywords: "refresh reload"},
	}
	for _, g := range toolGroups {
		for _, t := range g.tools {
			items = append(items, command.Item{ID: "tool-" + string(t.tool), Title: t.name, Detail: "Arrange", Keywords: "arrange tidy " + g.name})
		}
	}
	for i, n := range orderNames {
		items = append(items, command.Item{ID: fmt.Sprint("order-", i), Title: "Order by " + n, Detail: "Arrange", Keywords: "sort arrange"})
	}
	for _, b := range a.store.Boards {
		items = append(items, command.Item{ID: "board-" + b.ID, Title: b.Name, Detail: "Wall · " + plural(len(b.Items), "item", "items"), Keywords: "wall board go"})
	}
	for _, r := range a.store.Roots {
		items = append(items, command.Item{ID: "folder-" + r, Title: filepath.Base(r), Detail: r, Keywords: "folder library go"})
	}
	return items
}

func (a *app) commandPalette(c *ui.Context) {
	id, ok := command.Palette(c, &a.palette, a.commands())
	if !ok {
		return
	}
	a.run(id)
}

func (a *app) run(id string) {
	s := &a.store.Settings
	b := a.board()
	switch id {
	case "add-folder":
		a.chooseFolders()
	case "add-files":
		a.chooseFiles()
	case "new-wall":
		nb := a.newBoard("")
		s.Sidebar = true
		a.renaming, a.draftName = nb.ID, nb.Name
	case "slideshow":
		a.openViewer(a.boardMedia(b), 0, true)
	case "drawer":
		s.Drawer = !s.Drawer
	case "sidebar":
		s.Sidebar = !s.Sidebar
	case "fit":
		if cm := a.cams[b.ID]; cm != nil {
			a.flyFit(b, cm, nil)
		}
	case "undo":
		a.undo(b)
	case "redo":
		a.redo(b)
	case "snap":
		s.Snap = !s.Snap
	case "names":
		a.cycleNames()
	case "clear-wall":
		if len(b.Items) > 0 {
			a.checkpoint(b)
			b.Items = nil
			a.cv.sel = map[string]bool{}
			a.toast("Cleared the wall · ⌘Z to undo")
		}
	case "theme":
		s.Light = !s.Light
	case "fullscreen":
		a.win.ToggleFullScreen()
	case "rescan":
		a.rescan()
	default:
		switch {
		case len(id) > 5 && id[:5] == "tool-":
			a.applyTool(b, Tool(id[5:]))
		case len(id) > 6 && id[:6] == "order-":
			var i int
			fmt.Sscan(id[6:], &i)
			s.Order = Order(i)
		case len(id) > 6 && id[:6] == "board-":
			a.openBoard(id[6:])
		case len(id) > 7 && id[:7] == "folder-":
			a.goTo(source{srcFolder, id[7:]})
		}
	}
	a.store.save()
}

// shortcuts of the window; the wall's own keys are in canvasKeys.
func (a *app) shortcuts(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeyK) {
		a.palette.Open = !a.palette.Open
	}
	if c.Shortcut(ui.Cmd, ui.KeyO) {
		a.chooseFolders()
	}
	if c.Shortcut(ui.Cmd, ui.KeyN) {
		a.run("new-wall")
	}
	if c.Shortcut(ui.Cmd, ui.KeyBackslash) {
		a.run("sidebar")
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyL) {
		a.run("drawer")
	}
	if c.Shortcut(ui.Cmd|ui.Ctrl, ui.KeyF) {
		a.win.ToggleFullScreen()
	}
	if c.Shortcut(ui.Cmd|ui.Alt, ui.KeyN) {
		a.run("names")
	}
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		a.store.Settings.Drawer = true
		a.search.Focus()
	}
	if a.viewer != nil || a.palette.Open || c.FocusTakesText() {
		return
	}
	if c.Shortcut(0, ui.KeyP) {
		a.run("slideshow")
	}
}
