package main

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const drawerPad = 12

// drawer is the library at the right of the wall: the media of a part of
// it, to drag onto the wall, or double-click to put in the middle of the
// view.
func (a *app) drawer(c *ui.Context, k colors, b *Board) {
	s := a.set()
	bar := c.TitleBar()
	w := float32(s.DrawerW)
	on := map[string]bool{}
	for _, p := range b.Items {
		on[p.MediaID] = true
	}
	panel := ui.Column(c.Key("drawer")).Width(w).Shrink(0).Background(k.panel).BorderWidth(0, 0, 0, 1).BorderColor(k.line)
	panel.Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0, X: 40}, Exit: &ui.Motion{Opacity: 0, X: 40}, Animation: &ui.Snappy})
	panel.Children(func() {
		// The edge that resizes the drawer.
		edge := ui.Box(c.Key("drawer-edge")).Absolute().Top(0).Bottom(0).Left(-3).Width(6).Cursor(ui.CursorResizeEW).ZIndex(5)
		if dx, _, ok := edge.Dragged(); ok {
			s.DrawerW = float64(clamp(w-dx, 220, 640))
		}
		if _, _, ended := edge.DragEnded(); ended {
			a.store.save()
		}
		title, ic := a.title()
		ui.Row(c).Height(max(bar.Height, 52)).Shrink(0).Padding(0, bar.Right+10, 0, 14).Gap(8).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Icon(c, ic).Size(15, 15).TextColor(k.muted)
			src := ui.ButtonBase(c.Key("drawer-src")).Gap(4).AlignItems(ui.Center).Label("Library source").MinWidth(0).Shrink(1)
			src.Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(650).SingleLine()
				ui.Text(c, "▾").FontSize(10).TextColor(k.faint)
			})
			src.Menu(func(mn *ui.Menu) {
				for _, it := range []struct {
					s source
					n string
				}{{source{srcAll, ""}, "All Media"}, {source{srcPhotos, ""}, "Photos"}, {source{srcVideos, ""}, "Videos"}, {source{srcFavorites, ""}, "Favorites"}} {
					if mn.Item(it.n).Checked(a.src == it.s).Chosen() {
						a.goTo(it.s)
					}
				}
				if len(a.store.Roots) > 0 {
					mn.Separator()
				}
				for _, r := range a.store.Roots {
					s := source{srcFolder, r}
					if mn.Item(baseName(r)).Checked(a.src == s).Chosen() {
						a.goTo(s)
					}
				}
				mn.Separator()
				if mn.Item("Add Folder…").Chosen() {
					a.chooseFolders()
				}
			})
			ui.Spacer(c)
			sm := a.iconButton(c, "drawer-sort", icShuffle, "Sort", false, k)
			sm.Menu(func(mn *ui.Menu) {
				for i, name := range sortNames {
					if mn.Item(name).Checked(s.Sort == Sort(i)).Chosen() {
						s.Sort = Sort(i)
						if Sort(i) == SortShuffle {
							a.shuffle++
						}
						a.store.save()
					}
				}
			})
			if a.iconButton(c, "drawer-close", icClose, "Close Library (⇧⌘L)", false, k).Clicked() {
				s.Drawer = false
				a.store.save()
			}
		})
		// Search, and what to do with all shown.
		ui.Row(c).Padding(0, drawerPad, 10, drawerPad).Gap(6).AlignItems(ui.Center).Children(func() {
			box := ui.Row(c.Key("search-box")).Grow(1).Height(30).Padding(0, 8).Gap(6).Radius(8).AlignItems(ui.Center).Background(k.hover)
			box.Children(func() {
				ui.Icon(c, icSearch).Size(14, 14).TextColor(k.faint)
				in := ui.TextInput(c.Key("search"), &a.query).Placeholder(fmt.Sprintf("Search %d", len(a.items))).Label("Search").FontSize(13).Grow(1).Bind(&a.search)
				in.Background(ui.Transparent).Border(0, ui.Transparent).Padding(0)
				if in.Shortcut(0, ui.KeyEscape) {
					a.query = ""
				}
			})
			more := a.iconButton(c, "drawer-more", icDots, "More", false, k)
			more.Menu(func(mn *ui.Menu) {
				ids := a.drawerIDs(on, false)
				if mn.Item(fmt.Sprintf("Add %s to Wall", plural(len(ids), "Item Not on It", "Items Not on It"))).Disabled(len(ids) == 0).Chosen() {
					a.place(b, ids, a.emptySpot(b))
					a.fitSoon(b)
				}
				if sel := a.selected(); len(sel) > 0 {
					if mn.Item(fmt.Sprintf("Add %d Selected to Wall", len(sel))).Chosen() {
						a.place(b, sel, a.viewCenter(b))
					}
					if mn.Item("Clear Selection").Chosen() {
						a.selection = map[string]bool{}
					}
				}
				mn.Separator()
				if mn.Item("Play Slideshow").Disabled(len(a.items) == 0).Chosen() {
					a.openViewer(a.items, 0, true)
				}
			})
		})
		if len(a.items) == 0 {
			a.drawerEmpty(c, k)
			return
		}
		a.drawerGrid(c, k, b, w, on)
		if n := len(a.selection); n > 0 {
			ui.Row(c).Padding(10, drawerPad).Gap(8).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(k.line).Children(func() {
				ui.Text(c, fmt.Sprintf("%d selected", n)).FontSize(12).TextColor(k.muted).Grow(1)
				if ui.Button(c, "Clear").Clicked() {
					a.selection = map[string]bool{}
				}
				if ui.PrimaryButton(c, "Add to Wall").Clicked() {
					a.place(b, a.selected(), a.viewCenter(b))
					a.selection = map[string]bool{}
				}
			})
		}
	})
}

// drawerIDs are the media shown, those not on the wall but if all.
func (a *app) drawerIDs(on map[string]bool, all bool) []string {
	var ids []string
	for _, m := range a.items {
		if all || !on[m.ID] {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// fitSoon fits the wall to its items as it builds next.
func (a *app) fitSoon(b *Board) {
	if cm := a.cams[b.ID]; cm != nil {
		cm.fitted = false
	}
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

func (a *app) drawerEmpty(c *ui.Context, k colors) {
	ui.Column(c).Grow(1).Center().Gap(10).Padding(24).Children(func() {
		switch {
		case a.query != "":
			ui.Text(c, "Nothing matches “"+a.query+"”").FontSize(14).FontWeight(600).TextAlign(ui.Center)
		case len(a.lib.order) == 0:
			ui.Box(c).Size(60, 60).Radius(18).Center().Background(k.accentSoft).Children(func() {
				ui.Icon(c, icFolderAd).Size(28, 28).TextColor(k.accent)
			})
			ui.Text(c, "Your library is empty").FontSize(15).FontWeight(650)
			ui.Text(c, "Add folders of photos and videos,\nthen drag them onto the wall.").FontSize(12).TextColor(k.muted).TextAlign(ui.Center).LineHeight(1.5)
			if ui.PrimaryButton(c, "Add Folder…").Clicked() {
				a.chooseFolders()
			}
			if ui.Button(c, "Add Files…").Clicked() {
				a.chooseFiles()
			}
		default:
			ui.Text(c, "Nothing here yet").FontSize(14).FontWeight(600)
		}
	})
}

// drawerGrid is the scrolling masonry of the drawer, which builds the
// tiles in view only.
func (a *app) drawerGrid(c *ui.Context, k colors, b *Board, w float32, on map[string]bool) {
	if a.scrollFor != a.src.id() {
		a.scrollFor = a.src.id()
		a.scroll.Y = 0
	}
	inner := max(w-2*drawerPad, 100)
	cols := 2
	if inner > 420 {
		cols = 3
	}
	key := fmt.Sprintf("%s|%.0f|%d", a.itemsKey, inner, cols)
	if key != a.layoutKey {
		a.layoutKey = key
		aspects := make([]float32, len(a.items))
		for i, m := range a.items {
			aspects[i] = m.Aspect()
		}
		const gap = 6
		a.rects, a.contentH = layoutMasonry(aspects, inner, (inner-gap*float32(cols-1))/float32(cols)+1, gap)
	}
	sc := ui.Scroll(c.Key("drawer-grid")).TrackScroll(&a.scroll).Grow(1).MinHeight(0)
	if bb := sc.Bounds(); bb.H > 0 {
		a.wallH = bb.H
	}
	viewH := a.wallH
	if viewH <= 0 {
		_, viewH = c.Size()
	}
	top, bottom := a.scroll.Y-viewH*0.5, a.scroll.Y+viewH*1.5
	sc.Children(func() {
		ui.Box(c).Width(w).Height(a.contentH + drawerPad + 24).PaddingX(drawerPad).Children(func() {
			ui.Box(c).Fill().Children(func() {
				for i, r := range a.rects {
					if i >= len(a.items) || !r.intersectsY(top, bottom) {
						continue
					}
					a.drawerTile(c, k, b, i, r, on[a.items[i].ID], r.intersectsY(a.scroll.Y, a.scroll.Y+viewH))
				}
			})
		})
	})
}

// drawerTile is a medium of the drawer.
func (a *app) drawerTile(c *ui.Context, k colors, b *Board, i int, r rect, onWall, visible bool) {
	m := a.items[i]
	selected := a.selection[m.ID]
	tile := ui.Box(c.Key(m.ID)).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(7).Clip().
		Background(placeholderColor(m.ID, k.dark)).Cursor(ui.CursorGrab).Label(m.Name)
	tile.Transition(ui.ElementTransition{Position: true, Size: true, Animation: &ui.Smooth, Enter: &ui.Motion{Opacity: 0}})
	hovered := tile.Hovered()
	tile.Drag(&dragMedia{ids: a.targets(m.ID)})
	var player *ui.VideoPlayer
	if m.Kind.moves() && visible && hovered {
		player = a.play.get(a, m)
	}
	tile.Children(func() {
		if bmp := a.pics.get(m, picSmall); bmp != nil {
			ui.Image(c.Key("pic"), bmp).Fill().Fit(ui.Cover).Transition(ui.ElementTransition{Match: picMatch{m.ID}})
		} else if a.pics.failed(m, picSmall) {
			ui.Column(c).Fill().Center().Children(func() {
				ui.Icon(c, icImage).Size(20, 20).TextColor(k.faint)
			})
		}
		if player != nil {
			ui.Video(c.Key("vid"), player).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
		}
		if m.Kind == KindVideo && m.Duration > 0 {
			ui.Text(c, clock(m.Duration)).FontSize(10).FontWeight(600).TextColor(ui.RGB(255, 255, 255)).
				Absolute().Bottom(5).Right(5).Padding(1, 5).Radius(4).Background(ui.RGBA(0, 0, 0, 0.55)).PassThrough()
		}
		if onWall {
			ui.Box(c).Absolute().Top(5).Right(5).Size(18, 18).Radius(9).Center().Background(ui.RGBA(0, 0, 0, 0.5)).PassThrough().
				Tooltip("On this wall").Children(func() {
				ui.Icon(c, icCheck).Size(11, 11).TextColor(ui.RGB(255, 255, 255))
			})
		}
		if hovered && !selected {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Border(1.5, k.accent.Alpha(0.6)).Radius(7).PassThrough()
		}
		if selected {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Border(3, k.accent).Radius(7).Background(k.accent.Alpha(0.15)).PassThrough()
		}
	})
	if tile.Clicked() {
		mods := tile.ClickModifiers()
		switch {
		case mods&ui.Shift != 0 && len(a.selection) > 0:
			from, to := min(a.anchor, i), max(a.anchor, i)
			for j := from; j <= to && j < len(a.items); j++ {
				a.selection[a.items[j].ID] = true
			}
		case mods&(ui.Cmd|ui.Ctrl) != 0 || len(a.selection) > 0:
			if selected {
				delete(a.selection, m.ID)
			} else {
				a.selection[m.ID] = true
			}
			a.anchor = i
		default:
			a.selection = map[string]bool{m.ID: true}
			a.anchor = i
		}
	}
	if tile.DoubleClicked() {
		a.selection = map[string]bool{}
		a.place(b, []string{m.ID}, a.viewCenter(b))
	}
	tile.ContextMenu(func(mn *ui.Menu) {
		ids := a.targets(m.ID)
		if mn.Item("Add to Wall").Chosen() {
			a.place(b, ids, a.viewCenter(b))
		}
		mn.Submenu("Add to", func(sm *ui.Menu) {
			for _, ob := range a.store.Boards {
				if ob.ID == b.ID {
					continue
				}
				if sm.Item(ob.Name).Chosen() {
					a.place(ob, ids, a.emptySpot(ob))
					a.toast(fmt.Sprintf("Added %s to %s", plural(len(ids), "item", "items"), ob.Name))
				}
			}
			if sm.Item("New Wall").Chosen() {
				nb := a.newBoard("")
				a.place(nb, ids, ui.Point{})
			}
		})
		if mn.Item("Open").Chosen() {
			a.openViewer(a.items, i, false)
		}
		mn.Separator()
		fav := "Favorite"
		if a.store.Favorites[m.ID] {
			fav = "Unfavorite"
		}
		if mn.Item(fav).Chosen() {
			a.toggleFavorite(ids...)
		}
		if mn.Item("Reveal in Finder").Chosen() {
			a.reveal(m)
		}
		if mn.Item("Open with Default App").Chosen() {
			a.openExternal(m)
		}
		if mn.Item("Copy Path").Chosen() {
			mygo.Clipboard.WriteText(m.Path)
		}
	})
}

// addToBoardMenu fills a menu of the walls to put media on.
func (a *app) addToBoardMenu(mn *ui.Menu, ids []string) {
	for _, b := range a.store.Boards {
		if mn.Item(b.Name).Chosen() {
			a.place(b, ids, a.emptySpot(b))
			a.toast(fmt.Sprintf("Added %s to %s", plural(len(ids), "item", "items"), b.Name))
		}
	}
	mn.Separator()
	if mn.Item("New Wall").Chosen() {
		nb := a.newBoard("")
		a.place(nb, ids, ui.Point{})
	}
}
