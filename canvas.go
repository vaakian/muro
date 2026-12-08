package main

import (
	msg "github.com/vaakian/muro/locales"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"time"

	s "github.com/egoist/mygo/style"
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

// at is where the camera is.
func (cm *camera) at() [3]float32 { return [3]float32{cm.tx, cm.ty, cm.zoom} }

// toScreen is where a point of the canvas shows, in the stage.
func (cm *camera) toScreen(x, y float32) (float32, float32) {
	return x*cm.zoom + cm.tx, y*cm.zoom + cm.ty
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
	pan     *ui.Point // where a pan by the pointer last was, on the stage
	guides  []guide
	// hover is the item under the pointer, and dragOver whether media are
	// dragged over the wall; fileAt is where files dragged from Finder
	// are, in the window.
	hover    string
	dragOver bool
	fileAt   ui.Point
	// stage is the wall's element, and glider the loop gliding its camera.
	stage  ui.Element
	glider *ui.FrameLoop
	// index finds an item of a board by its UID (placement).
	index map[string]int

	hist map[string]*history
	clip []Placement

	// animUntil is when the items stop gliding to the places an edit gave
	// them; edits by the pointer never glide.
	animUntil time.Time
	// animCam is the camera as the edit began: the items glide only while
	// it stays, and follow it exactly as it moves.
	animCam [3]float32

	arrangeOpen *ui.Signal[bool]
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
	from, to ui.Point // in canvas units
	base     map[string]bool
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
func (a *app) animate() {
	a.cv.animUntil = time.Now().Add(700 * time.Millisecond)
	if cm := a.cams[a.board().ID]; cm != nil {
		a.cv.animCam = cm.at()
	}
	if a.c != nil {
		// The items stop gliding as it ends, and follow the pointer again.
		a.c.After(720*time.Millisecond, a.dirty)
	}
}

func (cv *canvas) animating() bool { return time.Now().Before(cv.animUntil) }

func newCanvas() *canvas {
	return &canvas{sel: map[string]bool{}, hist: map[string]*history{}, seed: rand.Uint64(), arrangeOpen: ui.NewSignal(false)}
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

// placement returns the item of b with uid, or nil.
func (a *app) placement(b *Board, uid string) *Placement {
	if i, ok := a.cv.index[uid]; ok && i < len(b.Items) && b.Items[i].UID == uid {
		return &b.Items[i]
	}
	if a.cv.index == nil {
		a.cv.index = map[string]int{}
	}
	clear(a.cv.index)
	for i := range b.Items {
		a.cv.index[b.Items[i].UID] = i
	}
	if i, ok := a.cv.index[uid]; ok {
		return &b.Items[i]
	}
	return nil
}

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
	if g := a.cv.glider; g != nil {
		g.Start()
	}
}

// place puts media on a board about a point of its canvas, as a masonry
// when there are several, and chooses them.
func (a *app) place(b *Board, ids []string, at ui.Point) {
	if len(ids) == 0 {
		return
	}
	a.checkpoint(b)
	a.animate()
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
	a.animate()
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

// Looks of the wall.
var (
	absFill    = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
	guideColor = s.Hex("#ff5d8f")
	// An item glides to where an edit put it, and comes and goes with a
	// fade, but follows the pointer exactly: naming Colors alone keeps its
	// place, size and turn unanimated.
	itemGlide = ui.Animate(&ui.Transition{Position: true, Size: true, Pose: true, Opacity: true, Colors: true})
	itemStill = ui.Animate(&ui.Transition{Colors: true})
	itemEnter = s.Of(s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
	fadeInOut = s.Of(s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Colors: true}))
)

// canvasView is the wall shown, as a free canvas: items anywhere, at any
// size and turn, in layers, moved, resized and turned with the pointer,
// the canvas panned and zoomed as a whiteboard.
func (a *app) canvasView() {
	a.canvasKeys()
	rebuild(a, func() string { return a.board().ID }, a.wallView)
}

// wallView is the canvas of the wall id.
func (a *app) wallView(id string) {
	cv := a.cv
	b := func() *Board { return a.boardOf(id) }
	cm := a.cams[id]
	if cm == nil {
		cm = &camera{zoom: 1}
		a.cams[id] = cm
	}
	// The camera glides to a goal frame by frame.
	cv.glider = ui.OnFrame(func(ui.Frame) bool {
		going := cm.glide()
		a.dirty()
		return going
	})
	ui.OnCleanup(func() { cv.glider = nil })

	stage := ui.Box().Focusable().FocusRing(false).Ref(&cv.stage).
		Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Overflow(s.Clip),
			s.Cursor(func() s.CursorShape {
				a.r()
				switch {
				case cv.pan != nil:
					return s.CursorGrabbing
				case a.spaceHeld():
					return s.CursorGrab
				}
				return s.CursorDefault
			}))
	size := stage.Size()
	ui.Watch(size.Get, func(sz, _ ui.Size) {
		if sz.Width <= 0 {
			return
		}
		cv.stageBounds = stage.Bounds()
		if !cm.fitted {
			a.fitCanvas(b(), cm, sz.Width, sz.Height, nil)
			cm.fitted = true
		}
		a.dirty()
	})
	// The grid of dots, drawn again as the camera moves.
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		if !a.set().Grid {
			return
		}
		dot := pal.text.Alpha(0.085)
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
	ui.Effect(func() {
		a.r()
		stage.Repaint()
	})
	stage.OnScroll(actOK(a, func(ev ui.ScrollEvent) bool {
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
	}))
	stage.OnPinch(act(a, func(p ui.Pinch) { cm.zoomAt(p.Scale, p.X, p.Y) }))
	// The empty canvas: a drag chooses with a marquee, or pans with Space
	// or the middle button held.
	stage.OnPointer(act(a, func(ev ui.PointerEvent) { a.stagePointer(b(), cm, ev) }))

	// Files from Finder, and media from the drawer, land where they drop.
	stage.OnFileDragMove(func(at ui.Point) { cv.fileAt = at })
	stage.OnFileDrop(act(a, func(files []string) { a.dropOnCanvas(b(), files, a.worldAt(cm, cv.fileAt)) }))
	stage.OnDrop(act2(a, func(d *dragMedia, at ui.Point) {
		cv.dragOver = false
		a.place(b(), d.ids, a.worldAt(cm, at))
	}))
	stage.OnDragOver(act2(a, func(_ *dragMedia, over bool) { cv.dragOver = over }))

	stage.Children(func() {
		// The items, each placed and scaled by the camera on its own: a
		// point p of the canvas shows at p*zoom + t.
		ui.Box().PassThrough(true).Style(absFill).Children(func() {
			list(a, func() []string { return a.wallShown(b(), cm) }, func(uid string) { a.canvasItem(id, uid, cm) })
		})
		// The canvas, scaled and moved by the camera.
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(1), s.Height(1), s.Origin(0, 0),
			a.dyn(func() s.Attr { return s.Of(s.Scale(cm.zoom), s.X(cm.tx), s.Y(cm.ty)) })).
			Children(func() {
				// The outlines of what is chosen, and the handles of one,
				// over every item.
				list(a, func() []string { return a.chosenItems(b()) }, func(uid string) { a.selectionOverlay(id, uid, cm) })
			})
		// Snap guides, the box around a selection of several, the marquee
		// and the drop target, over the canvas.
		over := ui.Box().PassThrough(true).Style(absFill)
		over.Draw(func(p *ui.Painter, r ui.Rect) { a.drawOverlay(p, r, b(), cm) })
		ui.Effect(func() {
			a.r()
			over.Repaint()
		})
		a.show(func() bool { return len(b().Items) == 0 }, func() {
			ui.Column().PassThrough(true).Style(absFill, s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(s.Width(76), s.Height(76), s.Radius(22), s.Align(s.Center), s.Justify(s.Center), s.Background(pal.accentSoft)).Children(func() {
					ui.Icon(icCanvas).Style(s.Width(36), s.Height(36), s.TextColor(pal.accent))
				})
				ui.Text(msg.WallEmptyTitle()).Style(s.FontSize(21), s.FontWeight(650), s.MarginTop(4))
				ui.Text(msg.WallEmptyHint()).Style(s.TextColor(pal.muted), s.TextAlign(s.Center), s.LineHeight(1.55))
			})
		})
		a.selectionToolbar(id)
		a.canvasToolbar(id, cm)
	})
}

// worldAt is the point of the canvas under a point of the window.
func (a *app) worldAt(cm *camera, win ui.Point) ui.Point {
	if a.cv.stage.Valid() {
		a.cv.stageBounds = a.cv.stage.Bounds()
	}
	sb := a.cv.stageBounds
	return cm.toWorld(win.X-sb.X, win.Y-sb.Y)
}

// spaceHeld reports whether Space is held to pan the wall.
func (a *app) spaceHeld() bool {
	return a.c != nil && a.c.KeyDown(ui.KeySpace) && !a.c.FocusTakesText()
}

// wallShown are the UIDs of b's items in view, or held, in the order of
// their layers.
func (a *app) wallShown(b *Board, cm *camera) []string {
	sb := a.cv.stageBounds
	order := make([]*Placement, 0, len(b.Items))
	for i := range b.Items {
		p := &b.Items[i]
		m := a.itemMedia(p)
		if m == nil {
			continue
		}
		if sb.W > 0 && !a.held(p.UID) {
			// Off screen: not made, but while the pointer holds it.
			ax0, ay0, ax1, ay1 := aabb(p.box(m))
			sx0, sy0 := ax0*cm.zoom+cm.tx, ay0*cm.zoom+cm.ty
			sx1, sy1 := ax1*cm.zoom+cm.tx, ay1*cm.zoom+cm.ty
			if sx0 > sb.W+100 || sy0 > sb.H+100 || sx1 < -100 || sy1 < -100 {
				continue
			}
		}
		order = append(order, p)
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].Z < order[j].Z })
	out := make([]string, len(order))
	for i, p := range order {
		out[i] = p.UID
	}
	return out
}

// chosenItems are the UIDs of b's items chosen, in the order of their
// layers.
func (a *app) chosenItems(b *Board) []string {
	var order []*Placement
	for i := range b.Items {
		if p := &b.Items[i]; a.cv.sel[p.UID] && a.itemMedia(p) != nil {
			order = append(order, p)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].Z < order[j].Z })
	out := make([]string, len(order))
	for i, p := range order {
		out[i] = p.UID
	}
	return out
}

// stagePointer is the pointer on the empty canvas: a drag chooses with a
// marquee, or pans with Space or the middle button held; a click lets go
// of what is chosen.
func (a *app) stagePointer(b *Board, cm *camera, ev ui.PointerEvent) {
	cv := a.cv
	if cv.stage.Valid() {
		cv.stageBounds = cv.stage.Bounds()
	}
	sb := cv.stageBounds
	x, y := ev.Window.X-sb.X, ev.Window.Y-sb.Y
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 2 || (ev.Button == 0 && a.spaceHeld()) {
			cm.goal = nil
			cv.pan = &ui.Point{X: x, Y: y}
			return
		}
		if ev.Button != 0 {
			return
		}
		base := map[string]bool{}
		if ev.Mods&(ui.Shift|ui.Cmd) != 0 {
			for k := range cv.sel {
				base[k] = true
			}
		}
		w := cm.toWorld(x, y)
		cv.marquee = &marqueeOp{from: w, to: w, base: base}
	case ui.PointerMove:
		if cv.pan != nil {
			cm.tx += x - cv.pan.X
			cm.ty += y - cv.pan.Y
			cv.pan = &ui.Point{X: x, Y: y}
			cv.spacePanned = true
			return
		}
		if mq := cv.marquee; mq != nil {
			mq.to = cm.toWorld(x, y)
			a.marqueeSelect(b, mq)
		}
	case ui.PointerRelease, ui.PointerCancel:
		cv.pan = nil
		if mq := cv.marquee; mq != nil {
			if abs(mq.from.X-mq.to.X)*cm.zoom < 3 && abs(mq.from.Y-mq.to.Y)*cm.zoom < 3 {
				cv.sel = mq.base // a click on the canvas
			}
			cv.marquee = nil
		}
	}
}

// marqueeSelect chooses the items the marquee touches, with those chosen
// before it.
func (a *app) marqueeSelect(b *Board, mq *marqueeOp) {
	x0, x1 := min(mq.from.X, mq.to.X), max(mq.from.X, mq.to.X)
	y0, y1 := min(mq.from.Y, mq.to.Y), max(mq.from.Y, mq.to.Y)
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
	a.cv.sel = sel
}

// drawOverlay draws over the canvas the snap guides, the box around a
// selection of several, the marquee, and the wall as a drop target.
func (a *app) drawOverlay(p *ui.Painter, r ui.Rect, b *Board, cm *camera) {
	cv := a.cv
	screen := func(x0, y0, x1, y1 float32) ui.Rect {
		return ui.Rect{X: r.X + x0*cm.zoom + cm.tx, Y: r.Y + y0*cm.zoom + cm.ty, W: (x1 - x0) * cm.zoom, H: (y1 - y0) * cm.zoom}
	}
	for _, g := range cv.guides {
		if g.vertical {
			q := screen(g.at, g.from, g.at, g.to)
			p.Fill(ui.Rect{X: q.X - 0.6, Y: q.Y, W: 1.2, H: q.H}, guideColor, 0)
		} else {
			q := screen(g.from, g.at, g.to, g.at)
			p.Fill(ui.Rect{X: q.X, Y: q.Y - 0.6, W: q.W, H: 1.2}, guideColor, 0)
		}
	}
	if items := a.selectedItems(b); len(items) > 1 && (cv.drag == nil || !cv.drag.moved) && cv.marquee == nil {
		var bs []box
		for _, it := range items {
			x0, y0, x1, y1 := aabb(it.box(a.itemMedia(it)))
			bs = append(bs, box{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
		}
		x0, y0, x1, y1 := bounds(bs)
		q := screen(x0, y0, x1, y1)
		p.Border(ui.Rect{X: q.X - 8, Y: q.Y - 8, W: q.W + 16, H: q.H + 16}, pal.accent.Alpha(0.6), 1, 6)
	}
	if mq := cv.marquee; mq != nil {
		q := screen(min(mq.from.X, mq.to.X), min(mq.from.Y, mq.to.Y), max(mq.from.X, mq.to.X), max(mq.from.Y, mq.to.Y))
		p.Fill(q, pal.accent.Alpha(0.1), 2)
		p.Border(q, pal.accent.Alpha(0.7), 1, 2)
	}
	if cv.dragOver {
		q := ui.Rect{X: r.X + 6, Y: r.Y + 6, W: r.W - 12, H: r.H - 12}
		p.Fill(q, pal.accent.Alpha(0.05), 14)
		p.Border(q, pal.accent, 2, 14)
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

// frameLook is how an item's frame shows: the radius of its picture, the
// inset of a polaroid's, and its shadow.
func frameLook(p *Placement, bx box, zoom float32) (radius, inset float32, sh s.BoxShadow) {
	switch p.Frame {
	case FrameRounded:
		radius = bx.W * 0.045
	case FrameCircle:
		radius = bx.W / 2
	case FramePolaroid:
		inset = bx.W * polaroidPad
	case FrameFloat:
		radius = bx.W * 0.02
	}
	sa, sb := float32(0.25), float32(14)
	switch p.Frame {
	case FramePlain:
		sa, sb = 0.18, 8
	case FrameFloat:
		sa, sb = 0.5, 44
	}
	u := 1 / max(zoom, 0.25) // keep shadows visible far out
	return radius, inset, s.BoxShadow{Y: sb / 3 * u, Blur: sb * u, Color: s.RGBA(0, 0, 0, sa)}
}

// canvasItem makes the item uid of the wall id.
func (a *app) canvasItem(id, uid string, cm *camera) {
	cv := a.cv
	b := func() *Board { return a.boardOf(id) }
	p0 := a.placement(b(), uid)
	if p0 == nil {
		return
	}
	m := a.itemMedia(p0)
	if m == nil {
		return
	}
	// item returns the placement as it is now; an empty one as it goes.
	item := func() *Placement {
		if p := a.placement(b(), uid); p != nil {
			return p
		}
		return &Placement{UID: uid, MediaID: m.ID, W: 1}
	}
	hovered := func() bool { return cv.hover == uid && cv.drag == nil && cv.marquee == nil }
	key := "w:" + uid

	el := ui.Box().Label(m.Name).Style(itemEnter, a.dyn(func() s.Attr {
		p := item()
		bx := p.box(m)
		held := a.held(uid)
		radius, _, sh := frameLook(p, bx, cm.zoom)
		t := itemStill
		if cv.animating() && !held && cm.at() == cv.animCam {
			t = itemGlide
		}
		look := s.Of(s.Radius(radius), s.Shadow(sh))
		if p.Frame == FramePolaroid {
			look = s.Of(s.Background(s.Hex("#fbfaf7")), s.Radius(bx.W*0.008), s.Shadow(sh))
		}
		cursor := s.CursorDefault
		if held {
			cursor = s.CursorGrabbing
		}
		// Laid out at its size on the canvas, centered where it shows, and
		// scaled there by the camera's zoom: a view of the platform in it
		// is placed by its box before the scale, which must be on screen.
		cx, cy := cm.toScreen(p.X+bx.W/2, p.Y+bx.H/2)
		return s.Of(s.Position(s.Absolute), s.Left(cx-bx.W/2), s.Top(cy-bx.H/2), s.Width(bx.W), s.Height(bx.H),
			s.Scale(cm.zoom), s.Rotate(p.Rot), look, s.Cursor(cursor), t)
	}))
	// No lift, no raise and no motion while the pointer holds it, nor as it
	// lets go: the item stays exactly where the pointer put it.
	el.OnHover(func(in bool) {
		if in {
			cv.hover = uid
		} else if cv.hover == uid {
			cv.hover = ""
		}
		a.dirty()
	})
	el.OnPointer(act(a, func(ev ui.PointerEvent) { a.itemPointer(b(), cm, uid, m, ev) }))
	el.ContextMenu(func(mn *ui.Menu) {
		if !cv.sel[uid] {
			cv.sel = map[string]bool{uid: true}
			a.dirty()
		}
		a.itemMenu(mn, b(), item(), m)
	})
	ui.OnCleanup(func() {
		// An item gone as the pointer holds it lets go.
		if cv.drag != nil && cv.drag.press == uid {
			cv.drag = nil
			cv.guides = nil
		}
		if cv.hover == uid {
			cv.hover = ""
		}
	})

	el.Children(func() {
		pic := ui.Box().Style(s.Overflow(s.Clip), s.Background(placeholderColor(m.ID)), a.dyn(func() s.Attr {
			p := item()
			bx := p.box(m)
			radius, inset, _ := frameLook(p, bx, cm.zoom)
			var place s.Attr = absFill
			if p.Frame == FramePolaroid {
				w := bx.W - 2*inset
				place = s.Of(s.Position(s.Absolute), s.Left(inset), s.Top(inset), s.Width(w), s.Height(w/m.Aspect()))
			}
			flip := float32(1)
			if p.Flip {
				flip = -1
			}
			return s.Of(place, s.Radius(radius), s.ScaleX(flip))
		}))
		pic.Children(func() {
			// The poster, until a frame of the video shows over it.
			ui.Image(func() ui.ImageSource {
				a.r()
				p := item()
				if h := a.wallHDR[key]; h != nil && !h.failed && h.st.Shown && !a.modal() {
					return nil
				}
				if pl := a.play.peek(key); pl != nil && pl.Ready() {
					return nil
				}
				if bmp := a.pics.get(m, sizeFor(p.W*cm.zoom*2)); bmp != nil {
					return bmp
				}
				return nil
			}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), ui.Animate(&ui.Transition{Colors: true, Match: picMatch{m.ID}}))
			if m.Kind.moves() {
				a.itemVideo(item, m, key)
			}
		})
		if m.HDR {
			a.itemHDR(item, m, cm, key)
		}
		a.itemName(item, m, cm, hovered)
		if m.Kind.moves() {
			a.playButton(id, item, m, cm, hovered)
		}
		a.show(func() bool { p := item(); return p.Locked && (cv.hover == uid || cv.sel[uid]) }, func() {
			ui.Text(msg.ItemLocked()).PassThrough(true).Style(s.FontWeight(600), s.TextColor(white), s.Background(s.RGBA(0, 0, 0, 0.55)),
				a.dyn(func() s.Attr {
					z := cm.zoom
					return s.Of(s.FontSize(10/z), s.Position(s.Absolute), s.Top(6/z), s.Right(6/z), s.Padding(2/z, 6/z), s.Radius(4/z))
				}))
		})
		a.show(func() bool { return hovered() && !cv.sel[uid] }, func() {
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.BorderColor(pal.accent.Alpha(0.5)), a.dyn(func() s.Attr {
				p := item()
				radius, _, _ := frameLook(p, p.box(m), cm.zoom)
				o := 2 / cm.zoom
				return s.Of(s.Top(-o), s.Left(-o), s.Right(-o), s.Bottom(-o), s.BorderWidth(1.5/cm.zoom), s.Radius(radius+o))
			}))
		})
	})
}

// itemPointer is the pointer on an item: a press chooses it, and a drag
// moves what is chosen; a double click opens it.
func (a *app) itemPointer(b *Board, cm *camera, uid string, m *Media, ev ui.PointerEvent) {
	cv := a.cv
	if cv.pan != nil || (ev.Kind == ui.PointerPress && (ev.Button == 2 || (ev.Button == 0 && a.spaceHeld()))) {
		a.stagePointer(b, cm, ev)
		return
	}
	w := a.worldAt(cm, ev.Window)
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if ev.Clicks == 2 {
			list := a.boardMedia(b)
			a.openViewer(list, indexIn(list, m.ID), false)
			return
		}
		if cv.drag != nil || cv.resize != nil || cv.rotate != nil {
			return
		}
		clickOnly := a.choose(ev.Mods, uid)
		if !cv.sel[uid] {
			return
		}
		op := &moveOp{press: uid, from: w, start: map[string]ui.Point{}, clickOnly: clickOnly}
		for i := range b.Items {
			q := &b.Items[i]
			if cv.sel[q.UID] && !q.Locked {
				op.start[q.UID] = ui.Point{X: q.X, Y: q.Y}
			}
		}
		cv.drag = op
		cv.animUntil = time.Time{} // the pointer moves it, as it is
	case ui.PointerMove:
		if cv.drag != nil && cv.drag.press == uid {
			a.updateMove(b, cm, w, ev.Mods)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if cv.drag != nil && cv.drag.press == uid {
			a.endMove(b)
		}
	}
}

// itemVideo is the video of an item that moves, in native UI's player,
// unless the system's plays it in HDR (itemHDR); a paused item keeps its
// player, which shows the frame it stopped at.
func (a *app) itemVideo(item func() *Placement, m *Media, key string) {
	cv := a.cv
	uid := item().UID
	rebuild(a, func() *ui.VideoPlayer {
		if a.itemHDRPlayer(item, m, key) != nil || !(a.plays(item()) || a.play.has(key)) {
			return nil
		}
		return a.play.get(a, key, m)
	}, func(pl *ui.VideoPlayer) {
		if pl == nil {
			return
		}
		ui.Video(pl).Fit(ui.Cover).Style(absFill)
		ui.Watch(func() [2]bool {
			a.r()
			return [2]bool{a.plays(item()), !(cv.hover == uid && len(cv.sel) == 1 && cv.sel[uid])}
		}, func(v, _ [2]bool) {
			pl.SetMuted(v[1])
			switch {
			case v[0] && !pl.Playing() && !pl.Ended():
				pl.Play()
			case !v[0] && pl.Playing():
				pl.Pause()
			}
		})
	})
}

// itemHDRPlayer is the system's player of an item's HDR video, which
// plays it in HDR, or nil: for a video that is not HDR, one past the
// limit, or without the native module, which play the tone mapped copy.
func (a *app) itemHDRPlayer(item func() *Placement, m *Media, key string) *wallHDR {
	if m.HDR && (a.plays(item()) || a.wallHDR[key] != nil) {
		return a.wallPlayer(key, m)
	}
	return nil
}

// itemHDR shows the system's player of an item's HDR video, over its
// picture, as bright as the screen allows.
func (a *app) itemHDR(item func() *Placement, m *Media, cm *camera, key string) {
	cv := a.cv
	uid := item().UID
	rebuild(a, func() *wallHDR { return a.itemHDRPlayer(item, m, key) }, func(h *wallHDR) {
		if h == nil {
			return
		}
		// The system's view shows over the item's picture, and turns and
		// mirrors the video inside it to match the item; what paints after
		// it shows over it, its children first. MyGo places a view of the
		// platform, and cuts it, by its box before poses (1.0.0-beta.4): it
		// is laid out at the size it shows and scaled back by the zoom, so
		// that box is where it shows, outside the picture's clip.
		// A modal dialog's scrim does not dim views of the platform: under
		// one, the poster stands in for the video. It stays opaque, as the
		// window places no view it does not paint.
		a.show(func() bool { return !a.modal() }, func() {
			ui.NativeView(h.view).PassThrough(true).Style(a.dyn(func() s.Attr {
				p := item()
				bx := p.box(m)
				radius, inset, _ := frameLook(p, bx, cm.zoom)
				x, y, w, hh := float32(0), float32(0), bx.W, bx.H
				if p.Frame == FramePolaroid {
					x, y, w = inset, inset, bx.W-2*inset
					hh = w / m.Aspect()
				}
				z := cm.zoom
				sw, sh := w*z, hh*z
				return s.Of(s.Position(s.Absolute), s.Left(x+(w-sw)/2), s.Top(y+(hh-sh)/2), s.Width(sw), s.Height(sh),
					s.Scale(1/z), s.Radius(radius*z))
			})).Children(func() {
				// The poster, until a frame shows.
				ui.Image(func() ui.ImageSource {
					a.r()
					if h.st.Shown {
						return nil
					}
					if bmp := a.pics.get(m, sizeFor(item().W*cm.zoom*2)); bmp != nil {
						return bmp
					}
					return nil
				}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), a.dyn(func() s.Attr {
					return s.ScaleX(b2f(item().Flip, -1, 1))
				}))
				pointerCover()
			})
		})
		type want struct {
			playing, muted      bool
			rot, aspect, radius float64
			flip                bool
		}
		ui.Watch(func() want {
			a.r()
			p := item()
			bx := p.box(m)
			aspect := float64(bx.W / bx.H)
			// The hole the view shows through is cut to the frame, but the
			// view covers the item's bounds on screen, and shows through
			// the holes of the HDR items under it too: the video is cut
			// to the frame itself.
			r, _, _ := frameLook(p, bx, cm.zoom)
			radius := float64(r / bx.W)
			if p.Frame == FramePolaroid {
				aspect, radius = float64(m.Aspect()), 0
			}
			return want{
				// Under the viewer it waits, paused.
				playing: a.plays(p) && a.viewer == nil && !a.modal(),
				muted:   !(cv.hover == uid && len(cv.sel) == 1 && cv.sel[uid]),
				rot:     float64(p.Rot), aspect: aspect, radius: radius, flip: p.Flip,
			}
		}, func(v, _ want) {
			h.setMuted(v.muted)
			h.setPlaying(v.playing)
			h.setTurn(v.rot, v.flip, v.aspect, v.radius)
		})
	})
}

// selectionOverlay outlines a chosen item, with the handles that resize
// and turn it when it is chosen alone.
func (a *app) selectionOverlay(id, uid string, cm *camera) {
	cv := a.cv
	b := func() *Board { return a.boardOf(id) }
	p0 := a.placement(b(), uid)
	if p0 == nil {
		return
	}
	m := a.itemMedia(p0)
	item := func() *Placement {
		if p := a.placement(b(), uid); p != nil {
			return p
		}
		return &Placement{UID: uid, MediaID: m.ID, W: 1}
	}
	radiusOf := func(p *Placement, bx box) float32 {
		if p.Frame == FramePolaroid {
			return 0
		}
		r, _, _ := frameLook(p, bx, 1)
		return r
	}
	ui.Box().PassThrough(true).Style(s.ZIndex(200000), a.dyn(func() s.Attr {
		p := item()
		bx := p.box(m)
		t := ui.Animate(nil)
		if cv.animating() && !a.held(uid) {
			t = ui.Animate(&ui.Transition{Position: true, Size: true, Pose: true})
		}
		return s.Of(s.Position(s.Absolute), s.Left(p.X), s.Top(p.Y), s.Width(bx.W), s.Height(bx.H), s.Rotate(p.Rot), t)
	})).Children(func() {
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), a.dyn(func() s.Attr {
			p := item()
			o := 2 / cm.zoom
			col, w := pal.accent, float32(1.5)
			if len(cv.sel) > 1 {
				col, w = pal.accent.Alpha(0.55), 1
			}
			return s.Of(s.Top(-o), s.Left(-o), s.Right(-o), s.Bottom(-o), s.BorderWidth(w/cm.zoom), s.BorderColor(col),
				s.Radius(radiusOf(p, p.box(m))+o))
		}))
		a.show(func() bool {
			p := item()
			return len(cv.sel) == 1 && !p.Locked && !(a.held(uid) && cv.drag != nil)
		}, func() { a.handles(b, item, m, cm) })
	})
}

// choose updates the selection for a press on an item: Shift or Cmd
// toggle it, else it alone is chosen, unless already among several, which
// clickOnly reports, as a click without a drag then chooses it alone.
func (a *app) choose(mods ui.Modifiers, uid string) (clickOnly bool) {
	cv := a.cv
	switch {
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
func (a *app) itemName(item func() *Placement, m *Media, cm *camera, hovered func() bool) {
	name := trimExt(m.Name)
	const (
		hidden = iota
		strip
		chip
		shade
	)
	rebuild(a, func() int {
		p := item()
		show := false
		switch a.set().Names {
		case NamesAlways:
			show = true
		case NamesHover:
			show = hovered()
		}
		if !show || p.W*cm.zoom < 90 {
			return hidden
		}
		switch p.Frame {
		case FramePolaroid:
			return strip
		case FrameCircle:
			// A circle's foot is too narrow for a shade: a chip instead.
			return chip
		}
		return shade
	}, func(k int) {
		switch k {
		case strip:
			ui.Text(name).PassThrough(true).Style(fadeInOut, s.TextColor(s.Hex("#55524c")), s.SingleLine(true), a.dyn(func() s.Attr {
				p := item()
				inset := p.W * polaroidPad
				return s.Of(s.FontSize(p.W*0.045), s.Position(s.Absolute), s.Left(inset*1.4), s.Right(inset*1.4), s.Bottom(p.W*polaroidBottom*0.34))
			}))
		case chip:
			ui.Box().PassThrough(true).Style(fadeInOut, s.Background(s.RGBA(0, 0, 0, 0.5)), a.dyn(func() s.Attr {
				p := item()
				bx := p.box(m)
				fs := min(11.5/cm.zoom, bx.W*0.07)
				return s.Of(s.Position(s.Absolute), s.Left(bx.W*0.2), s.Right(bx.W*0.2), s.Bottom(bx.H*0.1), s.Padding(fs*0.3, fs*0.7), s.Radius(fs))
			})).Children(func() {
				ui.Text(name).PassThrough(true).Style(s.FontWeight(550), s.TextColor(s.RGBA(255, 255, 255, 0.95)), s.SingleLine(true), s.TextAlign(s.Center),
					s.FontSize(a.num(func() float32 { return min(11.5/cm.zoom, item().W*0.07) })))
			})
		case shade:
			// The size of the text on the screen stays about the same as
			// the wall zooms, but never outgrows the item.
			ui.Box().PassThrough(true).Style(fadeInOut, s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
				ui.GradientFill(ui.LinearGradient{Angle: 180, From: s.RGBA(0, 0, 0, 0), To: s.RGBA(0, 0, 0, 0.55)}),
				a.dyn(func() s.Attr {
					p := item()
					radius, _, _ := frameLook(p, p.box(m), cm.zoom)
					fs := min(11.5/cm.zoom, p.W*0.07)
					return s.Of(s.Height(fs*3.2), s.Radius(0, 0, radius, radius))
				})).Children(func() {
				ui.Text(name).PassThrough(true).Style(s.FontWeight(550), s.TextColor(s.RGBA(255, 255, 255, 0.95)), s.SingleLine(true),
					a.dyn(func() s.Attr {
						fs := min(11.5/cm.zoom, item().W*0.07)
						pad := fs * 0.8
						return s.Of(s.FontSize(fs), s.Position(s.Absolute), s.Left(pad), s.Right(pad), s.Bottom(pad*0.8))
					}))
			})
		}
	})
}

// handles are the corners that resize the item chosen and the knob above
// it that turns it.
func (a *app) handles(b func() *Board, item func() *Placement, m *Media, cm *camera) {
	cv := a.cv
	uid := item().UID
	// The cursors of the corners, turned with the item.
	diag := [2]s.CursorShape{s.CursorResizeNWSE, s.CursorResizeNESW}
	for i, d := range [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
		ui.Box().Style(s.Background(white), s.BorderColor(pal.accent), a.dyn(func() s.Attr {
			p := item()
			bx := p.box(m)
			hs := 11 / cm.zoom
			turn := int(math.Round(float64(normDeg(p.Rot))/90)) & 1
			return s.Of(s.Position(s.Absolute), s.Left(d[0]*bx.W-hs/2), s.Top(d[1]*bx.H-hs/2), s.Width(hs), s.Height(hs),
				s.Radius(hs/2), s.BorderWidth(1.5/cm.zoom), s.Cursor(diag[(i+turn)&1]),
				s.Shadow(s.BoxShadow{Y: 1 / cm.zoom, Blur: 3 / cm.zoom, Color: s.RGBA(0, 0, 0, 0.3)}))
		})).OnPointer(act(a, func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 && cv.resize == nil && cv.drag == nil {
					p := item()
					cv.animUntil = time.Time{}
					cv.resize = &resizeOp{uid: uid, corner: i, anchor: corners(p.box(m))[(i+2)%4], rot: p.Rot}
					a.checkpoint(b())
				}
			case ui.PointerMove:
				if cv.resize != nil && cv.resize.uid == uid {
					a.updateResize(b(), a.worldAt(cm, ev.Window))
				}
			case ui.PointerRelease, ui.PointerCancel:
				if cv.resize != nil {
					cv.resize = nil
					a.store.save()
				}
			}
		}))
	}
	// The knob, on a stem above the top edge.
	ui.Box().PassThrough(true).Style(s.Background(pal.accent), a.dyn(func() s.Attr {
		bx := item().box(m)
		stem := 22 / cm.zoom
		return s.Of(s.Position(s.Absolute), s.Left(bx.W/2-0.75/cm.zoom), s.Top(-stem), s.Width(1.5/cm.zoom), s.Height(stem))
	}))
	ui.Box().Tooltip(msg.RotateKnobTip()).Style(s.Background(pal.accent), s.BorderColor(white), s.Cursor(s.CursorCrosshair), a.dyn(func() s.Attr {
		bx := item().box(m)
		stem, ks := 22/cm.zoom, 14/cm.zoom
		return s.Of(s.Position(s.Absolute), s.Left(bx.W/2-ks/2), s.Top(-stem-ks), s.Width(ks), s.Height(ks), s.Radius(ks/2),
			s.BorderWidth(2/cm.zoom), s.Shadow(s.BoxShadow{Y: 1 / cm.zoom, Blur: 3 / cm.zoom, Color: s.RGBA(0, 0, 0, 0.3)}))
	})).OnPointer(act(a, func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			p := item()
			if ev.Clicks == 2 {
				cv.rotate = nil
				p.Rot = 0
				a.store.save()
				return
			}
			if cv.rotate == nil && cv.drag == nil {
				bx := p.box(m)
				center := ui.Point{X: bx.cx(), Y: bx.cy()}
				w := a.worldAt(cm, ev.Window)
				cv.animUntil = time.Time{}
				cv.rotate = &rotateOp{uid: uid, center: center, a0: math.Atan2(float64(w.Y-center.Y), float64(w.X-center.X)), rot0: p.Rot}
				a.checkpoint(b())
			}
		case ui.PointerMove:
			if cv.rotate != nil && cv.rotate.uid == uid {
				a.updateRotate(b(), a.worldAt(cm, ev.Window), ev.Mods)
			}
		case ui.PointerRelease, ui.PointerCancel:
			if cv.rotate != nil {
				cv.rotate = nil
				a.store.save()
			}
		}
	}))
}

// updateMove moves the items being dragged, snapping them to the others.
func (a *app) updateMove(b *Board, cm *camera, w ui.Point, mods ui.Modifiers) {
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
	if a.set().Snap && mods&ui.Cmd == 0 {
		var moving, others []box
		var lx, ly []float32
		for i := range b.Items {
			p := &b.Items[i]
			x0, y0, x1, y1 := aabb(p.box(a.itemMedia(p)))
			if st, ok := op.start[p.UID]; ok {
				ox, oy := st.X-p.X, st.Y-p.Y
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
	for uid, st := range op.start {
		if p := a.placement(b, uid); p != nil {
			p.X, p.Y = st.X+dx, st.Y+dy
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
func (a *app) updateResize(b *Board, w ui.Point) {
	op := a.cv.resize
	if op == nil {
		return
	}
	p := a.placement(b, op.uid)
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
}

// updateRotate turns the item about its center as the knob goes round.
func (a *app) updateRotate(b *Board, w ui.Point, mods ui.Modifiers) {
	op := a.cv.rotate
	if op == nil {
		return
	}
	p := a.placement(b, op.uid)
	if p == nil {
		a.cv.rotate = nil
		return
	}
	ang := math.Atan2(float64(w.Y-op.center.Y), float64(w.X-op.center.X))
	deg := float64(normDeg(op.rot0 + float32((ang-op.a0)*180/math.Pi)))
	if mods&ui.Shift != 0 {
		deg = math.Round(deg/15) * 15
	} else if r := math.Round(deg/90) * 90; math.Abs(deg-r) < 2.5 {
		deg = r // a light pull to the square
	}
	p.Rot = normDeg(float32(deg))
}

// itemMenu is an item's context menu.
func (a *app) itemMenu(mn *ui.Menu, b *Board, p *Placement, m *Media) {
	open := func() {
		list := a.boardMedia(b)
		a.openViewer(list, indexIn(list, m.ID), false)
	}
	mn.Item(msg.Open()).OnClick(a.do(open))
	if m.Kind.moves() {
		label := msg.Pause()
		if !a.plays(p) {
			label = msg.Play()
		}
		mn.Item(label).Shortcut(0, ui.KeyK).OnClick(a.do(func() { a.togglePlayback(b, a.movingItems(b)) }))
	}
	mn.Separator()
	mn.Item(msg.BringToFront()).Shortcut(ui.Cmd, ui.KeyBracketRight).OnClick(a.do(func() { a.layer(b, 2) }))
	mn.Item(msg.BringForward()).Shortcut(0, ui.KeyBracketRight).OnClick(a.do(func() { a.layer(b, 1) }))
	mn.Item(msg.SendBackward()).Shortcut(0, ui.KeyBracketLeft).OnClick(a.do(func() { a.layer(b, -1) }))
	mn.Item(msg.SendToBack()).Shortcut(ui.Cmd, ui.KeyBracketLeft).OnClick(a.do(func() { a.layer(b, -2) }))
	mn.Separator()
	mn.Submenu(msg.Frame(), func(sm *ui.Menu) {
		for i, f := range frames {
			sm.Item(f.name()).Checked(p.Frame == Frame(i)).OnClick(a.do(func() {
				a.edit(b, func(q *Placement, _ *Media) { q.Frame = Frame(i) })
			}))
		}
	})
	mn.Submenu(msg.Size(), func(sm *ui.Menu) {
		for _, sz := range []struct {
			n func() string
			w float32
		}{{msg.SizeSmall, 200}, {msg.SizeMedium, 320}, {msg.SizeLarge, 560}, {msg.SizeHuge, 960}} {
			sm.Item(sz.n()).OnClick(a.do(func() {
				a.edit(b, func(q *Placement, m *Media) {
					cx, cy := q.X+q.W/2, q.Y+q.height(m)/2
					q.W = sz.w
					q.X, q.Y = cx-q.W/2, cy-q.height(m)/2
				})
			}))
		}
	})
	mn.Submenu(msg.Rotate(), func(sm *ui.Menu) {
		sm.Item(msg.RotateRight()).OnClick(a.do(func() { a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot + 90) }) }))
		sm.Item(msg.RotateLeft()).OnClick(a.do(func() { a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot - 90) }) }))
		sm.Item(msg.Straighten()).OnClick(a.do(func() { a.edit(b, func(q *Placement, _ *Media) { q.Rot = 0 }) }))
	})
	mn.Item(msg.FlipHorizontally()).Shortcut(0, ui.KeyH).OnClick(a.do(func() {
		a.edit(b, func(q *Placement, _ *Media) { q.Flip = !q.Flip })
	}))
	lock := msg.Lock()
	if p.Locked {
		lock = msg.Unlock()
	}
	on := !p.Locked
	mn.Item(lock).Shortcut(ui.Cmd, ui.KeyL).OnClick(a.do(func() { a.edit(b, func(q *Placement, _ *Media) { q.Locked = on }) }))
	mn.Separator()
	mn.Item(msg.Duplicate()).Shortcut(ui.Cmd, ui.KeyD).OnClick(a.do(func() { a.duplicateSelected(b) }))
	fav := msg.Favorite()
	if a.store.Favorites[m.ID] {
		fav = msg.Unfavorite()
	}
	mn.Item(fav).OnClick(a.do(func() { a.toggleFavorite(m.ID) }))
	mn.Item(msg.RevealInFinder()).OnClick(func() { a.reveal(m) })
	mn.Separator()
	mn.Item(msg.RemoveFromWall()).Shortcut(0, ui.KeyBackspace).OnClick(a.do(func() { a.deleteSelected(b) }))
}

// canvasKeys are the keys of the wall, while it shows under no viewer.
func (a *app) canvasKeys() {
	c := a.c
	cv := a.cv
	// K plays and pauses the videos chosen, or all; so does a tap of Space
	// that didn't pan.
	ui.Watch(func() bool { return c.KeyDown(ui.KeySpace) && !c.FocusTakesText() }, func(down, was bool) {
		switch {
		case down && !was:
			cv.spaceDown, cv.spacePanned = true, false
		case !down && was:
			cv.spaceDown = false
			if b := a.board(); !cv.spacePanned && a.viewer == nil && a.hasMovingChoice(b) {
				a.togglePlayback(b, a.movingItems(b))
			}
		}
		a.dirty()
	})
	a.show(func() bool { return a.viewer == nil }, func() {
		key := func(mods ui.Modifiers, k ui.Key, fn func(b *Board, cm *camera)) {
			ui.Shortcut(mods, k, func() {
				b := a.board()
				cm := a.cams[b.ID]
				if cm == nil {
					return
				}
				fn(b, cm)
				a.dirty()
			})
		}
		zoomBy := func(cm *camera, f float32) {
			sb := cv.stageBounds
			cm.zoomAt(f, sb.W/2, (sb.H-56)/2)
		}
		key(0, ui.KeyP, func(*Board, *camera) { a.run("slideshow") })
		key(0, ui.KeyK, func(b *Board, _ *camera) { a.togglePlayback(b, a.movingItems(b)) })
		key(ui.Cmd, ui.KeyZ, func(b *Board, _ *camera) { a.undo(b) })
		key(ui.Cmd|ui.Shift, ui.KeyZ, func(b *Board, _ *camera) { a.redo(b) })
		key(ui.Cmd, ui.KeyY, func(b *Board, _ *camera) { a.redo(b) })
		key(ui.Cmd, ui.KeyA, func(b *Board, _ *camera) {
			cv.sel = map[string]bool{}
			for _, p := range b.Items {
				cv.sel[p.UID] = true
			}
		})
		key(0, ui.KeyEscape, func(*Board, *camera) { cv.sel = map[string]bool{} })
		key(0, ui.KeyBackspace, func(b *Board, _ *camera) { a.deleteSelected(b) })
		key(0, ui.KeyDelete, func(b *Board, _ *camera) { a.deleteSelected(b) })
		key(ui.Cmd, ui.KeyD, func(b *Board, _ *camera) { a.duplicateSelected(b) })
		key(ui.Cmd, ui.KeyC, func(b *Board, _ *camera) { a.copySelected(b) })
		key(ui.Cmd, ui.KeyX, func(b *Board, _ *camera) {
			a.copySelected(b)
			a.deleteSelected(b)
		})
		key(ui.Cmd, ui.KeyV, func(b *Board, _ *camera) { a.paste(b) })
		key(ui.Cmd, ui.KeyL, func(b *Board, _ *camera) {
			on := false
			for _, p := range a.selectedItems(b) {
				on = on || !p.Locked
			}
			a.edit(b, func(q *Placement, _ *Media) { q.Locked = on })
		})
		key(ui.Cmd, ui.KeyBracketRight, func(b *Board, _ *camera) { a.layer(b, 2) })
		key(ui.Cmd, ui.KeyBracketLeft, func(b *Board, _ *camera) { a.layer(b, -2) })
		key(0, ui.KeyBracketRight, func(b *Board, _ *camera) { a.layer(b, 1) })
		key(0, ui.KeyBracketLeft, func(b *Board, _ *camera) { a.layer(b, -1) })
		key(0, ui.KeyR, func(b *Board, _ *camera) { a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot + 15) }) })
		key(ui.Shift, ui.KeyR, func(b *Board, _ *camera) { a.edit(b, func(q *Placement, _ *Media) { q.Rot = normDeg(q.Rot - 15) }) })
		key(0, ui.KeyH, func(b *Board, _ *camera) { a.edit(b, func(q *Placement, _ *Media) { q.Flip = !q.Flip }) })
		key(ui.Shift, ui.Key1, func(b *Board, cm *camera) { a.flyFit(b, cm, nil) })
		key(ui.Shift, ui.Key2, func(b *Board, cm *camera) { a.flyFit(b, cm, cv.sel) })
		key(ui.Cmd, ui.Key0, func(_ *Board, cm *camera) { zoomBy(cm, 1/cm.zoom) })
		for _, mods := range []ui.Modifiers{0, ui.Cmd} {
			key(mods, ui.KeyEqual, func(_ *Board, cm *camera) { zoomBy(cm, 1.25) })
			key(mods, ui.KeyMinus, func(_ *Board, cm *camera) { zoomBy(cm, 0.8) })
		}
		key(0, ui.KeyEnter, func(b *Board, _ *camera) {
			if items := a.selectedItems(b); len(items) > 0 {
				list := a.boardMedia(b)
				a.openViewer(list, indexIn(list, items[0].MediaID), false)
			}
		})
		// Arrows nudge what is chosen, Shift by ten.
		for _, d := range []struct {
			key    ui.Key
			dx, dy float32
		}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
			for _, step := range []float32{1, 10} {
				mods := ui.Modifiers(0)
				if step > 1 {
					mods = ui.Shift
				}
				key(mods, d.key, func(b *Board, _ *camera) {
					if len(cv.sel) == 0 {
						return
					}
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
				})
			}
		}
		// Alt and a digit set the frame of what is chosen.
		for i := range frames {
			key(ui.Alt, ui.Key1+ui.Key(i), func(b *Board, _ *camera) {
				a.edit(b, func(q *Placement, _ *Media) { q.Frame = Frame(i) })
			})
		}
	})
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
func (a *app) playButton(id string, item func() *Placement, m *Media, cm *camera, hovered func() bool) {
	screenW := func() float32 { return item().W * cm.zoom }
	a.show(func() bool { return hovered() && screenW() > 110 }, func() {
		// A box, not a button: it takes no focus, which would have Space
		// press it as well as play the chosen items.
		label := a.str(func() string {
			if a.plays(item()) {
				return tip(msg.Pause(), "K")
			}
			return tip(msg.Play(), "K")
		})
		size := func() (float32, float32, float32) {
			p := item()
			bx := p.box(m)
			_, inset, _ := frameLook(p, bx, cm.zoom)
			sz := min(46, screenW()*0.28) / cm.zoom
			picH := bx.H - 2*inset
			if p.Frame == FramePolaroid {
				picH = (bx.W - 2*inset) / max(m.Aspect(), 0.01)
			}
			return sz, bx.W/2 - sz/2, inset + picH/2 - sz/2
		}
		ui.Box().Label(label).Tooltip(label).
			Style(s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.RGBA(0, 0, 0, 0.42)), s.BorderColor(s.RGBA(255, 255, 255, 0.25)),
				s.Hover(s.Background(s.RGBA(0, 0, 0, 0.6))),
				s.Enter(s.Opacity(0), s.Scale(0.8)), s.Exit(s.Opacity(0), s.Scale(0.8)),
				ui.Animate(&ui.Transition{Colors: true, Opacity: true, Pose: true, Animation: ui.Animation{Duration: 140 * time.Millisecond}}),
				a.dyn(func() s.Attr {
					sz, x, y := size()
					return s.Of(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(sz), s.Height(sz), s.Radius(sz/2), s.BorderWidth(1/cm.zoom))
				})).
			OnClick(a.do(func() { a.togglePlayback(a.boardOf(id), map[string]bool{item().UID: true}) })).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					a.r()
					if a.plays(item()) {
						return icPause
					}
					return icPlay
				}).Style(s.TextColor(white), a.dyn(func() s.Attr {
					sz, _, _ := size()
					return s.Of(s.Width(sz*0.42), s.Height(sz*0.42))
				}))
			})
	})
	a.show(func() bool { return !(hovered() && screenW() > 110) && !a.plays(item()) && screenW() > 90 }, func() {
		ui.Icon(icPlay).PassThrough(true).Style(s.TextColor(s.RGBA(255, 255, 255, 0.9)), a.dyn(func() s.Attr {
			p := item()
			_, inset, _ := frameLook(p, p.box(m), cm.zoom)
			z := cm.zoom
			return s.Of(s.Width(12/z), s.Height(12/z), s.Position(s.Absolute), s.Top(inset+8/z), s.Left(inset+8/z))
		}))
	})
}
