package main

import (
	"fmt"
	msg "github.com/vaakian/muro/locales"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

// camera is how a board's canvas is seen: a point of the canvas shows at
// p*zoom + (tx, ty) on the screen, relative to the canvas.
type camera struct {
	tx, ty, zoom float32
	fitted       bool
	// goal is where the camera glides to, as it zooms to fit.
	goal *[3]float32
}

// glide moves the camera a step toward its goal, and reports whether it
// goes on.
func (cm *camera) glide() bool {
	g := cm.goal
	if g == nil {
		return false
	}
	const k = 0.22
	cm.tx += (g[0] - cm.tx) * k
	cm.ty += (g[1] - cm.ty) * k
	cm.zoom += (g[2] - cm.zoom) * k
	if abs(g[0]-cm.tx) < 0.5 && abs(g[1]-cm.ty) < 0.5 && abs(g[2]-cm.zoom) < 0.001 {
		cm.tx, cm.ty, cm.zoom, cm.goal = g[0], g[1], g[2], nil
		return false
	}
	return true
}

func (cm *camera) toWorld(x, y float32) ui.Point {
	return ui.Point{X: (x - cm.tx) / cm.zoom, Y: (y - cm.ty) / cm.zoom}
}

// zoomAt zooms by f keeping the point under (x, y) where it is.
func (cm *camera) zoomAt(f, x, y float32) {
	cm.goal = nil
	z := clamp(cm.zoom*f, 0.03, 8)
	w := cm.toWorld(x, y)
	cm.zoom = z
	cm.tx = x - w.X*z
	cm.ty = y - w.Y*z
}

// canvas is the state of editing the wall: what is chosen and what the
// pointer is doing to it.
type canvas struct {
	// spaceDown is whether Space was down last frame, and spacePanned
	// whether it panned since it went down: a tap plays and pauses.
	spaceDown, spacePanned bool

	sel     map[string]bool // by UID
	drag    *moveOp
	resize  *resizeOp
	rotate  *rotateOp
	marquee *marqueeOp
	pan     *ui.Point // where a pan by the pointer last was
	guides  []guide
	ptr     ui.Point // the pointer on the canvas, in screen DIPs
	ptrIn   bool
	pressed bool // an item or a handle is pressed this frame
	// lastPress is the item a press began on, for Clicked to tell a click
	// whose press no frame saw.
	lastPress string

	hist map[string]*history
	clip []Placement

	// animUntil is when the items stop gliding to the places an edit gave
	// them; edits by the pointer never glide.
	animUntil time.Time

	arrangeOpen bool
	seed        uint64
	stageBounds ui.Rect
}

type moveOp struct {
	press string // the item pressed
	from  ui.Point
	start map[string]ui.Point
	moved bool
	// clickOnly: a click without moving chooses the item alone.
	clickOnly bool
}

type resizeOp struct {
	uid    string
	corner int
	anchor ui.Point
	rot    float32
}

type rotateOp struct {
	uid    string
	center ui.Point
	a0     float64
	rot0   float32
}

type marqueeOp struct {
	from ui.Point // in canvas units
	base map[string]bool
}

// guide is a line the dragged items snapped to, in canvas units.
type guide struct {
	vertical bool
	at       float32
	from, to float32
}

type history struct {
	undo, redo [][]Placement
}

// animate lets the items glide to where the edit about to happen puts
// them.
func (a *app) animate() { a.cv.animUntil = time.Now().Add(700 * time.Millisecond) }

func (cv *canvas) animating() bool { return time.Now().Before(cv.animUntil) }

func newCanvas() *canvas {
	return &canvas{sel: map[string]bool{}, hist: map[string]*history{}, seed: rand.Uint64()}
}

// ---- History ----

// checkpoint keeps the board as it is, for Undo to come back to.
func (a *app) checkpoint(b *Board) {
	h := a.cv.hist[b.ID]
	if h == nil {
		h = &history{}
		a.cv.hist[b.ID] = h
	}
	h.undo = append(h.undo, slices.Clone(b.Items))
	if len(h.undo) > 120 {
		h.undo = h.undo[1:]
	}
	h.redo = nil
}

func (a *app) undo(b *Board) {
	h := a.cv.hist[b.ID]
	a.animate()
	if h == nil || len(h.undo) == 0 {
		return
	}
	h.redo = append(h.redo, slices.Clone(b.Items))
	b.Items = h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	a.pruneSel(b)
	a.store.save()
}

func (a *app) redo(b *Board) {
	h := a.cv.hist[b.ID]
	a.animate()
	if h == nil || len(h.redo) == 0 {
		return
	}
	h.undo = append(h.undo, slices.Clone(b.Items))
	b.Items = h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	a.pruneSel(b)
	a.store.save()
}

func (a *app) canUndo(b *Board) bool { h := a.cv.hist[b.ID]; return h != nil && len(h.undo) > 0 }
func (a *app) canRedo(b *Board) bool { h := a.cv.hist[b.ID]; return h != nil && len(h.redo) > 0 }

func (a *app) pruneSel(b *Board) {
	for uid := range a.cv.sel {
		if b.item(uid) == nil {
			delete(a.cv.sel, uid)
		}
	}
}

// ---- Geometry ----

func rotatePt(x, y float32, deg float32) (float32, float32) {
	r := float64(deg) * math.Pi / 180
	c, s := float32(math.Cos(r)), float32(math.Sin(r))
	return x*c - y*s, x*s + y*c
}

// corners of an item on the canvas, turned: top left, top right, bottom
// right, bottom left.
func corners(b box) [4]ui.Point {
	cx, cy := b.cx(), b.cy()
	var out [4]ui.Point
	for i, d := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
		x, y := rotatePt(d[0]*b.W/2, d[1]*b.H/2, b.Rot)
		out[i] = ui.Point{X: cx + x, Y: cy + y}
	}
	return out
}

// aabb is the box around an item as it shows, turned.
func aabb(b box) (x0, y0, x1, y1 float32) {
	if b.Rot == 0 {
		return b.X, b.Y, b.X + b.W, b.Y + b.H
	}
	x0, y0 = math.MaxFloat32, math.MaxFloat32
	x1, y1 = -x0, -y0
	for _, p := range corners(b) {
		x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
	}
	return
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func normDeg(d float32) float32 {
	for d > 180 {
		d -= 360
	}
	for d <= -180 {
		d += 360
	}
	return d
}

func trimExt(name string) string {
	for i := len(name) - 1; i > 0; i-- {
		if name[i] == '.' {
			return name[:i]
		}
	}
	return name
}

// ---- Board helpers ----

func (a *app) itemMedia(p *Placement) *Media { return a.lib.get(p.MediaID) }

// fitCanvas shows every item of b (or those of only) in a view of w×h.
func (a *app) fitCanvas(b *Board, cm *camera, w, h float32, only map[string]bool) {
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := -minX, -minY
	for i := range b.Items {
		p := &b.Items[i]
		if len(only) > 0 && !only[p.UID] {
			continue
		}
		x0, y0, x1, y1 := aabb(p.box(a.itemMedia(p)))
		minX, minY, maxX, maxY = min(minX, x0), min(minY, y0), max(maxX, x1), max(maxY, y1)
	}
	if minX > maxX || w <= 0 {
		cm.zoom, cm.tx, cm.ty = 1, w/2, h/2
		return
	}
	const pad, bar = 70, 56
	bw, bh := max(maxX-minX, 1), max(maxY-minY, 1)
	z := clamp(min((w-2*pad)/bw, (h-2*pad-bar)/bh), 0.03, 2)
	cm.zoom = z
	cm.tx = (w-bw*z)/2 - minX*z
	cm.ty = (h-bar-bh*z)/2 - minY*z
}

// flyFit glides the camera to show the items of only, or all.
func (a *app) flyFit(b *Board, cm *camera, only map[string]bool) {
	sb := a.cv.stageBounds
	tx, ty, z := cm.tx, cm.ty, cm.zoom
	a.fitCanvas(b, cm, sb.W, sb.H, only)
	cm.goal = &[3]float32{cm.tx, cm.ty, cm.zoom}
	cm.tx, cm.ty, cm.zoom = tx, ty, z
}

// place puts media on a board about a point of its canvas, as a masonry
// when there are several, and chooses them.
func (a *app) place(b *Board, ids []string, at ui.Point) {
	if len(ids) == 0 {
		return
	}
	a.checkpoint(b)
	z := b.maxZ()
	var bs []box
	var ps []Placement
	for i, id := range ids {
		m := a.lib.get(id)
		p := Placement{UID: newUID(), MediaID: id, W: 300, Z: z + i + 1, Frame: a.set().Frame}
		if m != nil && m.Kind == KindVideo {
			p.W = 400
		}
		ps = append(ps, p)
		bs = append(bs, p.box(m))
	}
	if len(bs) > 1 {
		bs = arrange(ToolMasonry, bs, 24, a.cv.seed)
	}
	x0, y0, x1, y1 := bounds(bs)
	dx, dy := at.X-(x0+x1)/2, at.Y-(y0+y1)/2
	a.cv.sel = map[string]bool{}
	for i := range ps {
		ps[i].X, ps[i].Y, ps[i].W = bs[i].X+dx, bs[i].Y+dy, bs[i].W
		a.cv.sel[ps[i].UID] = true
	}
	b.Items = append(b.Items, ps...)
	b.Placed = true
	a.store.save()
	a.showArea(b, x0+dx, y0+dy, x1+dx, y1+dy)
}

// showArea zooms out to show the whole wall when the box of canvas units
// given is out of view.
func (a *app) showArea(b *Board, x0, y0, x1, y1 float32) {
	cm := a.cams[b.ID]
	sb := a.cv.stageBounds
	if cm == nil || sb.W == 0 || b.ID != a.set().LastBoard {
		return
	}
	sx0, sy0 := x0*cm.zoom+cm.tx, y0*cm.zoom+cm.ty
	sx1, sy1 := x1*cm.zoom+cm.tx, y1*cm.zoom+cm.ty
	if sx0 < 0 || sy0 < 0 || sx1 > sb.W || sy1 > sb.H-56 {
		a.flyFit(b, cm, nil)
	}
}

// emptySpot is a point beside what the board has, to put more.
func (a *app) emptySpot(b *Board) ui.Point {
	if len(b.Items) == 0 {
		return ui.Point{}
	}
	var maxX float32 = -math.MaxFloat32
	var minY, maxY float32 = math.MaxFloat32, -math.MaxFloat32
	for i := range b.Items {
		_, y0, x1, y1 := aabb(b.Items[i].box(a.itemMedia(&b.Items[i])))
		maxX, minY, maxY = max(maxX, x1), min(minY, y0), max(maxY, y1)
	}
	return ui.Point{X: maxX + 500, Y: (minY + maxY) / 2}
}

// viewCenter is the canvas point at the middle of the view.
func (a *app) viewCenter(b *Board) ui.Point {
	cm := a.cams[b.ID]
	sb := a.cv.stageBounds
	if cm == nil || sb.W == 0 {
		return a.emptySpot(b)
	}
	return cm.toWorld(sb.W/2, (sb.H-56)/2)
}

// selectedItems are the items chosen, in their order on the board.
func (a *app) selectedItems(b *Board) []*Placement {
	var out []*Placement
	for i := range b.Items {
		if a.cv.sel[b.Items[i].UID] {
			out = append(out, &b.Items[i])
		}
	}
	return out
}

func (a *app) deleteSelected(b *Board) {
	if len(a.cv.sel) == 0 {
		return
	}
	a.checkpoint(b)
	b.Items = slices.DeleteFunc(b.Items, func(p Placement) bool { return a.cv.sel[p.UID] && !p.Locked })
	a.pruneSel(b)
	a.store.save()
}

func (a *app) duplicateSelected(b *Board) {
	items := a.selectedItems(b)
	if len(items) == 0 {
		return
	}
	a.checkpoint(b)
	z := b.maxZ()
	a.cv.sel = map[string]bool{}
	var dup []Placement
	for i, p := range items {
		q := *p
		q.UID, q.X, q.Y, q.Z, q.Locked = newUID(), p.X+30, p.Y+30, z+i+1, false
		dup = append(dup, q)
		a.cv.sel[q.UID] = true
	}
	b.Items = append(b.Items, dup...)
	a.store.save()
}

func (a *app) copySelected(b *Board) {
	a.cv.clip = nil
	for _, p := range a.selectedItems(b) {
		a.cv.clip = append(a.cv.clip, *p)
	}
}

func (a *app) paste(b *Board) {
	if len(a.cv.clip) == 0 {
		return
	}
	a.checkpoint(b)
	at := a.viewCenter(b)
	var bs []box
	for i := range a.cv.clip {
		bs = append(bs, a.cv.clip[i].box(a.itemMedia(&a.cv.clip[i])))
	}
	x0, y0, x1, y1 := bounds(bs)
	dx, dy := at.X-(x0+x1)/2, at.Y-(y0+y1)/2
	z := b.maxZ()
	a.cv.sel = map[string]bool{}
	for i, p := range a.cv.clip {
		p.UID, p.X, p.Y, p.Z = newUID(), p.X+dx, p.Y+dy, z+i+1
		b.Items = append(b.Items, p)
		a.cv.sel[p.UID] = true
	}
	a.store.save()
}

// layer moves the items chosen: to the front (2), forward (1), backward
// (-1) or to the back (-2).
func (a *app) layer(b *Board, how int) {
	if len(a.cv.sel) == 0 {
		return
	}
	a.checkpoint(b)
	order := make([]*Placement, len(b.Items))
	for i := range b.Items {
		order[i] = &b.Items[i]
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].Z < order[j].Z })
	sel := func(p *Placement) bool { return a.cv.sel[p.UID] }
	switch how {
	case 2, -2:
		var rest, chosen []*Placement
		for _, p := range order {
			if sel(p) {
				chosen = append(chosen, p)
			} else {
				rest = append(rest, p)
			}
		}
		if how == 2 {
			order = append(rest, chosen...)
		} else {
			order = append(chosen, rest...)
		}
	case 1:
		for i := len(order) - 2; i >= 0; i-- {
			if sel(order[i]) && !sel(order[i+1]) {
				order[i], order[i+1] = order[i+1], order[i]
			}
		}
	case -1:
		for i := 1; i < len(order); i++ {
			if sel(order[i]) && !sel(order[i-1]) {
				order[i], order[i-1] = order[i-1], order[i]
			}
		}
	}
	for i, p := range order {
		p.Z = i + 1
	}
	a.store.save()
}

// edit changes the items chosen with fn, as one step to undo.
func (a *app) edit(b *Board, fn func(p *Placement, m *Media)) {
	items := a.selectedItems(b)
	if len(items) == 0 {
		return
	}
	a.checkpoint(b)
	a.animate()
	for _, p := range items {
		fn(p, a.itemMedia(p))
	}
	a.store.save()
}

// toolTargets are the items a tool works on: those chosen, or all when
// fewer than two are, but for tools that make sense of one.
func (a *app) toolTargets(b *Board, tool Tool) []*Placement {
	var targets []*Placement
	one := tool == ToolStraighten || tool == ToolTilt || tool == ToolSmaller || tool == ToolLarger
	if len(a.cv.sel) >= 2 || (one && len(a.cv.sel) == 1) {
		targets = a.selectedItems(b)
	} else {
		for i := range b.Items {
			targets = append(targets, &b.Items[i])
		}
	}
	return slices.DeleteFunc(targets, func(p *Placement) bool { return p.Locked })
}

// applyTool arranges the items as tool says, in the order the setting
// says.
func (a *app) applyTool(b *Board, tool Tool) {
	targets := a.toolTargets(b, tool)
	if len(targets) == 0 {
		return
	}
	a.orderItems(targets, a.set().Order)
	a.checkpoint(b)
	a.animate()
	bs := make([]box, len(targets))
	for i, p := range targets {
		bs[i] = p.box(a.itemMedia(p))
	}
	a.cv.seed++
	out := arrange(tool, bs, 24, a.cv.seed)
	for i, p := range targets {
		p.X, p.Y, p.W, p.Rot = out[i].X, out[i].Y, out[i].W, out[i].Rot
	}
	// Layouts stack the items in their new order.
	if tool.isLayout() {
		zs := make([]int, len(targets))
		for i, p := range targets {
			zs[i] = p.Z
		}
		slices.Sort(zs)
		for i, p := range targets {
			p.Z = zs[i]
		}
	}
	b.Placed = true
	a.store.save()
	if x0, y0, x1, y1 := bounds(out); len(out) > 0 {
		a.showArea(b, x0-40, y0-40, x1+40, y1+40)
	}
}

// orderItems sorts items as order says.
func (a *app) orderItems(items []*Placement, order Order) {
	if len(items) == 0 {
		return
	}
	media := func(p *Placement) *Media {
		if m := a.itemMedia(p); m != nil {
			return m
		}
		return &Media{}
	}
	switch order {
	case OrderPlace:
		// Reading order: bands of half an item's height, left to right.
		var hs []float32
		for _, p := range items {
			hs = append(hs, p.height(media(p)))
		}
		slices.Sort(hs)
		band := max(hs[len(hs)/2]/2, 1)
		sort.SliceStable(items, func(i, j int) bool {
			bi, bj := items[i].box(media(items[i])), items[j].box(media(items[j]))
			ri, rj := int(math.Floor(float64(bi.cy()/band))), int(math.Floor(float64(bj.cy()/band)))
			if ri != rj {
				return ri < rj
			}
			return bi.cx() < bj.cx()
		})
	case OrderName:
		sort.SliceStable(items, func(i, j int) bool { return naturalLess(media(items[i]).Name, media(items[j]).Name) })
	case OrderDate:
		sort.SliceStable(items, func(i, j int) bool { return media(items[i]).ModTime.After(media(items[j]).ModTime) })
	case OrderKind:
		sort.SliceStable(items, func(i, j int) bool { return media(items[i]).Kind < media(items[j]).Kind })
	case OrderSize:
		sort.SliceStable(items, func(i, j int) bool { return media(items[i]).Size > media(items[j]).Size })
	case OrderColor:
		sort.SliceStable(items, func(i, j int) bool { return media(items[i]).hue() < media(items[j]).hue() })
	case OrderShuffle:
		r := rand.New(rand.NewPCG(a.cv.seed, 3))
		r.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	}
}

// boardMedia is the board's media in reading order, for the viewer.
func (a *app) boardMedia(b *Board) []*Media {
	items := make([]*Placement, len(b.Items))
	for i := range b.Items {
		items[i] = &b.Items[i]
	}
	a.orderItems(items, OrderPlace)
	var list []*Media
	seen := map[string]bool{}
	for _, p := range items {
		if m := a.itemMedia(p); m != nil && !seen[m.ID] {
			seen[m.ID] = true
			list = append(list, m)
		}
	}
	return list
}

// ---- The view ----

// canvasView is a board as a free canvas: items anywhere, at any size and
// turn, in layers, moved, resized and turned with the pointer, the canvas
// panned and zoomed as a whiteboard.
func (a *app) canvasView(c *ui.Context, k colors, b *Board) {
	cv := a.cv
	cm := a.cams[b.ID]
	if cm == nil {
		cm = &camera{zoom: 1}
		a.cams[b.ID] = cm
	}
	stage := ui.Box(c.Key("canvas-" + b.ID)).Grow(1).MinHeight(0).MinWidth(0).Clip().Focusable().FocusRing(false)
	sb := stage.Bounds()
	if sb.W > 0 {
		cv.stageBounds = sb
	}
	if !cm.fitted && sb.W > 0 {
		a.fitCanvas(b, cm, sb.W, sb.H, nil)
		cm.fitted = true
	}
	if cm.glide() {
		c.AnimationFrame()
	}
	x, y, in := stage.PointerPosition()
	cv.ptr, cv.ptrIn = ui.Point{X: x, Y: y}, in
	world := cm.toWorld(x, y)

	dot, grid := k.text.Alpha(0.085), a.set().Grid
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		if !grid {
			return
		}
		step := 40 * cm.zoom
		for step < 16 {
			step *= 2
		}
		ox := float32(math.Mod(float64(cm.tx), float64(step)))
		oy := float32(math.Mod(float64(cm.ty), float64(step)))
		if ox < 0 {
			ox += step
		}
		if oy < 0 {
			oy += step
		}
		rad := clamp(1.1*cm.zoom, 0.8, 1.5)
		for yy := r.Y + oy; yy < r.Y+r.H; yy += step {
			for xx := r.X + ox; xx < r.X+r.W; xx += step {
				p.Fill(ui.Rect{X: xx - rad, Y: yy - rad, W: 2 * rad, H: 2 * rad}, dot, rad)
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
				f := float32(math.Pow(1.006, float64(-ev.DY)))
				if !ev.Precise {
					f = b2f(ev.DY < 0, 1.15, 1/1.15)
				}
				cm.zoomAt(f, ev.X, ev.Y)
				return true
			}
			cm.goal = nil
			cm.tx -= ev.DX
			cm.ty -= ev.DY
			return true
		}
		return false
	})

	// The empty canvas: a drag chooses with a marquee, or pans with Space
	// or the middle button held.
	spaceHeld := c.KeyDown(ui.KeySpace) && !c.FocusTakesText()
	if btn, ok := stage.PressedButton(); ok && (btn == 2 || (btn == 0 && spaceHeld)) {
		cm.goal = nil
		if cv.pan != nil {
			cm.tx += x - cv.pan.X
			cm.ty += y - cv.pan.Y
		}
		cv.pan = &ui.Point{X: x, Y: y}
		stage.Cursor(ui.CursorGrabbing)
	} else {
		cv.pan = nil
		if spaceHeld {
			stage.Cursor(ui.CursorGrab)
		}
	}
	if holding(stage) && cv.pan == nil && !spaceHeld {
		if cv.marquee == nil {
			base := map[string]bool{}
			if c.Modifiers()&(ui.Shift|ui.Cmd) != 0 {
				for k := range cv.sel {
					base[k] = true
				}
			}
			cv.marquee = &marqueeOp{from: world, base: base}
		}
	} else if cv.marquee != nil {
		mq := cv.marquee
		if abs(mq.from.X-world.X)*cm.zoom < 3 && abs(mq.from.Y-world.Y)*cm.zoom < 3 {
			cv.sel = mq.base // a click on the canvas
		}
		cv.marquee = nil
	}
	// Space "clicks" the focused stage as it goes up: that is no click on
	// the canvas, but a pan or a tap that plays.
	spaceClick := cv.spaceDown || c.KeyDown(ui.KeySpace)
	if stage.Clicked() && !spaceClick && cv.marquee == nil && c.Modifiers()&(ui.Shift|ui.Cmd) == 0 {
		cv.sel = map[string]bool{} // a click whose press no frame saw
	}
	if mq := cv.marquee; mq != nil {
		x0, x1 := min(mq.from.X, world.X), max(mq.from.X, world.X)
		y0, y1 := min(mq.from.Y, world.Y), max(mq.from.Y, world.Y)
		sel := map[string]bool{}
		for k := range mq.base {
			sel[k] = true
		}
		for i := range b.Items {
			p := &b.Items[i]
			ax0, ay0, ax1, ay1 := aabb(p.box(a.itemMedia(p)))
			if ax1 >= x0 && ax0 <= x1 && ay1 >= y0 && ay0 <= y1 {
				sel[p.UID] = true
			}
		}
		cv.sel = sel
	}

	// Files from Finder, and media from the drawer, land where they drop.
	if files := stage.DroppedFiles(); files != nil {
		a.dropOnCanvas(b, files, world)
	}
	if d, ok := ui.Drop[*dragMedia](stage); ok {
		a.place(b, d.ids, world)
	}
	_, dragOver := ui.DragOver[*dragMedia](stage)

	a.canvasKeys(c, b, cm, stage)

	// The pointer's work on the items.
	a.updateMove(c, b, cm, world)
	a.updateResize(c, b, world)
	a.updateRotate(c, b, world)
	cv.pressed = false

	order := make([]int, len(b.Items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return b.Items[order[i]].Z < b.Items[order[j]].Z })
	list := a.boardMedia(b)

	stage.Children(func() {
		worldBox := ui.Box(c.Key("world")).Absolute().Left(0).Top(0).Size(1, 1).TransformOrigin(0, 0).
			Scale(cm.zoom, cm.zoom).Translate(cm.tx, cm.ty)
		worldBox.Children(func() {
			for _, i := range order {
				p := &b.Items[i]
				m := a.itemMedia(p)
				if m == nil {
					continue
				}
				bx := p.box(m)
				ax0, ay0, ax1, ay1 := aabb(bx)
				// Off screen: not built, but while the pointer holds it.
				sx0, sy0 := ax0*cm.zoom+cm.tx, ay0*cm.zoom+cm.ty
				sx1, sy1 := ax1*cm.zoom+cm.tx, ay1*cm.zoom+cm.ty
				if sb.W > 0 && !a.held(p.UID) && (sx0 > sb.W+100 || sy0 > sb.H+100 || sx1 < -100 || sy1 < -100) {
					continue
				}
				a.canvasItem(c, k, b, p, m, bx, cm, list)
			}
			// The outlines of what is chosen, and the handles of one, over
			// every item.
			for _, i := range order {
				p := &b.Items[i]
				if !cv.sel[p.UID] {
					continue
				}
				if m := a.itemMedia(p); m != nil {
					a.selectionOverlay(c, k, b, p, p.box(m), cm)
				}
			}
			// Snap guides.
			for _, g := range cv.guides {
				w := 1.2 / cm.zoom
				if g.vertical {
					ui.Box(c).Absolute().Left(g.at-w/2).Top(g.from).Size(w, g.to-g.from).Background(ui.Hex("#ff5d8f")).PassThrough()
				} else {
					ui.Box(c).Absolute().Left(g.from).Top(g.at-w/2).Size(g.to-g.from, w).Background(ui.Hex("#ff5d8f")).PassThrough()
				}
			}
			// The box around a selection of several.
			if items := a.selectedItems(b); len(items) > 1 && (cv.drag == nil || !cv.drag.moved) {
				var bs []box
				for _, p := range items {
					x0, y0, x1, y1 := aabb(p.box(a.itemMedia(p)))
					bs = append(bs, box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
				}
				x0, y0, x1, y1 := bounds(bs)
				pad := 8 / cm.zoom
				ui.Box(c).Absolute().Left(x0-pad).Top(y0-pad).Size(x1-x0+2*pad, y1-y0+2*pad).
					Border(1/cm.zoom, k.accent.Alpha(0.6)).Radius(6 / cm.zoom).PassThrough()
			}
		})
		// The marquee, on the screen.
		if mq := cv.marquee; mq != nil {
			x0, x1 := min(mq.from.X, world.X), max(mq.from.X, world.X)
			y0, y1 := min(mq.from.Y, world.Y), max(mq.from.Y, world.Y)
			ui.Box(c).Absolute().Left(x0*cm.zoom+cm.tx).Top(y0*cm.zoom+cm.ty).Size((x1-x0)*cm.zoom, (y1-y0)*cm.zoom).
				Background(k.accent.Alpha(0.1)).Border(1, k.accent.Alpha(0.7)).Radius(2).PassThrough()
		}
		if dragOver {
			ui.Box(c).Absolute().Top(6).Left(6).Right(6).Bottom(6).Radius(14).Border(2, k.accent).Background(k.accent.Alpha(0.05)).PassThrough()
		}
		if len(b.Items) == 0 {
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).PassThrough().Children(func() {
				ui.Box(c).Size(76, 76).Radius(22).Center().Background(k.accentSoft).Children(func() {
					ui.Icon(c, icCanvas).Size(36, 36).TextColor(k.accent)
				})
				ui.Text(c, msg.WallEmptyTitle()).FontSize(21).FontWeight(650).MarginTop(4)
				ui.Text(c, msg.WallEmptyHint()).
					TextColor(k.muted).TextAlign(ui.Center).LineHeight(1.55)
			})
		}
		a.selectionToolbar(c, k, b)
		a.canvasToolbar(c, k, b, cm)
	})
	// A press that ended without its item built, as it went out of view.
	if !cv.pressed {
		if cv.drag != nil {
			a.endMove(b)
		}
		cv.resize, cv.rotate = nil, nil
	}
	if cv.drag != nil || cv.resize != nil || cv.rotate != nil || cv.marquee != nil || cv.pan != nil {
		c.AnimationFrame()
	}
}

// held tells whether the pointer holds the item.
func (a *app) held(uid string) bool {
	cv := a.cv
	if cv.drag != nil && cv.drag.moved {
		if _, ok := cv.drag.start[uid]; ok {
			return true
		}
	}
	return (cv.resize != nil && cv.resize.uid == uid) || (cv.rotate != nil && cv.rotate.uid == uid)
}

// canvasItem builds an item of the wall.
func (a *app) canvasItem(c *ui.Context, k colors, b *Board, p *Placement, m *Media, bx box, cm *camera, list []*Media) {
	cv := a.cv
	sel := cv.sel[p.UID]
	single := sel && len(cv.sel) == 1
	held := a.held(p.UID)
	_ = single

	item := ui.Box(c.Key(p.UID)).Absolute().Left(p.X).Top(p.Y).Size(bx.W, bx.H).Rotate(p.Rot).Label(m.Name)
	// No lift, no raise and no motion while the pointer holds it, nor as
	// it lets go: the item stays exactly where the pointer put it.
	if held {
		item.Cursor(ui.CursorGrabbing)
	}
	glide := cv.animating() && !held
	// Naming Colors alone keeps the item's place and size unanimated: a
	// transition naming none of Position, Size, Colors and Shadows animates
	// them all, which would trail the pointer.
	item.Transition(ui.ElementTransition{Position: glide, Size: glide, Colors: !glide, Animation: &ui.Smooth,
		Enter: &ui.Motion{Opacity: 0, Scale: 0.85}, Exit: &ui.Motion{Opacity: 0, Scale: 0.85}})

	// The frame.
	radius, inset := float32(0), float32(0)
	switch p.Frame {
	case FrameRounded:
		radius = bx.W * 0.045
	case FrameCircle:
		radius = bx.W / 2
	case FramePolaroid:
		inset = bx.W * polaroidPad
		item.Background(ui.Hex("#fbfaf7")).Radius(bx.W * 0.008)
	case FrameFloat:
		radius = bx.W * 0.02
	}
	if p.Frame != FramePolaroid {
		// The shadow follows the frame's shape: round for a circle.
		item.Radius(radius)
	}
	{
		sa, sb := float32(0.25), float32(14)
		switch p.Frame {
		case FramePlain:
			sa, sb = 0.18, 8
		case FrameFloat:
			sa, sb = 0.5, 44
		}
		u := 1 / max(cm.zoom, 0.25) // keep shadows visible far out
		item.Shadow(0, sb/3*u, sb*u, 0, ui.RGBA(0, 0, 0, sa))
	}

	hovered := item.Hovered()
	var player *ui.VideoPlayer
	plays := m.Kind.moves() && a.plays(p)
	if key := "w:" + p.UID; m.Kind.moves() && (plays || a.play.has(key)) {
		// A paused item keeps its player, which shows the frame it
		// stopped at.
		player = a.play.get(a, key, m)
		if player != nil {
			player.SetMuted(!(single && hovered))
			if plays && !player.Playing() && !player.Ended() {
				player.Play()
			} else if !plays && player.Playing() {
				player.Pause()
			}
		}
	}
	screenW := bx.W * cm.zoom
	item.Children(func() {
		pic := ui.Box(c.Key("pic")).Clip().Radius(radius).Background(placeholderColor(m.ID, k.dark))
		if p.Frame == FramePolaroid {
			pic.Absolute().Left(inset).Top(inset).Width(bx.W - 2*inset).Height((bx.W - 2*inset) / m.Aspect())
		} else {
			pic.Absolute().Top(0).Left(0).Right(0).Bottom(0)
		}
		if p.Flip {
			pic.Scale(-1, 1)
		}
		pic.Children(func() {
			if player == nil || !player.Ready() {
				if bmp := a.pics.get(m, sizeFor(screenW*2)); bmp != nil {
					ui.Image(c, bmp).Fill().Fit(ui.Cover).Transition(ui.ElementTransition{Colors: true, Match: picMatch{m.ID}})
				}
			}
			if player != nil {
				ui.Video(c, player).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
			}
		})
		a.itemName(c, p, m, bx, cm, inset, radius, hovered)
		if m.Kind.moves() {
			a.playButton(c, b, p, bx, cm, inset, plays, hovered && cv.drag == nil && cv.marquee == nil, screenW)
		}
		if p.Locked && (hovered || sel) {
			ui.Text(c, msg.ItemLocked()).FontSize(10/cm.zoom).FontWeight(600).TextColor(ui.RGB(255, 255, 255)).
				Absolute().Top(6/cm.zoom).Right(6/cm.zoom).Padding(2/cm.zoom, 6/cm.zoom).Radius(4 / cm.zoom).
				Background(ui.RGBA(0, 0, 0, 0.55)).PassThrough()
		}
		if hovered && !sel && cv.drag == nil && cv.marquee == nil {
			o := 2 / cm.zoom
			ui.Box(c).Absolute().Top(-o).Left(-o).Right(-o).Bottom(-o).Border(1.5/cm.zoom, k.accent.Alpha(0.5)).Radius(radius + o).PassThrough()
		}
	})

	// A press chooses it, and dragging moves what is chosen.
	if holding(item) {
		cv.pressed = true
		if cv.drag == nil && cv.resize == nil && cv.rotate == nil {
			cv.lastPress = p.UID
			clickOnly := a.choose(c, p.UID)
			if cv.sel[p.UID] {
				op := &moveOp{press: p.UID, from: cm.toWorld(cv.ptr.X, cv.ptr.Y), start: map[string]ui.Point{}, clickOnly: clickOnly}
				for i := range b.Items {
					q := &b.Items[i]
					if cv.sel[q.UID] && !q.Locked {
						op.start[q.UID] = ui.Point{X: q.X, Y: q.Y}
					}
				}
				cv.drag = op
			}
		}
	} else if cv.drag != nil && cv.drag.press == p.UID {
		a.endMove(b)
	}
	if item.Clicked() {
		if cv.lastPress == p.UID {
			cv.lastPress = ""
		} else if a.choose(c, p.UID) {
			cv.sel = map[string]bool{p.UID: true}
		}
	}
	if item.DoubleClicked() {
		a.openViewer(list, indexIn(list, m.ID), false)
	}
	item.ContextMenu(func(mn *ui.Menu) { a.itemMenu(mn, b, p, m, list) })
}

// selectionOverlay outlines a chosen item, with the handles that resize
// and turn it when it is chosen alone.
func (a *app) selectionOverlay(c *ui.Context, k colors, b *Board, p *Placement, bx box, cm *camera) {
	cv := a.cv
	held := a.held(p.UID)
	ov := ui.Box(c.Key("sel-"+p.UID)).Absolute().Left(p.X).Top(p.Y).Size(bx.W, bx.H).Rotate(p.Rot).PassThrough().ZIndex(200000)
	if cv.animating() && !held {
		ov.Transition(ui.ElementTransition{Position: true, Size: true, Animation: &ui.Smooth})
	}
	radius := float32(0)
	switch p.Frame {
	case FrameRounded:
		radius = bx.W * 0.045
	case FrameCircle:
		radius = bx.W / 2
	case FrameFloat:
		radius = bx.W * 0.02
	}
	ov.Children(func() {
		o := 2 / cm.zoom
		col, w := k.accent, float32(1.5)
		if len(cv.sel) > 1 {
			col, w = k.accent.Alpha(0.55), 1
		}
		ui.Box(c).Absolute().Top(-o).Left(-o).Right(-o).Bottom(-o).Border(w/cm.zoom, col).Radius(radius + o).PassThrough()
		if len(cv.sel) == 1 && !p.Locked && !(held && cv.drag != nil) {
			a.handles(c, k, b, p, bx, cm)
		}
	})
}

// holding tells whether the primary button presses e, wherever the
// pointer went since: Pressed ends as a quick move leaves the element,
// which would drop a small handle midway.
func holding(e ui.Element) bool {
	b, ok := e.PressedButton()
	return ok && b == 0
}

// choose updates the selection for a press on an item: Shift or Cmd
// toggle it, else it alone is chosen, unless already among several, which
// clickOnly reports, as a click without a drag then chooses it alone.
func (a *app) choose(c *ui.Context, uid string) (clickOnly bool) {
	cv := a.cv
	switch mods := c.Modifiers(); {
	case mods&(ui.Shift|ui.Cmd) != 0:
		if cv.sel[uid] {
			delete(cv.sel, uid)
		} else {
			cv.sel[uid] = true
		}
	case !cv.sel[uid]:
		cv.sel = map[string]bool{uid: true}
	default:
		clickOnly = len(cv.sel) > 1
	}
	return clickOnly
}

// itemName shows the item's name as the setting says: in a polaroid's
// strip, else over the foot of its picture, borderless, on a soft shade.
func (a *app) itemName(c *ui.Context, p *Placement, m *Media, bx box, cm *camera, inset, radius float32, hovered bool) {
	screenW := bx.W * cm.zoom
	show := false
	switch a.set().Names {
	case NamesAlways:
		show = true
	case NamesHover:
		show = hovered && a.cv.drag == nil && a.cv.marquee == nil
	}
	if !show || screenW < 90 {
		return
	}
	name := trimExt(m.Name)
	motion := &ui.Motion{Opacity: 0}
	if p.Frame == FramePolaroid {
		ui.Text(c.Key("name"), name).FontSize(bx.W * 0.045).TextColor(ui.Hex("#55524c")).SingleLine().
			Absolute().Left(inset * 1.4).Right(inset * 1.4).Bottom(bx.W * polaroidBottom * 0.34).PassThrough().
			Transition(ui.ElementTransition{Colors: true, Enter: motion, Exit: motion})
		return
	}
	// The size of the text on the screen stays about the same as the
	// wall zooms, but never outgrows the item.
	fs := min(11.5/cm.zoom, bx.W*0.07)
	pad := fs * 0.8
	h := fs * 3.2
	shade := ui.Box(c.Key("name")).Absolute().Left(0).Right(0).Bottom(0).Height(h).PassThrough().
		Radius(0, 0, radius, radius).
		Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.55), 180).
		Transition(ui.ElementTransition{Colors: true, Enter: motion, Exit: motion})
	if p.Frame == FrameCircle {
		// A circle's foot is too narrow for a shade: a chip instead.
		shade = ui.Box(c.Key("name")).Absolute().Left(bx.W*0.2).Right(bx.W*0.2).Bottom(bx.H*0.1).PassThrough().
			Padding(fs*0.3, fs*0.7).Radius(fs).Background(ui.RGBA(0, 0, 0, 0.5)).
			Transition(ui.ElementTransition{Colors: true, Enter: motion, Exit: motion})
		pad, h = 0, 0
	}
	shade.Children(func() {
		t := ui.Text(c, name).FontSize(fs).FontWeight(550).TextColor(ui.RGBA(255, 255, 255, 0.95)).SingleLine().PassThrough()
		if h > 0 {
			t.Absolute().Left(pad).Right(pad).Bottom(pad * 0.8)
		} else {
			t.TextAlign(ui.Center)
		}
	})
}

// handles are the corners that resize the item chosen and the knob above
// it that turns it.
func (a *app) handles(c *ui.Context, k colors, b *Board, p *Placement, bx box, cm *camera) {
	cv := a.cv
	hs := 11 / cm.zoom
	white := ui.RGB(255, 255, 255)
	// The cursors of the corners, turned with the item.
	diag := [2]ui.Cursor{ui.CursorResizeNWSE, ui.CursorResizeNESW}
	turn := int(math.Round(float64(normDeg(p.Rot))/90)) & 1
	for i, d := range [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
		h := ui.Box(c.Key(fmt.Sprint("corner", i))).Absolute().Left(d[0]*bx.W-hs/2).Top(d[1]*bx.H-hs/2).Size(hs, hs).
			Radius(hs/2).Background(white).Border(1.5/cm.zoom, k.accent).Cursor(diag[(i+turn)&1]).
			Shadow(0, 1/cm.zoom, 3/cm.zoom, 0, ui.RGBA(0, 0, 0, 0.3))
		if holding(h) {
			cv.pressed = true
			if cv.resize == nil && cv.drag == nil {
				cv.resize = &resizeOp{uid: p.UID, corner: i, anchor: corners(bx)[(i+2)%4], rot: p.Rot}
				a.checkpoint(b)
			}
		}
	}
	// The knob, on a stem above the top edge.
	stem := 22 / cm.zoom
	ui.Box(c).Absolute().Left(bx.W/2-0.75/cm.zoom).Top(-stem).Size(1.5/cm.zoom, stem).Background(k.accent).PassThrough()
	ks := 14 / cm.zoom
	knob := ui.Box(c.Key("rotate")).Absolute().Left(bx.W/2-ks/2).Top(-stem-ks).Size(ks, ks).Radius(ks/2).
		Background(k.accent).Border(2/cm.zoom, white).Cursor(ui.CursorCrosshair).
		Tooltip(msg.RotateKnobTip()).
		Shadow(0, 1/cm.zoom, 3/cm.zoom, 0, ui.RGBA(0, 0, 0, 0.3))
	if holding(knob) {
		cv.pressed = true
		if cv.rotate == nil && cv.drag == nil {
			center := ui.Point{X: bx.cx(), Y: bx.cy()}
			w := cm.toWorld(cv.ptr.X, cv.ptr.Y)
			cv.rotate = &rotateOp{uid: p.UID, center: center, a0: math.Atan2(float64(w.Y-center.Y), float64(w.X-center.X)), rot0: p.Rot}
			a.checkpoint(b)
		}
	}
	if knob.DoubleClicked() {
		p.Rot = 0
		a.store.save()
	}
}

// updateMove moves the items being dragged, snapping them to the others.
func (a *app) updateMove(c *ui.Context, b *Board, cm *camera, w ui.Point) {
	cv := a.cv
	op := cv.drag
	cv.guides = nil
	if op == nil {
		return
	}
	dx, dy := w.X-op.from.X, w.Y-op.from.Y
	if !op.moved {
		if abs(dx)*cm.zoom < 3 && abs(dy)*cm.zoom < 3 {
			return
		}
		if len(op.start) == 0 {
			return
		}
		op.moved = true
		a.checkpoint(b)
	}
	// Snap the box of what moves to the edges and centers of the rest;
	// Cmd held moves freely.
	if a.set().Snap && c.Modifiers()&ui.Cmd == 0 {
		var moving, others []box
		var lx, ly []float32
		for i := range b.Items {
			p := &b.Items[i]
			x0, y0, x1, y1 := aabb(p.box(a.itemMedia(p)))
			if s, ok := op.start[p.UID]; ok {
				ox, oy := s.X-p.X, s.Y-p.Y
				moving = append(moving, box{X: x0 + ox, Y: y0 + oy, W: x1 - x0, H: y1 - y0})
			} else {
				others = append(others, box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
				lx = append(lx, x0, (x0+x1)/2, x1)
				ly = append(ly, y0, (y0+y1)/2, y1)
			}
		}
		if len(moving) > 0 && len(others) > 0 {
			mx0, my0, mx1, my1 := bounds(moving)
			th := 7 / cm.zoom
			sx, gx := snapAxis([]float32{mx0 + dx, (mx0+mx1)/2 + dx, mx1 + dx}, lx, th)
			sy, gy := snapAxis([]float32{my0 + dy, (my0+my1)/2 + dy, my1 + dy}, ly, th)
			dx += sx
			dy += sy
			if gx != nil {
				lo, hi := my0+dy, my1+dy
				for _, o := range others {
					if near(o.X, *gx) || near(o.X+o.W/2, *gx) || near(o.X+o.W, *gx) {
						lo, hi = min(lo, o.Y), max(hi, o.Y+o.H)
					}
				}
				cv.guides = append(cv.guides, guide{vertical: true, at: *gx, from: lo, to: hi})
			}
			if gy != nil {
				lo, hi := mx0+dx, mx1+dx
				for _, o := range others {
					if near(o.Y, *gy) || near(o.Y+o.H/2, *gy) || near(o.Y+o.H, *gy) {
						lo, hi = min(lo, o.X), max(hi, o.X+o.W)
					}
				}
				cv.guides = append(cv.guides, guide{at: *gy, from: lo, to: hi})
			}
		}
	}
	for uid, s := range op.start {
		if p := b.item(uid); p != nil {
			p.X, p.Y = s.X+dx, s.Y+dy
		}
	}
}

func near(a, b float32) bool { return abs(a-b) < 0.5 }

// snapAxis finds the least shift that puts one of vs on one of lines,
// within th, and the line.
func snapAxis(vs, lines []float32, th float32) (float32, *float32) {
	best := th
	var shift float32
	var line *float32
	for _, v := range vs {
		for i, l := range lines {
			if d := l - v; abs(d) < best {
				best, shift, line = abs(d), d, &lines[i]
			}
		}
	}
	return shift, line
}

func (a *app) endMove(b *Board) {
	cv := a.cv
	op := cv.drag
	cv.drag = nil
	cv.guides = nil
	if op == nil {
		return
	}
	if op.moved {
		a.store.save()
	} else if op.clickOnly {
		cv.sel = map[string]bool{op.press: true}
	}
}

// updateResize resizes the item by the corner held, its opposite corner
// staying where it is, its proportions kept.
func (a *app) updateResize(c *ui.Context, b *Board, w ui.Point) {
	op := a.cv.resize
	if op == nil {
		return
	}
	p := b.item(op.uid)
	if p == nil {
		a.cv.resize = nil
		return
	}
	asp, extra := p.shape(a.itemMedia(p))
	vx, vy := rotatePt(w.X-op.anchor.X, w.Y-op.anchor.Y, -op.rot)
	nw := clamp(max(abs(vx), abs(vy)/(1/asp+extra)), 40, 10000)
	nh := nw/asp + nw*extra
	sx, sy := float32(1), float32(1)
	if op.corner == 0 || op.corner == 3 {
		sx = -1
	}
	if op.corner == 0 || op.corner == 1 {
		sy = -1
	}
	cx, cy := rotatePt(sx*nw/2, sy*nh/2, op.rot)
	p.W = nw
	p.X, p.Y = op.anchor.X+cx-nw/2, op.anchor.Y+cy-nh/2
	_ = c
}

// updateRotate turns the item about its center as the knob goes round.
func (a *app) updateRotate(c *ui.Context, b *Board, w ui.Point) {
	op := a.cv.rotate
	if op == nil {
		return
	}
	p := b.item(op.uid)
	if p == nil {
		a.cv.rotate = nil
		return
	}
	ang := math.Atan2(float64(w.Y-op.center.Y), float64(w.X-op.center.X))
	deg := float64(normDeg(op.rot0 + float32((ang-op.a0)*180/math.Pi)))
	if c.Modifiers()&ui.Shift != 0 {
		deg = math.Round(deg/15) * 15
	} else if r := math.Round(deg/90) * 90; math.Abs(deg-r) < 2.5 {
		deg = r // a light pull to the square
	}
	p.Rot = normDeg(float32(deg))
}

// itemMenu is an item's context menu.
func (a *app) itemMenu(mn *ui.Menu, b *Board, p *Placement, m *Media, list []*Media) {
	if !a.cv.sel[p.UID] {
		a.cv.sel = map[string]bool{p.UID: true}
	}
	if mn.Item(msg.Open()).Chosen() {
		a.openViewer(list, indexIn(list, m.ID), false)
	}
	if m.Kind.moves() {
		label := msg.Pause()
		if !a.plays(p) {
			label = msg.Play()
		}
		if mn.Item(label).Shortcut(0, ui.KeyK).Chosen() {
			a.togglePlayback(b, a.movingItems(b))
		}
	}
	mn.Separator()
	if mn.Item(msg.BringToFront()).Shortcut(ui.Cmd, ui.KeyBracketRight).Chosen() {
		a.layer(b, 2)
	}
	if mn.Item(msg.BringForward()).Shortcut(0, ui.KeyBracketRight).Chosen() {
		a.layer(b, 1)
	}
	if mn.Item(msg.SendBackward()).Shortcut(0, ui.KeyBracketLeft).Chosen() {
		a.layer(b, -1)
	}
	if mn.Item(msg.SendToBack()).Shortcut(ui.Cmd, ui.KeyBracketLeft).Chosen() {
		a.layer(b, -2)
	}
	mn.Separator()
	mn.Submenu(msg.Frame(), func(sm *ui.Menu) {
		for i, f := range frames {
			if sm.Item(f.name()).Checked(p.Frame == Frame(i)).Chosen() {
				a.edit(b, func(q *Placement, _ *Media) { q.Frame = Frame(i) })
			}
		}
	})
	mn.Submenu(msg.Size(), func(sm *ui.Menu) {
		for _, s := range []struct {
			n func() string
			w float32
		}{{msg.SizeSmall, 200}, {msg.SizeMedium, 320}, {msg.SizeLarge, 560}, {msg.SizeHuge, 960}} {
			if sm.Item(s.n()).Chosen() {
				a.edit(b, func(q *Placement, m *Media) {
					cx, cy := q.X+q.W/2, q.Y+q.height(m)/2
					q.W = s.w
					q.X, q.Y = cx-q.W/2, cy-q.height(m)/2
				})
			}
		}
	})
	mn.Submenu(msg.Rotate(), func(sm *ui.Menu) {
		if sm.Item(msg.RotateRight()).Chosen() {
			a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot + 90) })
		}
		if sm.Item(msg.RotateLeft()).Chosen() {
			a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot - 90) })
		}
		if sm.Item(msg.Straighten()).Chosen() {
			a.edit(b, func(q *Placement, _ *Media) { q.Rot = 0 })
		}
	})
	if mn.Item(msg.FlipHorizontally()).Shortcut(0, ui.KeyH).Chosen() {
		a.edit(b, func(q *Placement, _ *Media) { q.Flip = !q.Flip })
	}
	lock := msg.Lock()
	if p.Locked {
		lock = msg.Unlock()
	}
	if mn.Item(lock).Shortcut(ui.Cmd, ui.KeyL).Chosen() {
		on := !p.Locked
		a.edit(b, func(q *Placement, _ *Media) { q.Locked = on })
	}
	mn.Separator()
	if mn.Item(msg.Duplicate()).Shortcut(ui.Cmd, ui.KeyD).Chosen() {
		a.duplicateSelected(b)
	}
	fav := msg.Favorite()
	if a.store.Favorites[m.ID] {
		fav = msg.Unfavorite()
	}
	if mn.Item(fav).Chosen() {
		a.toggleFavorite(m.ID)
	}
	if mn.Item(msg.RevealInFinder()).Chosen() {
		a.reveal(m)
	}
	mn.Separator()
	if mn.Item(msg.RemoveFromWall()).Shortcut(0, ui.KeyBackspace).Chosen() {
		a.deleteSelected(b)
	}
}

// canvasKeys are the keys of the wall.
func (a *app) canvasKeys(c *ui.Context, b *Board, cm *camera, stage ui.Element) {
	if a.viewer != nil || a.palette.Open || a.prefs || c.FocusTakesText() {
		return
	}
	cv := a.cv
	sb := cv.stageBounds
	vh := sb.H - 56
	// K plays and pauses the videos chosen, or all; so does a tap of Space
	// that didn't pan.
	spaceTap := false
	if down := c.KeyDown(ui.KeySpace); down != cv.spaceDown {
		if down {
			cv.spacePanned = false
		} else {
			spaceTap = !cv.spacePanned
		}
		cv.spaceDown = down
	}
	if cv.pan != nil {
		cv.spacePanned = true
	}
	switch {
	case c.Shortcut(0, ui.KeyK), spaceTap && a.hasMovingChoice(b):
		a.togglePlayback(b, a.movingItems(b))
	case c.Shortcut(ui.Cmd, ui.KeyZ):
		a.undo(b)
	case c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ), c.Shortcut(ui.Cmd, ui.KeyY):
		a.redo(b)
	case c.Shortcut(ui.Cmd, ui.KeyA):
		cv.sel = map[string]bool{}
		for _, p := range b.Items {
			cv.sel[p.UID] = true
		}
	case c.Shortcut(0, ui.KeyEscape):
		cv.sel = map[string]bool{}
	case c.Shortcut(0, ui.KeyBackspace), c.Shortcut(0, ui.KeyDelete):
		a.deleteSelected(b)
	case c.Shortcut(ui.Cmd, ui.KeyD):
		a.duplicateSelected(b)
	case c.Shortcut(ui.Cmd, ui.KeyC):
		a.copySelected(b)
	case c.Shortcut(ui.Cmd, ui.KeyX):
		a.copySelected(b)
		a.deleteSelected(b)
	case c.Shortcut(ui.Cmd, ui.KeyV):
		a.paste(b)
	case c.Shortcut(ui.Cmd, ui.KeyL):
		on := false
		for _, p := range a.selectedItems(b) {
			on = on || !p.Locked
		}
		a.edit(b, func(q *Placement, _ *Media) { q.Locked = on })
	case c.Shortcut(ui.Cmd, ui.KeyBracketRight):
		a.layer(b, 2)
	case c.Shortcut(ui.Cmd, ui.KeyBracketLeft):
		a.layer(b, -2)
	case c.Shortcut(0, ui.KeyBracketRight):
		a.layer(b, 1)
	case c.Shortcut(0, ui.KeyBracketLeft):
		a.layer(b, -1)
	case c.Shortcut(0, ui.KeyR):
		a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot + 15) })
	case c.Shortcut(ui.Shift, ui.KeyR):
		a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot - 15) })
	case c.Shortcut(0, ui.KeyH):
		a.edit(b, func(q *Placement, _ *Media) { q.Flip = !q.Flip })
	case c.Shortcut(ui.Shift, ui.Key1):
		a.flyFit(b, cm, nil)
	case c.Shortcut(ui.Shift, ui.Key2):
		a.flyFit(b, cm, cv.sel)
	case c.Shortcut(ui.Cmd, ui.Key0):
		cm.zoomAt(1/cm.zoom, sb.W/2, vh/2)
	case c.Shortcut(ui.Cmd, ui.KeyEqual), c.Shortcut(0, ui.KeyEqual):
		cm.zoomAt(1.25, sb.W/2, vh/2)
	case c.Shortcut(ui.Cmd, ui.KeyMinus), c.Shortcut(0, ui.KeyMinus):
		cm.zoomAt(0.8, sb.W/2, vh/2)
	// The wall takes the focus as it is clicked, which takes Return.
	case c.Shortcut(0, ui.KeyEnter), stage.Shortcut(0, ui.KeyEnter):
		if items := a.selectedItems(b); len(items) > 0 {
			list := a.boardMedia(b)
			a.openViewer(list, indexIn(list, items[0].MediaID), false)
		}
	}
	// Arrows nudge what is chosen, Shift by ten.
	for _, d := range []struct {
		key    ui.Key
		dx, dy float32
	}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
		step := float32(1)
		hit := c.Shortcut(0, d.key)
		if !hit && c.Shortcut(ui.Shift, d.key) {
			hit, step = true, 10
		}
		if hit && len(cv.sel) > 0 {
			if !c.ShortcutRepeated() {
				a.checkpoint(b)
			}
			for _, p := range a.selectedItems(b) {
				if !p.Locked {
					p.X += d.dx * step
					p.Y += d.dy * step
				}
			}
			a.store.save()
		}
	}
	// Alt and a digit set the frame of what is chosen.
	for i := range frames {
		if c.Shortcut(ui.Alt, ui.Key1+ui.Key(i)) {
			a.edit(b, func(q *Placement, _ *Media) { q.Frame = Frame(i) })
		}
	}
}

// dropOnCanvas adds dropped files to the library and pins them where they
// fell; folders join the library.
func (a *app) dropOnCanvas(b *Board, files []string, at ui.Point) {
	var loose, other []string
	for _, f := range files {
		if _, ok := kindOf(f); ok {
			loose = append(loose, f)
		} else {
			other = append(other, f)
		}
	}
	if len(other) > 0 {
		a.addPaths(other)
	}
	if len(loose) == 0 {
		return
	}
	for _, f := range loose {
		if !slices.Contains(a.store.Loose, f) {
			a.store.Loose = append(a.store.Loose, f)
		}
	}
	a.scanFiles(loose, func(found []*Media) {
		var ids []string
		for _, m := range found {
			ids = append(ids, m.ID)
		}
		a.place(b, ids, at)
	})
	a.store.save()
}

func indexIn(list []*Media, id string) int {
	for i, m := range list {
		if m.ID == id {
			return i
		}
	}
	return 0
}

// wallVideosChanged makes the setting of wall videos hold for every item,
// forgetting those played or paused on their own.
func (a *app) wallVideosChanged() {
	for _, b := range a.store.Boards {
		for i := range b.Items {
			b.Items[i].Play = PlayDefault
		}
	}
}

// plays reports whether an item that moves plays on its wall.
func (a *app) plays(p *Placement) bool {
	switch p.Play {
	case PlayOn:
		return true
	case PlayOff:
		return false
	}
	return a.set().WallVideos
}

// togglePlayback plays the items given that move, or pauses them if any
// plays.
func (a *app) togglePlayback(b *Board, uids map[string]bool) {
	var items []*Placement
	anyPlays := false
	for i := range b.Items {
		p := &b.Items[i]
		if m := a.itemMedia(p); m != nil && m.Kind.moves() && uids[p.UID] {
			items = append(items, p)
			anyPlays = anyPlays || a.plays(p)
		}
	}
	for _, p := range items {
		p.Play = PlayOn
		if anyPlays {
			p.Play = PlayOff
		}
	}
	if len(items) > 0 {
		a.store.save()
	}
}

// hasMovingChoice reports whether a video or GIF is chosen.
func (a *app) hasMovingChoice(b *Board) bool {
	return len(a.cv.sel) > 0 && len(a.movingItems(b)) > 0
}

// movingItems returns the UIDs of a wall's videos and GIFs: those chosen,
// else all.
func (a *app) movingItems(b *Board) map[string]bool {
	out := map[string]bool{}
	for _, p := range b.Items {
		if m := a.itemMedia(&p); m != nil && m.Kind.moves() && (len(a.cv.sel) == 0 || a.cv.sel[p.UID]) {
			out[p.UID] = true
		}
	}
	return out
}

// playButton is the button over a video or GIF of a wall that plays and
// pauses it, shown while the pointer is on the item; a paused item keeps
// a small mark in its corner.
func (a *app) playButton(c *ui.Context, b *Board, p *Placement, bx box, cm *camera, inset float32, plays, hovered bool, screenW float32) {
	white := ui.RGB(255, 255, 255)
	z := cm.zoom
	if hovered && screenW > 110 {
		s := min(46, screenW*0.28) / z
		picH := bx.H - 2*inset
		if p.Frame == FramePolaroid {
			picH = (bx.W - 2*inset) / max(a.itemMedia(p).Aspect(), 0.01)
		}
		ic, label := icPause, tip(msg.Pause(), "K")
		if !plays {
			ic, label = icPlay, tip(msg.Play(), "K")
		}
		// A box, not a button: it takes no focus, which would have Space
		// press it as well as play the chosen items.
		btn := ui.Box(c.Key("playpause")).Cursor(ui.CursorPointer).Absolute().Left(bx.W/2-s/2).Top(inset+picH/2-s/2).Size(s, s).
			Radius(s/2).Center().Background(ui.RGBA(0, 0, 0, 0.42)).Border(1/z, ui.RGBA(255, 255, 255, 0.25)).
			Label(label).Tooltip(label)
		if btn.Hovered() {
			btn.Background(ui.RGBA(0, 0, 0, 0.6))
		}
		btn.Transition(ui.ElementTransition{Colors: true, Enter: &ui.Motion{Opacity: 0, Scale: 0.8}, Exit: &ui.Motion{Opacity: 0, Scale: 0.8},
			Duration: 140 * time.Millisecond})
		btn.Children(func() { ui.Icon(c, ic).Size(s*0.42, s*0.42).TextColor(white) })
		if btn.Clicked() {
			a.togglePlayback(b, map[string]bool{p.UID: true})
		}
		return
	}
	if !plays && screenW > 90 {
		ui.Icon(c, icPlay).Size(12/z, 12/z).TextColor(ui.RGBA(255, 255, 255, 0.9)).
			Absolute().Top(inset + 8/z).Left(inset + 8/z).PassThrough()
	}
}
