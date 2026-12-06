package main

import (
	"fmt"
	msg "github.com/vaakian/muro/locales"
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

// dark reports whether the app looks dark: as chosen, or as the system.
func (a *app) dark() bool {
	switch a.set().Appearance {
	case AppearanceLight:
		return false
	case AppearanceDark:
		return true
	}
	return a.sysDark
}

func (a *app) colors() colors {
	if !a.dark() {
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
	// The theme before the app sets its own is the system's.
	a.sysDark = c.Theme().Dark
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
		a.sidebar(c, k)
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
	a.prefsSheet(c, k)
	a.commandPalette(c)
	if a.play.sweep() {
		c.After(700 * time.Millisecond)
	}
}

// ---- Sidebar ----

// Widths of the sidebar, open and folded to a rail of icons.
const (
	sideW = 228
	railW = 60
)

// sidebar is the walls and the library at the left: a column of names,
// or folded, a rail of covers and icons.
func (a *app) sidebar(c *ui.Context, k colors) {
	open := a.set().Sidebar
	w := float32(railW)
	if open {
		w = sideW
	}
	ui.Column(c.Key("sidebar")).Width(w).Shrink(0).Clip().
		Transition(ui.ElementTransition{Size: true, Animation: &ui.Smooth}).Children(func() {
		if open {
			a.sideFull(c, k)
		} else {
			a.sideRail(c, k)
		}
	})
}

func (a *app) sideFull(c *ui.Context, k colors) {
	bar := c.TitleBar()
	all, photos, videos, favs, roots := a.counts()
	ui.Column(c.Key("side-full")).Width(sideW).Grow(1).Background(k.side).BorderWidth(0, 1, 0, 0).BorderColor(k.line).Children(func() {
		// The title bar's room, with the traffic lights.
		ui.Row(c).Height(max(bar.Bottom+10, 44)).Shrink(0).DragWindow()
		ui.Scroll(c.Key("side")).Grow(1).PaddingX(10).PaddingBottom(12).DragWindow().Children(func() {
			ui.Row(c).Gap(9).Padding(2, 8, 14, 8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icLogo).Size(20, 20).TextColor(k.accent)
				ui.Text(c, "Muro").FontSize(17).FontWeight(650).LetterSpacing(-0.2)
			})
			a.sideHeader(c, k, msg.SideWalls(), func() {
				b := a.newBoard("")
				a.renaming, a.draftName = b.ID, b.Name
			})
			for _, b := range a.store.Boards {
				a.boardItem(c, k, b)
			}

			ui.Box(c).Height(14)
			a.sideHeader(c, k, msg.SideLibrary(), nil)
			a.sourceItem(c, k, source{srcAll, ""}, icAll, msg.SourceAll(), all)
			a.sourceItem(c, k, source{srcPhotos, ""}, icImage, msg.SourcePhotos(), photos)
			a.sourceItem(c, k, source{srcVideos, ""}, icFilm, msg.SourceVideos(), videos)
			a.sourceItem(c, k, source{srcFavorites, ""}, icHeart, msg.SourceFavorites(), favs)

			ui.Box(c).Height(14)
			a.sideHeader(c, k, msg.SideFolders(), func() { a.chooseFolders() })
			if len(a.store.Roots) == 0 {
				ui.Text(c, msg.SideFoldersEmpty()).FontSize(12).TextColor(k.faint).Padding(4, 10)
			}
			for _, r := range a.store.Roots {
				row := a.sourceItem(c, k, source{srcFolder, r}, icFolder, filepath.Base(r), roots[r])
				row.Tooltip(r)
				row.ContextMenu(func(m *ui.Menu) {
					if m.Item(msg.RevealInFinder()).Chosen() {
						go openInFinder(r)
					}
					if m.Item(msg.Rescan()).Chosen() {
						a.scanRoot(r, nil)
					}
					m.Separator()
					if m.Item(msg.RemoveFromLibrary()).Chosen() {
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
			b := ui.ButtonBase(c.Key("add-" + title)).Padding(3).Radius(6).Label(msg.AddTo() + " " + title).Tooltip(msg.Add())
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
		a.toast(msg.AddedToWall(len(d.ids), b.Name))
	}
	if _, ok := ui.DragOver[*dragMedia](row); ok {
		row.Background(k.accentSoft).Border(1, k.accent)
	}
	row.ContextMenu(func(m *ui.Menu) { a.boardMenu(m, b) })
}

// boardMenu is the context menu of a wall in the sidebar.
func (a *app) boardMenu(m *ui.Menu, b *Board) {
	if m.Item(msg.Rename()).Chosen() {
		a.store.Settings.Sidebar = true
		a.renaming, a.draftName = b.ID, b.Name
	}
	if m.Item(msg.DuplicateWall()).Chosen() {
		nb := a.newBoard(msg.WallCopyName(b.Name))
		for _, p := range b.Items {
			p.UID = newUID()
			nb.Items = append(nb.Items, p)
		}
		nb.Placed = true
	}
	if m.Item(msg.PlaySlideshow()).Chosen() {
		a.openViewer(a.boardMedia(b), 0, true)
	}
	m.Separator()
	if m.Item(msg.DeleteWall()).Chosen() {
		a.deleteBoard(b.ID)
	}
}

func (a *app) sideFooter(c *ui.Context, k colors) {
	ui.Column(c).Padding(10, 12).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
		if a.lib.scanning > 0 {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(12, 12)
				ui.Text(c, msg.Scanning(a.lib.scanned)).FontSize(11).TextColor(k.muted)
			})
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, "add-media", icFolderAd, tip(msg.AddFolder(), "⌘O"), false, k).Clicked() {
				a.chooseFolders()
			}
			if a.iconButton(c, "rescan", icRefresh, msg.RescanLibrary(), false, k).Clicked() {
				a.rescan()
			}
			ui.Spacer(c)
			if a.iconButton(c, "cmdk", icCommand, tip(msg.Commands(), "⌘K"), false, k).Clicked() {
				a.palette.Open = true
			}
			if a.iconButton(c, "prefs", icGear, tip(msg.SettingsTitle(), "⌘,"), a.prefs, k).Clicked() {
				a.prefs = true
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
		// The traffic lights reach over the rail.
		left = max(14, bar.Left+8-railW)
	}
	right := float32(12)
	if !a.set().Drawer {
		right += bar.Right
	}
	ui.Row(c).Height(max(bar.Height, 52)).Shrink(0).Padding(0, right, 0, left).Gap(6).AlignItems(ui.Center).DragWindow().Children(func() {
		label := msg.CollapseSidebar()
		if !a.set().Sidebar {
			label = msg.ExpandSidebar()
		}
		if a.iconButton(c, "sidebar", icSidebar, tip(label, "⌘\\"), false, k).Clicked() {
			a.store.Settings.Sidebar = !a.store.Settings.Sidebar
			a.store.save()
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).MarginLeft(4).MinWidth(0).Shrink(1).Children(func() {
			t := ui.Text(c.Key("wall-title"), b.Name).FontSize(15).FontWeight(650).SingleLine().Tooltip(msg.WallRenameTip())
			if t.DoubleClicked() {
				a.store.Settings.Sidebar = true
				a.renaming, a.draftName = b.ID, b.Name
			}
			sub := msg.WallItems(len(b.Items))
			if n := len(a.cv.sel); n > 0 {
				sub = msg.WallSelected(n, len(b.Items))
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
	if a.iconButton(c, "slideshow", icPresent, tip(msg.PresentWall(), "P"), false, k).Clicked() {
		a.openViewer(a.boardMedia(b), 0, true)
	}
	if a.iconButton(c, "drawer", icDrawer, tip(msg.Library(), "⇧⌘L"), a.set().Drawer, k).Clicked() {
		a.store.Settings.Drawer = !a.store.Settings.Drawer
		a.store.save()
	}
}

// cycleNames goes to the next mode of the items' names.
func (a *app) cycleNames() {
	s := &a.store.Settings
	s.Names = (s.Names + 1) % NameMode(len(nameModes))
	a.toast(msg.NamesToast(s.Names.name()))
	a.store.save()
}

func (a *app) settingsButton(c *ui.Context, k colors) {
	b := a.iconButton(c, "settings", icSliders, msg.Options(), a.settings, k)
	if b.Clicked() {
		a.settings = !a.settings
	}
	ui.Popover(c, b, &a.settings, func() {
		s := &a.store.Settings
		changed := false
		ui.Column(c).Width(260).Padding(14).Gap(12).Children(func() {
			ui.Text(c, msg.Options()).FontWeight(650).FontSize(13)
			toggle := func(label string, v *bool) {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(12).Grow(1)
					if ui.Switch(c.Key(label), v).Label(label).Changed() {
						changed = true
					}
				})
			}
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, msg.Names()).FontSize(12).TextColor(k.muted)
				ui.Row(c).Padding(2).Gap(2).Radius(8).Background(k.hover).Children(func() {
					for i, nm := range nameModes {
						name := nm.name()
						on := s.Names == NameMode(i)
						seg := ui.ButtonBase(c.Key("names-"+name)).Grow(1).Padding(5, 0).Radius(6).Label(msg.Names() + " " + name)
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
			toggle(msg.OptionSnap(), &s.Snap)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, msg.OptionPlayWall()).FontSize(12).Grow(1)
				if ui.Switch(c.Key("wall-videos"), &s.WallVideos).Label(msg.OptionPlayWall()).Changed() {
					a.wallVideosChanged()
					changed = true
				}
			})
			toggle(msg.OptionKenBurns(), &s.KenBurns)
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).Children(func() {
					ui.Text(c, msg.OptionSlideshow()).FontSize(12).TextColor(k.muted).Grow(1)
					ui.Text(c, fmt.Sprintf("%.0fs", s.Interval)).FontSize(12).TextColor(k.faint)
				})
				if ui.Slider(c.Key("interval"), &s.Interval, 2, 15).Label(msg.OptionSlideshow()).Changed() {
					changed = true
				}
			})
			ui.Divider(c)
			more := ui.ButtonBase(c.Key("all-settings")).Padding(6, 8).Radius(7).Label(msg.AllSettings())
			if more.Hovered() {
				more.Background(k.hover)
			}
			more.Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icGear).Size(14, 14).TextColor(k.muted)
					ui.Text(c, msg.AllSettings()).FontSize(12).Grow(1)
					ui.Text(c, "⌘,").FontSize(11).TextColor(k.faint)
				})
			})
			if more.Clicked() {
				a.settings, a.prefs = false, true
			}
		})
		if changed {
			a.store.save()
		}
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

func (a *app) commandPalette(c *ui.Context) {
	a.palette.Label, a.palette.Placeholder = msg.Commands(), msg.CommandsPlaceholder()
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
			a.toast(msg.ClearedWall())
		}
	case "theme":
		if a.dark() {
			s.Appearance = AppearanceLight
		} else {
			s.Appearance = AppearanceDark
		}
	case "settings":
		a.prefs = true
	case "play-pause":
		a.togglePlayback(b, a.movingItems(b))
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
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.prefs = true
	}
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
	if a.viewer != nil || a.palette.Open || a.prefs || c.FocusTakesText() {
		return
	}
	if c.Shortcut(0, ui.KeyP) {
		a.run("slideshow")
	}
}
