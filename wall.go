package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// picMatch ties a tile's picture to the viewer's, which flies out of it.
type picMatch struct{ id string }

const wallPad = 14

// relayout lays the wall out again when what it is made of changed.
func (a *app) relayout(width float32) {
	s := a.set()
	l := a.layout()
	key := fmt.Sprintf("%s|%d|%.0f|%.0f|%.0f|%d", a.itemsKey, l, width, s.Density, s.Gap, len(a.store.Favorites))
	if key == a.layoutKey {
		return
	}
	a.layoutKey = key
	aspects := make([]float32, len(a.items))
	for i, m := range a.items {
		aspects[i] = m.Aspect()
	}
	gap := float32(s.Gap)
	target := float32(s.Density)
	switch l {
	case LayoutJustified:
		a.rects, a.contentH = layoutJustified(aspects, width, target*0.8, gap)
	case LayoutGrid:
		a.rects, a.contentH = layoutGrid(len(aspects), width, target*0.85, gap)
	case LayoutMosaic:
		a.rects, a.contentH = layoutMosaic(aspects, func(i int) bool {
			m := a.items[i]
			return a.store.Favorites[m.ID]
		}, width, target*0.7, gap)
	default:
		a.rects, a.contentH = layoutMasonry(aspects, width, target, gap)
	}
}

// wallView is the scrolling wall of tiles, which builds only the tiles in
// view.
func (a *app) wallView(c *ui.Context, k colors) {
	if a.scrollFor != a.src.id() {
		a.scrollFor = a.src.id()
		a.scroll.Y = 0
	}
	width := a.wallW
	if width <= 0 {
		w, _ := c.Size()
		width = w - 260
	}
	inner := max(width-2*wallPad, 100)
	a.relayout(inner)

	sc := ui.Scroll(c.Key("wall")).TrackScroll(&a.scroll).Grow(1).MinHeight(0)
	if b := sc.Bounds(); b.W > 0 {
		if b.W != a.wallW {
			a.wallW = b.W
			c.Invalidate()
		}
		a.wallH = b.H
	}
	viewH := a.wallH
	if viewH <= 0 {
		_, viewH = c.Size()
	}
	top := a.scroll.Y - viewH*0.6
	bottom := a.scroll.Y + viewH*1.6
	hoverSeen := false
	sc.Children(func() {
		ui.Box(c).Width(inner + 2*wallPad).Height(a.contentH + 2*wallPad + 40).Padding(wallPad).Children(func() {
			ui.Box(c).Fill().Children(func() {
				for i, r := range a.rects {
					if !r.intersectsY(top, bottom) {
						continue
					}
					visible := r.intersectsY(a.scroll.Y, a.scroll.Y+viewH)
					if a.tile(c, k, i, r, visible) {
						hoverSeen = true
					}
				}
			})
		})
	})
	if !hoverSeen {
		a.hoverID = ""
	}
}

// tile builds the tile of item i at r, and reports whether the pointer is
// over it.
func (a *app) tile(c *ui.Context, k colors, i int, r rect, visible bool) bool {
	m := a.items[i]
	s := a.set()
	radius := float32(s.Radius)
	if s.Gap == 0 {
		radius = 0
	}
	selected := a.selection[m.ID]
	box := ui.Box(c.Key(m.ID)).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(radius).Clip().
		Background(placeholderColor(m.ID, k.dark)).Cursor(ui.CursorPointer)
	box.Transition(ui.ElementTransition{Position: true, Size: true, Animation: &ui.Smooth,
		Enter: &ui.Motion{Opacity: 0, Scale: 0.97}})
	hovered := box.Hovered()
	if hovered {
		a.hoverID = m.ID
	}
	ids := a.targets(m.ID)
	box.Drag(&dragMedia{ids: ids})
	box.Label(m.Name)

	// What it shows: the video playing, else its picture.
	var player *ui.VideoPlayer
	if m.Kind.moves() && visible && (s.AutoPlay || (s.HoverPlay && hovered) || m.Kind == KindAnimated && s.AutoPlay) {
		player = a.play.get(a, m)
	}
	zoom := box.AnimateTo("zoom", b2f(hovered, 1.045, 1), ui.Smooth)
	box.Children(func() {
		bmp := a.pics.get(m, sizeFor(max(r.W, r.H)))
		if bmp != nil {
			img := ui.Image(c.Key("pic"), bmp).Fill().Fit(ui.Cover).Scale(zoom, zoom)
			img.Transition(ui.ElementTransition{Match: picMatch{m.ID}})
		} else if a.pics.failed(m, sizeFor(max(r.W, r.H))) {
			ui.Column(c).Fill().Center().Gap(6).Children(func() {
				ic := icImage
				if m.Kind == KindVideo {
					ic = icFilm
				}
				ui.Icon(c, ic).Size(26, 26).TextColor(k.faint)
				ui.Text(c, m.Name).FontSize(11).TextColor(k.faint).SingleLine().MaxWidth(r.W - 16)
			})
		}
		if player != nil {
			ui.Video(c.Key("vid"), player).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Scale(zoom, zoom).
				Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0}, Duration: 250 * time.Millisecond})
		}
		a.tileChrome(c, k, m, r, hovered, selected, player)
	})
	if selected {
		box.Border(3, k.accent)
	}

	// Input.
	mods := box.ClickModifiers()
	if box.Clicked() {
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
			a.openViewer(a.items, i, false)
		}
	}
	box.ContextMenu(func(mn *ui.Menu) { a.tileMenu(mn, m, i) })
	return hovered
}

// tileChrome is what shows over a tile's picture: the video's length, the
// favorite's heart, the caption and the check of the selection.
func (a *app) tileChrome(c *ui.Context, k colors, m *Media, r rect, hovered, selected bool, player *ui.VideoPlayer) {
	s := a.set()
	white := ui.RGB(255, 255, 255)
	small := r.W < 120 || r.H < 90
	// A shade along the bottom, for the caption.
	showCaption := (s.Captions || hovered) && !small
	if showCaption {
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(min(72, r.H*0.5)).PassThrough().
			LinearGradient(ui.LinearGradient{Angle: 180, From: ui.RGBA(0, 0, 0, 0), To: ui.RGBA(0, 0, 0, 0.62)}).
			Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}, Duration: 160 * time.Millisecond})
		ui.Column(c).Absolute().Left(10).Right(10).Bottom(8).Gap(1).PassThrough().Children(func() {
			ui.Text(c, m.Name).FontSize(12).FontWeight(600).TextColor(white).SingleLine()
			if hovered {
				info := humanSize(m.Size)
				if m.W > 0 {
					info = fmt.Sprintf("%d × %d · %s", m.W, m.H, info)
				}
				ui.Text(c, info).FontSize(10.5).TextColor(ui.RGBA(255, 255, 255, 0.72)).SingleLine()
			}
		})
	}
	// The video's length, and its progress while it plays.
	if m.Kind == KindVideo && !small {
		ui.Row(c).Absolute().Top(8).Right(8).Padding(3, 7, 3, 6).Gap(4).Radius(99).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.5)).PassThrough().Children(func() {
			ui.Icon(c, icPlay).Size(9, 9).TextColor(white)
			d := m.Duration
			if player != nil && player.Ready() && player.Duration() > 0 {
				d = player.Duration() - player.Position()
				c.After(time.Second)
			}
			if d > 0 {
				ui.Text(c, clock(d)).FontSize(10.5).FontWeight(600).TextColor(white).FontFeatures("tnum")
			}
		})
		if player != nil && player.Ready() && player.Duration() > 0 {
			f := float32(player.Position().Seconds() / player.Duration().Seconds())
			ui.Box(c).Absolute().Left(0).Bottom(0).Height(2.5).WidthPercent(clamp(f, 0, 1) * 100).Background(k.accent).PassThrough()
			c.After(100 * time.Millisecond)
		}
	}
	if m.Kind == KindAnimated && !small {
		ui.Text(c, "GIF").FontSize(9.5).FontWeight(700).TextColor(white).Absolute().Top(8).Right(8).
			Padding(2, 6).Radius(5).Background(ui.RGBA(0, 0, 0, 0.5)).PassThrough()
	}
	if a.store.Favorites[m.ID] {
		ui.Icon(c, icHeartOn).Size(15, 15).TextColor(ui.Hex("#ff5d7a")).Absolute().Bottom(b2f(showCaption, 40, 9)).Right(9).PassThrough()
	}
	// The check of the selection, which takes the click in its place.
	if (hovered || selected || len(a.selection) > 0) && !small {
		chk := ui.ButtonBase(c.Key("check")).Absolute().Top(8).Left(8).Size(22, 22).Radius(11).Center().Label("Select")
		if selected {
			chk.Background(k.accent)
		} else {
			chk.Background(ui.RGBA(0, 0, 0, 0.28)).Border(1.5, ui.RGBA(255, 255, 255, 0.85))
		}
		chk.Children(func() {
			if selected {
				ui.Icon(c, icCheck).Size(14, 14).TextColor(ui.Hex("#0c0c0e"))
			}
		})
		if chk.Clicked() {
			if selected {
				delete(a.selection, m.ID)
			} else {
				a.selection[m.ID] = true
				a.anchor = a.indexOf(m.ID)
			}
		}
	}
}

// tileMenu is a tile's context menu.
func (a *app) tileMenu(mn *ui.Menu, m *Media, i int) {
	ids := a.targets(m.ID)
	if mn.Item("Open").Chosen() {
		a.openViewer(a.items, i, false)
	}
	if mn.Item("Play Slideshow from Here").Chosen() {
		a.openViewer(a.items, i, true)
	}
	mn.Separator()
	fav := "Favorite"
	if a.store.Favorites[m.ID] {
		fav = "Unfavorite"
	}
	if mn.Item(fav).Chosen() {
		a.toggleFavorite(ids...)
	}
	mn.Submenu("Add to Wall", func(sm *ui.Menu) { a.addToBoardMenu(sm, ids) })
	if b := a.board(); b != nil {
		if mn.Item("Remove from Wall").Chosen() {
			a.removeFromBoard(b, ids...)
		}
	}
	mn.Separator()
	if mn.Item("Reveal in Finder").Chosen() {
		a.reveal(m)
	}
	if mn.Item("Open with Default App").Chosen() {
		a.openExternal(m)
	}
	if mn.Item("Copy Path").Chosen() {
		mygo.Clipboard.WriteText(m.Path)
		a.toast("Copied path")
	}
	mn.Separator()
	label := "Select"
	if a.selection[m.ID] {
		label = "Deselect"
	}
	if mn.Item(label).Chosen() {
		if a.selection[m.ID] {
			delete(a.selection, m.ID)
		} else {
			a.selection[m.ID] = true
		}
	}
}

// ---- The live wall ----

// liveView fills the window with a page of tiles, every video playing
// muted, the one under the pointer with its sound: a wall of screens.
func (a *app) liveView(c *ui.Context, k colors) {
	s := a.set()
	per := clamp(s.LiveTarget, 1, 36)
	pages := max(1, (len(a.items)+per-1)/per)
	page := clamp(s.LivePage, 0, pages-1)
	start := page * per
	end := min(len(a.items), start+per)
	list := a.items[start:end]

	var avg float32
	for _, m := range list {
		avg += m.Aspect()
	}
	avg /= float32(max(1, len(list)))

	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		stage := ui.Box(c.Key("live")).Grow(1).MinHeight(0).Margin(0, wallPad, 0, wallPad)
		b := stage.Bounds()
		gap := float32(s.Gap)
		var rects []rect
		if b.W > 0 {
			rects = layoutLive(len(list), avg, b.W, b.H, gap)
		}
		hoverSeen := false
		stage.Children(func() {
			for i, m := range list {
				if i >= len(rects) {
					break
				}
				r := rects[i]
				t := ui.Box(c.Key(m.ID)).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(float32(s.Radius)).Clip().
					Background(ui.RGB(0, 0, 0)).Cursor(ui.CursorPointer)
				t.Transition(ui.ElementTransition{Position: true, Size: true, Animation: &ui.Smooth, Enter: &ui.Motion{Opacity: 0, Scale: 0.96}})
				hovered := t.Hovered()
				if hovered {
					a.hoverID = m.ID
					hoverSeen = true
				}
				player := a.play.get(a, m)
				if player != nil {
					player.SetMuted(!hovered)
				}
				t.Children(func() {
					if player == nil || !player.Ready() {
						if bmp := a.pics.get(m, sizeFor(max(r.W, r.H))); bmp != nil {
							ui.Image(c, bmp).Fill().Fit(ui.Cover).Transition(ui.ElementTransition{Match: picMatch{m.ID}})
						}
					}
					if player != nil {
						ui.Video(c, player).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
					if hovered {
						ui.Row(c).Absolute().Left(10).Bottom(10).Padding(4, 9).Gap(6).Radius(99).AlignItems(ui.Center).
							Background(ui.RGBA(0, 0, 0, 0.55)).PassThrough().Children(func() {
							if m.Kind == KindVideo {
								ui.Icon(c, icVolume).Size(12, 12).TextColor(ui.RGB(255, 255, 255))
							}
							ui.Text(c, m.Name).FontSize(11.5).TextColor(ui.RGB(255, 255, 255)).SingleLine().MaxWidth(r.W - 60)
						})
					}
				})
				if hovered {
					t.Border(2, k.accent)
				}
				if t.Clicked() {
					a.openViewer(a.items, start+i, false)
				}
				t.ContextMenu(func(mn *ui.Menu) { a.tileMenu(mn, m, start+i) })
			}
		})
		if !hoverSeen {
			a.hoverID = ""
		}
		// The pager and the number of screens.
		ui.Row(c).Height(46).Shrink(0).Padding(0, wallPad).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Screens").FontSize(12).TextColor(k.muted)
			for _, n := range []int{1, 4, 6, 9, 12, 16, 25} {
				on := per == n
				bt := ui.ButtonBase(c.Key(fmt.Sprint("per", n))).Padding(3, 9).Radius(6).Label(fmt.Sprint(n))
				if on {
					bt.Background(k.accentSoft)
				} else if bt.Hovered() {
					bt.Background(k.hover)
				}
				bt.Children(func() {
					col := k.muted
					if on {
						col = k.accent
					}
					ui.Text(c, fmt.Sprint(n)).FontSize(12).FontWeight(600).TextColor(col)
				})
				if bt.Clicked() {
					s.LiveTarget = n
					s.LivePage = start / n
					a.store.save()
				}
			}
			ui.Spacer(c)
			if pages > 1 {
				if a.iconButton(c, "live-prev", icLeft, "Previous Screen (←)", false, k).Disabled(page == 0).Clicked() {
					s.LivePage = page - 1
				}
				ui.Text(c, fmt.Sprintf("%d / %d", page+1, pages)).FontSize(12).TextColor(k.muted).FontFeatures("tnum")
				if a.iconButton(c, "live-next", icRight, "Next Screen (→)", false, k).Disabled(page >= pages-1).Clicked() {
					s.LivePage = page + 1
				}
			}
		})
		if a.viewer == nil && !c.FocusTakesText() {
			if c.Shortcut(0, ui.KeyRight) || c.Shortcut(0, ui.KeyPageDown) {
				s.LivePage = min(page+1, pages-1)
			}
			if c.Shortcut(0, ui.KeyLeft) || c.Shortcut(0, ui.KeyPageUp) {
				s.LivePage = max(page-1, 0)
			}
		}
	})
}

func b2f(b bool, yes, no float32) float32 {
	if b {
		return yes
	}
	return no
}
