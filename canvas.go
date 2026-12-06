package main

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

// camera is how a board's canvas is seen: a point of the canvas shows at
// p*zoom + (tx, ty) on the screen.
type camera struct {
	tx, ty, zoom float32
	fitted       bool
}

func (cm *camera) toWorld(x, y float32) ui.Point {
	return ui.Point{X: (x - cm.tx) / cm.zoom, Y: (y - cm.ty) / cm.zoom}
}

// zoomAt zooms by f keeping the point under (x, y) where it is.
func (cm *camera) zoomAt(f, x, y float32) {
	z := clamp(cm.zoom*f, 0.05, 6)
	w := cm.toWorld(x, y)
	cm.zoom = z
	cm.tx = x - w.X*z
	cm.ty = y - w.Y*z
}

// fit shows every item of b in a box of w×h.
func (a *app) fitCanvas(b *Board, cm *camera, w, h float32) {
	if len(b.Items) == 0 || w <= 0 {
		cm.zoom, cm.tx, cm.ty = 1, w/2, h/3
		return
	}
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, p := range b.Items {
		m := a.lib.get(p.MediaID)
		if m == nil {
			continue
		}
		minX, minY = min(minX, p.X), min(minY, p.Y)
		maxX, maxY = max(maxX, p.X+p.W), max(maxY, p.Y+p.W/m.Aspect())
	}
	if minX > maxX {
		return
	}
	const pad = 60
	bw, bh := maxX-minX, maxY-minY
	z := clamp(min((w-2*pad)/bw, (h-2*pad-50)/bh), 0.05, 1.5)
	cm.zoom = z
	cm.tx = (w-bw*z)/2 - minX*z
	cm.ty = (h-50-bh*z)/2 - minY*z
}

// tidy arranges a board's items anew, as a masonry with a little scatter.
func (a *app) tidy(b *Board) {
	aspects := make([]float32, len(b.Items))
	for i, p := range b.Items {
		if m := a.lib.get(p.MediaID); m != nil {
			aspects[i] = m.Aspect()
		} else {
			aspects[i] = 1
		}
	}
	cols := max(2, int(math.Ceil(math.Sqrt(float64(len(b.Items))*0.9))))
	placed := layoutCanvas(aspects, cols)
	for i := range b.Items {
		placed[i].MediaID = b.Items[i].MediaID
		placed[i].Z = b.Items[i].Z
	}
	b.Items = placed
	b.Placed = true
	a.store.save()
}

// canvasView is a board as a free canvas: items anywhere, at any size,
// moved and resized by dragging, the canvas panned and zoomed as a
// whiteboard.
func (a *app) canvasView(c *ui.Context, k colors) {
	b := a.board()
	if b == nil {
		return
	}
	if !b.Placed {
		a.tidy(b)
	}
	cm := a.cams[b.ID]
	if cm == nil {
		cm = &camera{zoom: 1}
		a.cams[b.ID] = cm
	}
	stage := ui.Box(c.Key("canvas-" + b.ID)).Grow(1).MinHeight(0).Clip()
	sb := stage.Bounds()
	if !cm.fitted && sb.W > 0 {
		a.fitCanvas(b, cm, sb.W, sb.H)
		cm.fitted = true
	}
	dot := k.text.Alpha(0.09)
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		// Dots every 40 canvas units, fewer as it zooms out.
		step := 40 * cm.zoom
		for step < 18 {
			step *= 2
		}
		ox := float32(math.Mod(float64(cm.tx), float64(step)))
		oy := float32(math.Mod(float64(cm.ty), float64(step)))
		rad := clamp(1.1*cm.zoom, 0.8, 1.6)
		for y := r.Y + oy; y < r.Y+r.H; y += step {
			for x := r.X + ox; x < r.X+r.W; x += step {
				p.Fill(ui.Rect{X: x - rad, Y: y - rad, W: 2 * rad, H: 2 * rad}, dot, rad)
			}
		}
	})
	stage.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputZoom:
			cm.zoomAt(ev.Scale, ev.X, ev.Y)
			return true
		case ui.InputScroll:
			if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 || !ev.Precise {
				f := float32(math.Pow(1.004, float64(-ev.DY)))
				if !ev.Precise {
					f = b2f(ev.DY < 0, 1.15, 1/1.15)
				}
				cm.zoomAt(f, ev.X, ev.Y)
				return true
			}
			cm.tx -= ev.DX
			cm.ty -= ev.DY
			return true
		}
		return false
	})
	// Dragging the canvas itself pans it; a click on it lets go of the
	// item chosen.
	if dx, dy, held := stage.Dragged(); held {
		cm.tx += dx
		cm.ty += dy
		stage.Cursor(ui.CursorGrabbing)
	}
	if stage.Clicked() {
		a.canvasSel = ""
		a.selection = map[string]bool{}
	}
	if files := stage.DroppedFiles(); files != nil {
		x, y, _ := stage.PointerPosition()
		at := cm.toWorld(x, y)
		a.dropOnCanvas(b, files, at)
	}
	if _, ok := ui.DragOver[*dragMedia](stage); ok {
		stage.Border(2, k.accent)
	}

	order := make([]int, len(b.Items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return b.Items[order[i]].Z < b.Items[order[j]].Z })

	var list []*Media
	for _, p := range b.Items {
		if m := a.lib.get(p.MediaID); m != nil {
			list = append(list, m)
		}
	}

	stage.Children(func() {
		world := ui.Box(c.Key("world")).Absolute().Left(0).Top(0).Size(1, 1).TransformOrigin(0, 0).
			Scale(cm.zoom, cm.zoom).Translate(cm.tx, cm.ty)
		world.Children(func() {
			for _, i := range order {
				p := &b.Items[i]
				m := a.lib.get(p.MediaID)
				if m == nil {
					continue
				}
				h := p.W / m.Aspect()
				// Off screen: not built.
				sx, sy := p.X*cm.zoom+cm.tx, p.Y*cm.zoom+cm.ty
				sw, sh := p.W*cm.zoom, h*cm.zoom
				if sb.W > 0 && (sx > sb.W+200 || sy > sb.H+200 || sx+sw < -200 || sy+sh < -200) {
					continue
				}
				a.canvasItem(c, k, b, p, m, h, sw, list)
			}
		})
		a.canvasToolbar(c, k, b, cm, sb)
		if len(b.Items) == 0 {
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).PassThrough().Children(func() {
				ui.Icon(c, icCanvas).Size(44, 44).TextColor(k.faint)
				ui.Text(c, "A blank wall").FontSize(20).FontWeight(650)
				ui.Text(c, "Drop photos and videos here, or drag them from your library\nonto this wall in the sidebar.").
					TextColor(k.muted).TextAlign(ui.Center).LineHeight(1.5)
			})
		}
	})
}

func (a *app) canvasItem(c *ui.Context, k colors, b *Board, p *Placement, m *Media, h, screenW float32, list []*Media) {
	sel := a.canvasSel == m.ID || a.selection[m.ID]
	cm := a.cams[b.ID]
	item := ui.Box(c.Key(m.ID)).Absolute().Left(p.X).Top(p.Y).Size(p.W, h).Rotate(p.Rot).
		Background(placeholderColor(m.ID, k.dark)).Radius(3).Cursor(ui.CursorGrab)
	held := false
	if dx, dy, ok := item.Dragged(); ok {
		held = true
		// Dragged is along the item's own axes, which it turns: back to
		// the canvas's.
		r := float64(p.Rot) * math.Pi / 180
		cos, sin := float32(math.Cos(r)), float32(math.Sin(r))
		p.X += dx*cos - dy*sin
		p.Y += dx*sin + dy*cos
		item.Cursor(ui.CursorGrabbing)
	}
	if dragEnded(item) {
		a.store.save()
	}
	if item.Pressed() && (a.canvasSel != m.ID || p.Z != b.maxZ()) {
		a.canvasSel = m.ID
		if p.Z != b.maxZ() {
			p.Z = b.maxZ() + 1
			a.store.save()
		}
	}
	if !held {
		item.Transition(ui.ElementTransition{Position: true, Size: true, Animation: &ui.Smooth,
			Enter: &ui.Motion{Opacity: 0, Scale: 0.9}, Exit: &ui.Motion{Opacity: 0, Scale: 0.9}})
	}
	lift := item.AnimateTo("lift", b2f(held, 1, 0), ui.Snappy)
	item.Shadow(0, 2+14*lift, 8+30*lift, 0, ui.RGBA(0, 0, 0, 0.28+0.2*lift))
	if lift > 0.01 {
		item.Scale(1+0.02*lift, 1+0.02*lift)
	}
	hovered := item.Hovered()
	var player *ui.VideoPlayer
	if m.Kind.moves() {
		player = a.play.get(a, m)
		if player != nil {
			player.SetMuted(!(hovered && sel))
		}
	}
	item.Children(func() {
		if player == nil || !player.Ready() {
			if bmp := a.pics.get(m, sizeFor(screenW)); bmp != nil {
				ui.Image(c, bmp).Fill().Fit(ui.Cover).Radius(3).Transition(ui.ElementTransition{Match: picMatch{m.ID}})
			}
		}
		if player != nil {
			ui.Video(c, player).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(3)
		}
		if sel {
			ui.Box(c).Absolute().Top(-3/cm.zoom).Left(-3/cm.zoom).Right(-3/cm.zoom).Bottom(-3/cm.zoom).
				Border(2/cm.zoom, k.accent).Radius(5).PassThrough()
		}
		// The handle that resizes it, at its corner.
		if sel || hovered {
			hs := 14 / cm.zoom
			handle := ui.Box(c.Key("resize")).Absolute().Right(-hs/2).Bottom(-hs/2).Size(hs, hs).Radius(hs/2).
				Background(k.accent).Border(2/cm.zoom, ui.RGB(255, 255, 255)).Cursor(ui.CursorResizeNWSE)
			if dx, dy, ok := handle.Dragged(); ok {
				grow := max(dx, dy*m.Aspect())
				p.W = clamp(p.W+grow, 60, 4000)
			}
			if dragEnded(handle) {
				a.store.save()
			}
		}
	})
	if item.DoubleClicked() {
		a.openViewer(list, indexIn(list, m.ID), false)
	}
	item.ContextMenu(func(mn *ui.Menu) {
		if mn.Item("Open").Chosen() {
			a.openViewer(list, indexIn(list, m.ID), false)
		}
		mn.Separator()
		if mn.Item("Bring to Front").Chosen() {
			p.Z = b.maxZ() + 1
		}
		if mn.Item("Send to Back").Chosen() {
			minZ := p.Z
			for _, it := range b.Items {
				minZ = min(minZ, it.Z)
			}
			p.Z = minZ - 1
		}
		if mn.Item("Straighten").Chosen() {
			p.Rot = 0
		}
		if mn.Item("Tilt").Chosen() {
			p.Rot = float32((int(p.X)+int(p.Y))%9-4) * 1.2
		}
		mn.Submenu("Size", func(sm *ui.Menu) {
			for _, s := range []struct {
				n string
				w float32
			}{{"Small", 200}, {"Medium", 320}, {"Large", 520}, {"Huge", 900}} {
				if sm.Item(s.n).Checked(p.W == s.w).Chosen() {
					p.W = s.w
				}
			}
		})
		mn.Separator()
		fav := "Favorite"
		if a.store.Favorites[m.ID] {
			fav = "Unfavorite"
		}
		if mn.Item(fav).Chosen() {
			a.toggleFavorite(m.ID)
		}
		if mn.Item("Reveal in Finder").Chosen() {
			a.reveal(m)
		}
		mn.Separator()
		if mn.Item("Remove from Wall").Chosen() {
			a.removeFromBoard(b, m.ID)
		}
		a.store.save()
	})
}

func indexIn(list []*Media, id string) int {
	for i, m := range list {
		if m.ID == id {
			return i
		}
	}
	return 0
}

// canvasToolbar floats at the bottom of the canvas: zoom, fit, tidy.
func (a *app) canvasToolbar(c *ui.Context, k colors, b *Board, cm *camera, sb ui.Rect) {
	ui.Row(c.Key("canvas-tools")).Absolute().Bottom(16).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
		ui.Row(c).Padding(4).Gap(2).Radius(12).AlignItems(ui.Center).Background(k.panel).Border(1, k.line).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.3)).Children(func() {
			if a.iconButton(c, "cz-out", icZoomOut, "Zoom Out", false, k).Clicked() {
				cm.zoomAt(1/1.25, sb.W/2, sb.H/2)
			}
			pct := ui.ButtonBase(c.Key("cz-pct")).Padding(4, 6).Radius(6).Width(52).Center().Label("Actual Size").Tooltip("Actual Size")
			if pct.Hovered() {
				pct.Background(k.hover)
			}
			pct.Children(func() {
				ui.Text(c, fmt.Sprintf("%.0f%%", cm.zoom*100)).FontSize(12).FontWeight(600).TextColor(k.muted).FontFeatures("tnum")
			})
			if pct.Clicked() {
				cm.zoomAt(1/cm.zoom, sb.W/2, sb.H/2)
			}
			if a.iconButton(c, "cz-in", icZoomIn, "Zoom In", false, k).Clicked() {
				cm.zoomAt(1.25, sb.W/2, sb.H/2)
			}
			ui.Box(c).Width(1).Height(18).Background(k.line).Margin(0, 4)
			if a.iconButton(c, "c-fit", icFit, "Fit All (⇧1)", false, k).Clicked() {
				a.fitCanvas(b, cm, sb.W, sb.H)
			}
			if a.iconButton(c, "c-tidy", icWand, "Tidy Up", false, k).Clicked() {
				a.tidy(b)
				a.fitCanvas(b, cm, sb.W, sb.H)
			}
			if a.iconButton(c, "c-straight", icGrid, "Straighten All", false, k).Clicked() {
				for i := range b.Items {
					b.Items[i].Rot = 0
				}
				a.store.save()
			}
			ui.Box(c).Width(1).Height(18).Background(k.line).Margin(0, 4)
			if a.iconButton(c, "c-add", icPlus, "Add Files…", false, k).Clicked() {
				a.chooseFiles()
			}
			if a.iconButton(c, "c-play", icPresent, "Present Wall", false, k).Clicked() {
				var list []*Media
				for _, p := range b.Items {
					if m := a.lib.get(p.MediaID); m != nil {
						list = append(list, m)
					}
				}
				a.openViewer(list, 0, true)
			}
		})
	})
	if a.viewer == nil && !c.FocusTakesText() && c.Shortcut(ui.Shift, ui.Key1) {
		a.fitCanvas(b, cm, sb.W, sb.H)
	}
	_ = time.Second
}

// dropOnCanvas adds dropped files to the library and pins them where they
// fell.
func (a *app) dropOnCanvas(b *Board, files []string, at ui.Point) {
	var loose []string
	for _, f := range files {
		if _, ok := kindOf(f); ok {
			loose = append(loose, f)
		}
	}
	if len(loose) == 0 {
		a.addPaths(files)
		return
	}
	for _, f := range loose {
		found := false
		for _, l := range a.store.Loose {
			if l == f {
				found = true
			}
		}
		if !found {
			a.store.Loose = append(a.store.Loose, f)
		}
	}
	a.scanFiles(loose, func(found []*Media) {
		pt := at
		for _, m := range found {
			p := pt
			a.addToBoard(b, m.ID, &p)
			pt.X += 60
			pt.Y += 40
		}
	})
	a.store.save()
}

func dragEnded(e ui.Element) bool {
	_, _, ended := e.DragEnded()
	return ended
}
