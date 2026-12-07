package main

import (
	"fmt"

	msg "github.com/vaakian/muro/locales"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const drawerPad = 12

// drawer is the library at the right of the wall: the media of a part of
// it, to drag onto the wall, or double-click to put in the middle of the
// view.
func (a *app) drawer() {
	bar := a.c.TitleBar()
	st := &a.store.Settings
	ui.Column().Style(s.NoShrink(true), s.Background(pal.panel), s.BorderWidth(0, 0, 0, 1), s.BorderColor(pal.line),
		s.Width(a.num(func() float32 { return float32(st.DrawerW) })),
		s.Enter(s.Opacity(0), s.X(40)), s.Exit(s.Opacity(0), s.X(40)),
		ui.Animate(&ui.Transition{Opacity: true, Pose: true, Colors: true, Animation: ui.Snappy})).Children(func() {
		// The edge that resizes the drawer.
		var from, w0 float32
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(-3), s.Width(6), s.Cursor(s.CursorResizeEW), s.ZIndex(5)).
			OnPointer(act(a, func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					from, w0 = ev.Window.X, float32(st.DrawerW)
				case ui.PointerMove:
					st.DrawerW = float64(clamp(w0-(ev.Window.X-from), 220, 640))
				case ui.PointerRelease, ui.PointerCancel:
					a.store.save()
				}
			}))
		ui.Row().DragWindow().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center), s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(s.Height(max(b.Height, 52)), s.Padding(0, b.Right+10, 0, 14))
		})).Children(func() {
			ui.Icon(func() *ui.SVG { a.r(); _, ic := a.title(); return ic }).Style(s.Width(15), s.Height(15), s.TextColor(pal.muted), s.NoShrink(true))
			ui.ButtonBase().Label(msg.LibrarySource()).
				Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center), s.MinWidth(0), s.Shrink(1)).
				Menu(a.sourceMenu).
				Children(func() {
					ui.Text(a.str(func() string { t, _ := a.title(); return t })).Style(s.FontSize(14), s.FontWeight(650), s.SingleLine(true))
					ui.Text("▾").Style(s.FontSize(10), s.TextColor(pal.faint))
				})
			ui.Spacer()
			a.iconButton(icShuffle, msg.Sort(), nil).Menu(func(mn *ui.Menu) {
				for i, so := range sorts {
					mn.Item(so.name()).Checked(st.Sort == Sort(i)).OnClick(a.do(func() {
						st.Sort = Sort(i)
						if Sort(i) == SortShuffle {
							a.shuffle++
						}
						a.store.save()
					}))
				}
			})
			a.iconButton(icClose, tip(msg.CloseLibrary(), "⇧⌘L"), nil).OnClick(a.do(func() {
				st.Drawer = false
				a.store.save()
			}))
		})
		// Search, and what to do with all shown.
		ui.Row().Style(s.Padding(0, drawerPad, 10, drawerPad), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Height(30), s.Padding(0, 8), s.Gap(6), s.Radius(8), s.Align(s.Center), s.Background(pal.hover)).Children(func() {
				ui.Icon(icSearch).Style(s.Width(14), s.Height(14), s.TextColor(pal.faint), s.NoShrink(true))
				ui.TextInput(a.queryIn).
					Placeholder(a.str(func() string { return msg.SearchCount(len(a.shownItems())) })).
					OnChange(a.do(func() { a.query = a.queryIn.Peek() })).
					Label(msg.Search()).
					Style(s.FontSize(13), s.Grow(1), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0)).
					Ref(&a.search).
					OnShortcut(0, ui.KeyEscape, a.do(func() { a.setQuery("") }))
			})
			a.iconButton(icDots, msg.More(), nil).Menu(func(mn *ui.Menu) {
				b := a.board()
				ids := a.drawerIDs(a.onWall(), false)
				mn.Item(msg.AddNotOnWall(len(ids))).Disabled(len(ids) == 0).OnClick(a.do(func() {
					a.place(b, ids, a.emptySpot(b))
					a.fitSoon(b)
				}))
				if sel := a.selected(); len(sel) > 0 {
					mn.Item(msg.AddSelectedToWall(len(sel))).OnClick(a.do(func() { a.place(b, sel, a.viewCenter(b)) }))
					mn.Item(msg.ClearSelection()).OnClick(a.do(func() { a.selection = map[string]bool{} }))
				}
				mn.Separator()
				items := a.shownItems()
				mn.Item(msg.PlaySlideshow()).Disabled(len(items) == 0).OnClick(a.do(func() { a.openViewer(items, 0, true) }))
			})
		})
		a.show(func() bool { return len(a.shownItems()) == 0 }, a.drawerEmpty, func() {
			a.drawerGrid()
			a.show(func() bool { return len(a.selection) > 0 }, func() {
				ui.Row().Style(s.Padding(10, drawerPad), s.Gap(8), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.line), s.NoShrink(true)).Children(func() {
					ui.Text(a.str(func() string { return msg.ArrangeSelected(len(a.selection)) })).Style(s.FontSize(12), s.TextColor(pal.muted), s.Grow(1))
					ui.Button(msg.Clear()).OnClick(a.do(func() { a.selection = map[string]bool{} }))
					ui.PrimaryButton(msg.AddToWall()).OnClick(a.do(func() {
						b := a.board()
						a.place(b, a.selected(), a.viewCenter(b))
						a.selection = map[string]bool{}
					}))
				})
			})
		})
	})
}

// sourceMenu chooses the part of the library the drawer shows.
func (a *app) sourceMenu(mn *ui.Menu) {
	for _, it := range librarySources() {
		mn.Item(it.label).Checked(a.src == it.src).OnClick(a.do(func() { a.goTo(it.src) }))
	}
	if len(a.store.Roots) > 0 {
		mn.Separator()
	}
	for _, r := range a.store.Roots {
		src := source{srcFolder, r}
		mn.Item(baseName(r)).Checked(a.src == src).OnClick(a.do(func() { a.goTo(src) }))
	}
	mn.Separator()
	mn.Item(msg.AddFolder()).OnClick(a.chooseFolders)
}

// shownItems are the media the drawer shows, derived again when what they
// come from changed.
func (a *app) shownItems() []*Media {
	a.refreshItems()
	return a.items
}

// onWall is the media on the wall shown, once per change of the state.
func (a *app) onWall() map[string]bool {
	if a.onWallAt == a.rev.Peek() && a.onWallOf != nil {
		return a.onWallOf
	}
	on := map[string]bool{}
	for _, p := range a.board().Items {
		on[p.MediaID] = true
	}
	a.onWallAt, a.onWallOf = a.rev.Peek(), on
	return on
}

// drawerIDs are the media shown, those not on the wall but if all.
func (a *app) drawerIDs(on map[string]bool, all bool) []string {
	var ids []string
	for _, m := range a.shownItems() {
		if all || !on[m.ID] {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// fitSoon fits the wall to its items.
func (a *app) fitSoon(b *Board) {
	cm := a.cams[b.ID]
	if cm == nil {
		return
	}
	if sb := a.cv.stageBounds; sb.W > 0 && b.ID == a.set().LastBoard {
		a.flyFit(b, cm, nil)
		return
	}
	cm.fitted = false
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

func (a *app) drawerEmpty() {
	const (
		nothingMatches = iota
		emptyLibrary
		nothingHere
	)
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24)).Children(func() {
		rebuild(a, func() int {
			switch {
			case a.query != "":
				return nothingMatches
			case len(a.lib.order) == 0:
				return emptyLibrary
			}
			return nothingHere
		}, func(k int) {
			switch k {
			case nothingMatches:
				ui.Text(a.str(func() string { return msg.NothingMatches(a.query) })).Style(s.FontSize(14), s.FontWeight(600), s.TextAlign(s.Center))
			case emptyLibrary:
				ui.Box().Style(s.Width(60), s.Height(60), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Background(pal.accentSoft)).Children(func() {
					ui.Icon(icFolderAd).Style(s.Width(28), s.Height(28), s.TextColor(pal.accent))
				})
				ui.Text(msg.LibraryEmptyTitle()).Style(s.FontSize(15), s.FontWeight(650))
				ui.Text(msg.LibraryEmptyHint()).Style(s.FontSize(12), s.TextColor(pal.muted), s.TextAlign(s.Center), s.LineHeight(1.5))
				ui.PrimaryButton(msg.AddFolder()).OnClick(a.chooseFolders)
				ui.Button(msg.AddFiles()).OnClick(a.chooseFiles)
			default:
				ui.Text(msg.NothingHere()).Style(s.FontSize(14), s.FontWeight(600))
			}
		})
	})
}

// drawerLayout lays the drawer's media out in a masonry, again when they
// or the drawer's width changed.
func (a *app) drawerLayout() {
	items := a.shownItems()
	inner := max(float32(a.set().DrawerW)-2*drawerPad, 100)
	cols := 2
	if inner > 420 {
		cols = 3
	}
	key := fmt.Sprintf("%s|%.0f|%d", a.itemsKey, inner, cols)
	if key == a.layoutKey {
		return
	}
	a.layoutKey = key
	aspects := make([]float32, len(items))
	a.itemIndex = make(map[string]int, len(items))
	for i, m := range items {
		aspects[i] = m.Aspect()
		a.itemIndex[m.ID] = i
	}
	const gap = 6
	a.rects, a.contentH = layoutMasonry(aspects, inner, (inner-gap*float32(cols-1))/float32(cols)+1, gap)
}

// drawerGrid is the scrolling masonry of the drawer, which makes the
// tiles in view only.
func (a *app) drawerGrid() {
	sc := ui.ScrollView().TrackScroll(a.scroll).Style(s.Grow(1), s.MinHeight(0))
	view := sc.Size()
	sc.Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.PaddingX(drawerPad), s.NoShrink(true),
			s.Height(a.num(func() float32 { a.drawerLayout(); return a.contentH + drawerPad + 24 }))).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.For(func() []string {
					a.r()
					a.drawerLayout()
					items := a.shownItems()
					viewH := view.Get().Height
					if viewH <= 0 {
						viewH = 900
					}
					y := a.scroll.Y()
					top, bottom := y-viewH*0.5, y+viewH*1.5
					var ids []string
					for i, r := range a.rects {
						if i < len(items) && r.intersectsY(top, bottom) {
							ids = append(ids, items[i].ID)
						}
					}
					return ids
				}, func(id string) string { return id }, a.drawerTile)
			})
		})
	})
}

// drawerTile is a medium of the drawer.
func (a *app) drawerTile(id string) {
	m := a.lib.get(id)
	if m == nil {
		return
	}
	selected := a.is(func() bool { return a.selection[id] })
	hovered := a.is(func() bool { return a.hoverID == id })
	tile := ui.Box().Label(m.Name).DragFrom(func() any { return &dragMedia{ids: a.targets(id)} }).
		Style(s.Radius(7), s.Overflow(s.Clip), s.Background(placeholderColor(m.ID)), s.Cursor(s.CursorGrab),
			s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Position: true, Size: true, Opacity: true}),
			a.dyn(func() s.Attr {
				i, ok := a.itemIndex[id]
				if !ok || i >= len(a.rects) {
					return s.Attr{}
				}
				r := a.rects[i]
				return s.Of(s.Position(s.Absolute), s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H))
			}))
	tile.OnHover(func(in bool) {
		if in {
			a.hoverID = id
		} else if a.hoverID == id {
			a.hoverID = ""
		}
		a.dirty()
	})
	tile.OnClick(a.do(func() {
		i := a.itemIndex[id]
		items := a.shownItems()
		mods := a.c.Modifiers()
		switch {
		case mods&ui.Shift != 0 && len(a.selection) > 0:
			from, to := min(a.anchor, i), max(a.anchor, i)
			for j := from; j <= to && j < len(items); j++ {
				a.selection[items[j].ID] = true
			}
		case mods&(ui.Cmd|ui.Ctrl) != 0 || len(a.selection) > 0:
			if a.selection[id] {
				delete(a.selection, id)
			} else {
				a.selection[id] = true
			}
			a.anchor = i
		default:
			a.selection = map[string]bool{id: true}
			a.anchor = i
		}
	}))
	tile.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
			b := a.board()
			a.selection = map[string]bool{}
			a.place(b, []string{id}, a.viewCenter(b))
			a.dirty()
		}
	})
	tile.ContextMenu(func(mn *ui.Menu) { a.tileMenu(mn, m) })
	tile.Children(func() {
		ui.Image(func() ui.ImageSource {
			a.r()
			if bmp := a.pics.get(m, picSmall); bmp != nil {
				return bmp
			}
			return nil
		}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), ui.Animate(&ui.Transition{Colors: true, Match: picMatch{m.ID}}))
		a.show(func() bool { return a.pics.failed(m, picSmall) }, func() {
			ui.Column().Style(absFill, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icImage).Style(s.Width(20), s.Height(20), s.TextColor(pal.faint))
			})
		})
		if m.Kind.moves() {
			// A video or GIF plays while the pointer is over it.
			rebuild(a, func() *ui.VideoPlayer {
				if a.hoverID != id {
					return nil
				}
				return a.play.get(a, m.ID, m)
			}, func(p *ui.VideoPlayer) {
				if p != nil {
					ui.Video(p).Fit(ui.Cover).Style(absFill)
				}
			})
		}
		if m.Kind == KindVideo && m.Duration > 0 {
			ui.Text(clock(m.Duration)).PassThrough(true).
				Style(s.FontSize(10), s.FontWeight(600), s.TextColor(white), s.Position(s.Absolute), s.Bottom(5), s.Right(5),
					s.Padding(1, 5), s.Radius(4), s.Background(s.RGBA(0, 0, 0, 0.55)))
		}
		a.show(func() bool { return a.onWall()[id] }, func() {
			ui.Box().Tooltip(msg.OnThisWall()).
				Style(s.Position(s.Absolute), s.Top(5), s.Right(5), s.Width(18), s.Height(18), s.Radius(9),
					s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.5))).
				Children(func() { ui.Icon(icCheck).Style(s.Width(11), s.Height(11), s.TextColor(white)) })
		})
		ui.Box().PassThrough(true).Style(absFill, s.Radius(7), s.BorderColor(pal.accent),
			s.When(func() bool { return hovered() && !selected() }, s.BorderWidth(1.5), s.BorderColor(pal.accent.Alpha(0.6))),
			s.When(selected, s.BorderWidth(3), s.Background(pal.accent.Alpha(0.15))))
	})
}

// tileMenu is the context menu of a tile of the drawer.
func (a *app) tileMenu(mn *ui.Menu, m *Media) {
	b := a.board()
	ids := a.targets(m.ID)
	mn.Item(msg.AddToWall()).OnClick(a.do(func() { a.place(b, ids, a.viewCenter(b)) }))
	mn.Submenu(msg.AddTo(), func(sm *ui.Menu) {
		for _, ob := range a.store.Boards {
			if ob.ID == b.ID {
				continue
			}
			sm.Item(ob.Name).OnClick(a.do(func() {
				a.place(ob, ids, a.emptySpot(ob))
				a.toast(msg.AddedToWall(len(ids), ob.Name))
			}))
		}
		sm.Item(msg.NewWall()).OnClick(a.do(func() {
			nb := a.newBoard("")
			a.place(nb, ids, ui.Point{})
		}))
	})
	items := a.shownItems()
	mn.Item(msg.Open()).OnClick(a.do(func() { a.openViewer(items, indexIn(items, m.ID), false) }))
	mn.Separator()
	fav := msg.Favorite()
	if a.store.Favorites[m.ID] {
		fav = msg.Unfavorite()
	}
	mn.Item(fav).OnClick(a.do(func() { a.toggleFavorite(ids...) }))
	mn.Item(msg.RevealInFinder()).OnClick(func() { a.reveal(m) })
	mn.Item(msg.OpenWithDefaultApp()).OnClick(func() { a.openExternal(m) })
	mn.Item(msg.CopyPath()).OnClick(func() { mygo.Clipboard.WriteText(m.Path) })
}

// addToBoardMenu fills a menu of the walls to put media on.
func (a *app) addToBoardMenu(mn *ui.Menu, ids []string) {
	for _, b := range a.store.Boards {
		mn.Item(b.Name).OnClick(a.do(func() {
			a.place(b, ids, a.emptySpot(b))
			a.toast(msg.AddedToWall(len(ids), b.Name))
		}))
	}
	mn.Separator()
	mn.Item(msg.NewWall()).OnClick(a.do(func() {
		nb := a.newBoard("")
		a.place(nb, ids, ui.Point{})
	}))
}
