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
			bg: ui.Hex("#f7f7f5"), side: ui.Hex("#efefec"), panel: ui.Hex("#ffffff"), raised: ui.Hex("#ffffff"),
			hover: ui.RGBA(0, 0, 0, 0.055), line: ui.RGBA(0, 0, 0, 0.08), text: ui.Hex("#18181b"),
			muted: ui.Hex("#6b6b74"), faint: ui.Hex("#a1a1aa"), accent: ui.Hex("#4f5bd5"),
			accentSoft: ui.RGBA(79, 91, 213, 0.12), scrim: ui.RGBA(250, 250, 248, 0.97),
		}
	}
	return colors{
		bg: ui.Hex("#0c0c0e"), side: ui.Hex("#121215"), panel: ui.Hex("#17171b"), raised: ui.Hex("#1e1e23"),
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

// view builds the window.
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
			a.toolbar(c, k)
			a.main(c, k)
		})
	})

	if a.dropHover {
		a.dropOverlay(c, k)
	}
	if a.viewer != nil {
		a.viewerView(c, k)
	}
	a.commandPalette(c)
	if a.play.sweep() {
		c.After(700 * time.Millisecond)
	}
}

// main is the area under the toolbar.
func (a *app) main(c *ui.Context, k colors) {
	if len(a.lib.order) == 0 && a.board() == nil {
		a.emptyState(c, k, true)
		return
	}
	switch a.layout() {
	case LayoutCanvas:
		a.canvasView(c, k)
	case LayoutLive:
		if len(a.items) == 0 {
			a.emptyState(c, k, false)
			return
		}
		a.liveView(c, k)
	default:
		if len(a.items) == 0 {
			a.emptyState(c, k, false)
			return
		}
		a.wallView(c, k)
	}
}

// ---- Sidebar ----

func (a *app) sidebar(c *ui.Context, k colors) {
	bar := c.TitleBar()
	all, photos, videos, favs, roots := a.counts()
	ui.Column(c).Width(236).Shrink(0).Background(k.side).BorderWidth(0, 1, 0, 0).BorderColor(k.line).Children(func() {
		// The title bar's room, with the traffic lights.
		ui.Row(c).Height(max(bar.Bottom+10, 44)).Shrink(0).DragWindow()
		ui.Scroll(c.Key("side")).Grow(1).PaddingX(10).PaddingBottom(12).DragWindow().Children(func() {
			ui.Row(c).Gap(9).Padding(2, 8, 14, 8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icLogo).Size(20, 20).TextColor(k.accent)
				ui.Text(c, "Muro").FontSize(17).FontWeight(650).LetterSpacing(-0.2)
			})
			a.sideHeader(c, k, "Library", nil)
			a.sideItem(c, k, source{srcAll, ""}, icAll, "All Media", all)
			a.sideItem(c, k, source{srcPhotos, ""}, icImage, "Photos", photos)
			a.sideItem(c, k, source{srcVideos, ""}, icFilm, "Videos", videos)
			a.sideItem(c, k, source{srcFavorites, ""}, icHeart, "Favorites", favs)

			ui.Box(c).Height(14)
			a.sideHeader(c, k, "Folders", func() { a.chooseFolders() })
			if len(a.store.Roots) == 0 {
				ui.Text(c, "Add a folder to begin").FontSize(12).TextColor(k.faint).Padding(4, 10)
			}
			for _, r := range a.store.Roots {
				row := a.sideItem(c, k, source{srcFolder, r}, icFolder, filepath.Base(r), roots[r])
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

			ui.Box(c).Height(14)
			a.sideHeader(c, k, "Walls", func() {
				b := a.newBoard("", a.selected())
				a.goTo(source{srcBoard, b.ID})
				a.renaming, a.draftName = b.ID, b.Name
			})
			if len(a.store.Boards) == 0 {
				ui.Text(c, "Compose walls of anything").FontSize(12).TextColor(k.faint).Padding(4, 10)
			}
			for _, b := range a.store.Boards {
				a.boardItem(c, k, b)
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

func (a *app) sideItem(c *ui.Context, k colors, s source, ic *ui.SVG, label string, n int) ui.Element {
	on := a.src == s
	row := ui.ButtonBase(c.Key(s.id())).Padding(6, 10).Radius(7).Gap(10).Label(label).AlignItems(ui.Stretch).Justify(ui.Start)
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
	if row.Clicked() {
		a.goTo(s)
	}
	// Media dragged from the wall onto a wall go onto it.
	if s.kind == srcBoard {
		if d, ok := ui.Drop[*dragMedia](row); ok {
			if b := a.store.board(s.key); b != nil {
				for _, id := range d.ids {
					a.addToBoard(b, id, nil)
				}
				a.toast(fmt.Sprintf("Added %s to %s", plural(len(d.ids), "item", "items"), b.Name))
			}
		}
		if _, ok := ui.DragOver[*dragMedia](row); ok {
			row.Background(k.accentSoft).Border(1, k.accent)
		}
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

// dragMedia is media dragged within the window.
type dragMedia struct{ ids []string }

func (a *app) boardItem(c *ui.Context, k colors, b *Board) {
	if a.renaming == b.ID {
		in := ui.TextInput(c.Key("rename-"+b.ID), &a.draftName).FontSize(13).AutoFocus().Margin(1, 0)
		done := in.Submitted() || in.FocusLeft()
		if done {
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
	row := a.sideItem(c, k, source{srcBoard, b.ID}, icBoard, b.Name, len(b.Items))
	if row.DoubleClicked() {
		a.renaming, a.draftName = b.ID, b.Name
	}
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("Rename").Chosen() {
			a.renaming, a.draftName = b.ID, b.Name
		}
		if m.Item("Play Slideshow").Chosen() {
			var list []*Media
			for _, it := range b.Items {
				if md := a.lib.get(it.MediaID); md != nil {
					list = append(list, md)
				}
			}
			a.openViewer(list, 0, true)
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

func (a *app) toolbar(c *ui.Context, k colors) {
	bar := c.TitleBar()
	left := float32(14)
	if !a.set().Sidebar {
		left = bar.Left + 8
	}
	title, ic := a.title()
	ui.Row(c).Height(max(bar.Height, 52)).Shrink(0).Padding(0, bar.Right+12, 0, left).Gap(6).AlignItems(ui.Center).DragWindow().Children(func() {
		if a.iconButton(c, "sidebar", icSidebar, "Toggle Sidebar (⌘\\)", false, k).Clicked() {
			a.store.Settings.Sidebar = !a.store.Settings.Sidebar
			a.store.save()
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).MarginLeft(4).MinWidth(0).Shrink(1).Children(func() {
			ui.Icon(c, ic).Size(16, 16).TextColor(k.muted)
			ui.Text(c, title).FontSize(15).FontWeight(650).SingleLine()
			sub := plural(len(a.items), "item", "items")
			if n := len(a.selection); n > 0 {
				sub = fmt.Sprintf("%d selected", n)
			}
			ui.Text(c, sub).FontSize(12).TextColor(k.faint).SingleLine().Shrink(0)
		})
		ui.Spacer(c)
		if len(a.selection) > 0 {
			a.selectionBar(c, k)
		}
		a.searchBox(c, k)
		a.layoutSwitch(c, k)
		a.sortMenu(c, k)
		a.settingsButton(c, k)
		if a.iconButton(c, "slideshow", icPresent, "Play Slideshow (P)", false, k).Clicked() {
			a.openViewer(a.items, 0, true)
		}
	})
}

func (a *app) searchBox(c *ui.Context, k colors) {
	box := ui.Row(c.Key("search-box")).Width(190).Height(30).Padding(0, 8).Gap(6).Radius(8).AlignItems(ui.Center).Background(k.hover)
	box.Children(func() {
		ui.Icon(c, icSearch).Size(14, 14).TextColor(k.faint)
		in := ui.TextInput(c.Key("search"), &a.query).Placeholder("Search").Label("Search").FontSize(13).Grow(1).Bind(&a.search)
		in.Background(ui.Transparent).Border(0, ui.Transparent).Padding(0)
		if in.Shortcut(0, ui.KeyEscape) {
			a.query = ""
		}
	})
}

func (a *app) layoutSwitch(c *ui.Context, k colors) {
	cur := a.layout()
	ui.Row(c).Padding(2).Gap(1).Radius(9).Background(k.hover).Children(func() {
		for i, ic := range layoutIcons {
			l := Layout(i)
			if l == LayoutCanvas && a.board() == nil {
				continue
			}
			on := l == cur
			tip := fmt.Sprintf("%s (%d)", l, i+1)
			b := ui.ButtonBase(c.Key("layout-"+l.String())).Padding(5, 7).Radius(7).Label(l.String()).Tooltip(tip)
			if on {
				b.Background(k.raised).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.25))
			} else if b.Hovered() {
				b.Background(k.hover)
			}
			b.Transition(ui.ElementTransition{Colors: true, Shadows: true, Duration: 140 * time.Millisecond})
			b.Children(func() {
				col := k.muted
				if on {
					col = k.text
				}
				ui.Icon(c, ic).Size(16, 16).TextColor(col)
			})
			if b.Clicked() {
				a.setLayout(l)
			}
		}
	})
}

func (a *app) sortMenu(c *ui.Context, k colors) {
	b := a.iconButton(c, "sort", icShuffle, "Sort", false, k)
	b.Menu(func(m *ui.Menu) {
		for i, name := range sortNames {
			if m.Item(name).Checked(a.set().Sort == Sort(i)).Chosen() {
				a.store.Settings.Sort = Sort(i)
				if Sort(i) == SortShuffle {
					a.shuffle++
				}
				a.store.save()
			}
		}
	})
}

func (a *app) settingsButton(c *ui.Context, k colors) {
	b := a.iconButton(c, "settings", icSliders, "View Options", a.settings, k)
	if b.Clicked() {
		a.settings = !a.settings
	}
	ui.Popover(c, b, &a.settings, func() {
		s := &a.store.Settings
		changed := false
		ui.Column(c).Width(260).Padding(14).Gap(12).Children(func() {
			ui.Text(c, "View Options").FontWeight(650).FontSize(13)
			slider := func(label string, v *float64, lo, hi float64, unit string) {
				ui.Column(c).Gap(4).Children(func() {
					ui.Row(c).Children(func() {
						ui.Text(c, label).FontSize(12).TextColor(k.muted).Grow(1)
						ui.Text(c, fmt.Sprintf("%.0f%s", *v, unit)).FontSize(12).TextColor(k.faint)
					})
					if ui.Slider(c.Key(label), v, lo, hi).Label(label).Changed() {
						changed = true
					}
				})
			}
			slider("Tile Size", &s.Density, 120, 520, "")
			slider("Spacing", &s.Gap, 0, 24, "")
			slider("Corners", &s.Radius, 0, 24, "")
			slider("Slideshow", &s.Interval, 2, 15, "s")
			toggle := func(label string, v *bool) {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(12).Grow(1)
					if ui.Switch(c.Key(label), v).Label(label).Changed() {
						changed = true
					}
				})
			}
			toggle("Captions", &s.Captions)
			toggle("Preview videos on hover", &s.HoverPlay)
			toggle("Play every video in view", &s.AutoPlay)
			toggle("Ken Burns in slideshows", &s.KenBurns)
			toggle("Light appearance", &s.Light)
		})
		if changed {
			a.store.save()
		}
	})
}

func (a *app) selectionBar(c *ui.Context, k colors) {
	ids := a.selected()
	ui.Row(c).Gap(2).Padding(2).Radius(9).Background(k.accentSoft).MarginRight(6).Children(func() {
		if a.iconButton(c, "sel-fav", icHeart, "Favorite (F)", false, k).Clicked() {
			a.toggleFavorite(ids...)
		}
		add := a.iconButton(c, "sel-board", icBoard, "Add to Wall", false, k)
		add.Menu(func(m *ui.Menu) { a.addToBoardMenu(m, ids) })
		if b := a.board(); b != nil {
			if a.iconButton(c, "sel-remove", icTrash, "Remove from Wall (⌫)", false, k).Clicked() {
				a.removeFromBoard(b, ids...)
				a.selection = map[string]bool{}
			}
		}
		if a.iconButton(c, "sel-clear", icClose, "Clear Selection (Esc)", false, k).Clicked() {
			a.selection = map[string]bool{}
		}
	})
}

// addToBoardMenu fills a menu of the walls to put media on.
func (a *app) addToBoardMenu(m *ui.Menu, ids []string) {
	for _, b := range a.store.Boards {
		if a.src.kind == srcBoard && a.src.key == b.ID {
			continue
		}
		if m.Item(b.Name).Chosen() {
			for _, id := range ids {
				a.addToBoard(b, id, nil)
			}
			a.toast(fmt.Sprintf("Added %s to %s", plural(len(ids), "item", "items"), b.Name))
		}
	}
	if len(a.store.Boards) > 0 {
		m.Separator()
	}
	if m.Item("New Wall…").Chosen() {
		b := a.newBoard("", ids)
		a.renaming, a.draftName = b.ID, b.Name
		a.toast(fmt.Sprintf("Created %s with %s", b.Name, plural(len(ids), "item", "items")))
	}
}

// ---- Empty states and overlays ----

func (a *app) emptyState(c *ui.Context, k colors, library bool) {
	ui.Column(c).Grow(1).Center().Gap(14).Padding(40).Children(func() {
		ui.Box(c).Size(84, 84).Radius(24).Center().Background(k.accentSoft).Children(func() {
			ui.Icon(c, icLogo).Size(40, 40).TextColor(k.accent)
		})
		switch {
		case library:
			ui.Text(c, "Your wall is empty").FontSize(22).FontWeight(650)
			ui.Text(c, "Drop photos, videos or folders anywhere in this window,\nor add a folder to build your library.").TextColor(k.muted).TextAlign(ui.Center).LineHeight(1.5)
			ui.Row(c).Gap(10).MarginTop(8).Children(func() {
				if ui.PrimaryButton(c, "Add Folder…").Clicked() {
					a.chooseFolders()
				}
				if ui.Button(c, "Add Files…").Clicked() {
					a.chooseFiles()
				}
			})
		case a.board() != nil:
			ui.Text(c, "An empty wall").FontSize(20).FontWeight(650)
			ui.Text(c, "Drag media from your library onto this wall in the sidebar,\nor drop files here.").TextColor(k.muted).TextAlign(ui.Center).LineHeight(1.5)
		case a.query != "":
			ui.Text(c, "Nothing matches “"+a.query+"”").FontSize(18).FontWeight(600)
		default:
			ui.Text(c, "Nothing here yet").FontSize(18).FontWeight(600)
		}
	})
}

func (a *app) dropOverlay(c *ui.Context, k colors) {
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(18).PassThrough().Children(func() {
			ui.Column(c).Fill().Radius(18).Border(2, k.accent).Background(k.accent.Alpha(0.08)).Center().Gap(10).PassThrough().
				Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0, Scale: 0.98}}).
				Children(func() {
					ui.Icon(c, icPlus).Size(36, 36).TextColor(k.accent)
					msg := "Drop to add to your library"
					if b := a.board(); b != nil {
						msg = "Drop to pin on " + b.Name
					}
					ui.Text(c, msg).FontSize(16).FontWeight(600).TextColor(k.accent)
				})
		})
	})
}

// ---- Commands ----

func (a *app) commands() []command.Item {
	items := []command.Item{
		{ID: "add-folder", Title: "Add Folder…", Keywords: "open import library", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyO}},
		{ID: "add-files", Title: "Add Files…", Keywords: "open import photos videos"},
		{ID: "new-wall", Title: "New Wall", Keywords: "board create moodboard", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyN}},
		{ID: "slideshow", Title: "Play Slideshow", Keywords: "present play", Shortcut: command.Shortcut{Key: ui.KeyP}},
		{ID: "shuffle", Title: "Shuffle", Keywords: "random sort"},
		{ID: "sidebar", Title: "Toggle Sidebar", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}},
		{ID: "theme", Title: "Toggle Light / Dark", Keywords: "appearance theme"},
		{ID: "captions", Title: "Toggle Captions", Keywords: "names labels"},
		{ID: "autoplay", Title: "Toggle Play Every Video", Keywords: "autoplay live"},
		{ID: "fullscreen", Title: "Toggle Full Screen", Shortcut: command.Shortcut{Mods: ui.Cmd | ui.Ctrl, Key: ui.KeyF}},
		{ID: "rescan", Title: "Rescan Library", Keywords: "refresh reload"},
		{ID: "select-all", Title: "Select All", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyA}},
		{ID: "go-all", Title: "Go to All Media", Keywords: "library"},
		{ID: "go-photos", Title: "Go to Photos"},
		{ID: "go-videos", Title: "Go to Videos"},
		{ID: "go-favs", Title: "Go to Favorites"},
	}
	for i, n := range layoutNames {
		if Layout(i) == LayoutCanvas && a.board() == nil {
			continue
		}
		items = append(items, command.Item{ID: "layout-" + n, Title: n + " Layout", Keywords: "view arrange", Shortcut: command.Shortcut{Key: ui.Key1 + ui.Key(i)}})
	}
	for _, b := range a.store.Boards {
		items = append(items, command.Item{ID: "board-" + b.ID, Title: b.Name, Detail: "Wall · " + plural(len(b.Items), "item", "items"), Keywords: "wall board go"})
	}
	for _, r := range a.store.Roots {
		items = append(items, command.Item{ID: "folder-" + r, Title: filepath.Base(r), Detail: r, Keywords: "folder go"})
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
	switch id {
	case "add-folder":
		a.chooseFolders()
	case "add-files":
		a.chooseFiles()
	case "new-wall":
		b := a.newBoard("", a.selected())
		a.goTo(source{srcBoard, b.ID})
		a.renaming, a.draftName = b.ID, b.Name
	case "slideshow":
		a.openViewer(a.items, 0, true)
	case "shuffle":
		s.Sort = SortShuffle
		a.shuffle++
	case "sidebar":
		s.Sidebar = !s.Sidebar
	case "theme":
		s.Light = !s.Light
	case "captions":
		s.Captions = !s.Captions
	case "autoplay":
		s.AutoPlay = !s.AutoPlay
	case "fullscreen":
		a.win.ToggleFullScreen()
	case "rescan":
		a.rescan()
	case "select-all":
		for _, m := range a.items {
			a.selection[m.ID] = true
		}
	case "go-all":
		a.goTo(source{srcAll, ""})
	case "go-photos":
		a.goTo(source{srcPhotos, ""})
	case "go-videos":
		a.goTo(source{srcVideos, ""})
	case "go-favs":
		a.goTo(source{srcFavorites, ""})
	default:
		switch {
		case len(id) > 7 && id[:7] == "layout-":
			for i, n := range layoutNames {
				if n == id[7:] {
					a.setLayout(Layout(i))
				}
			}
		case len(id) > 6 && id[:6] == "board-":
			a.goTo(source{srcBoard, id[6:]})
		case len(id) > 7 && id[:7] == "folder-":
			a.goTo(source{srcFolder, id[7:]})
		}
	}
	a.store.save()
}

// shortcuts of the window, while no viewer or field takes the keys.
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
	if c.Shortcut(ui.Cmd|ui.Ctrl, ui.KeyF) {
		a.win.ToggleFullScreen()
	}
	if c.Shortcut(ui.Cmd, ui.KeyF) {
		a.search.Focus()
	}
	if a.viewer != nil || a.palette.Open || c.FocusTakesText() {
		return
	}
	for i := range layoutNames {
		if c.Shortcut(0, ui.Key1+ui.Key(i)) {
			l := Layout(i)
			if l != LayoutCanvas || a.board() != nil {
				a.setLayout(l)
			}
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyA) {
		a.run("select-all")
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.selection = map[string]bool{}
		a.canvasSel = ""
	}
	if c.Shortcut(0, ui.KeyP) {
		a.openViewer(a.items, 0, true)
	}
	if c.Shortcut(ui.Cmd, ui.KeyEqual) || c.Shortcut(0, ui.KeyEqual) {
		a.store.Settings.Density = min(520, a.store.Settings.Density*1.15)
		a.store.save()
	}
	if c.Shortcut(ui.Cmd, ui.KeyMinus) || c.Shortcut(0, ui.KeyMinus) {
		a.store.Settings.Density = max(120, a.store.Settings.Density/1.15)
		a.store.save()
	}
	hovered := a.lib.get(a.hoverID)
	if c.Shortcut(0, ui.KeySpace) || c.Shortcut(0, ui.KeyEnter) {
		if hovered != nil {
			a.openViewer(a.items, a.indexOf(hovered.ID), false)
		} else if ids := a.selected(); len(ids) > 0 {
			a.openViewer(a.items, a.indexOf(ids[0]), false)
		}
	}
	if c.Shortcut(0, ui.KeyF) {
		if ids := a.selected(); len(ids) > 0 {
			a.toggleFavorite(ids...)
		} else if hovered != nil {
			a.toggleFavorite(hovered.ID)
		}
	}
	if b := a.board(); b != nil && (c.Shortcut(0, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete)) {
		ids := a.selected()
		if a.canvasSel != "" {
			ids = append(ids, a.canvasSel)
		}
		if len(ids) > 0 {
			a.removeFromBoard(b, ids...)
			a.selection = map[string]bool{}
			a.canvasSel = ""
		}
	}
}

func (a *app) indexOf(id string) int {
	for i, m := range a.items {
		if m.ID == id {
			return i
		}
	}
	return 0
}
