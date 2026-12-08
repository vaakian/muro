package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	msg "github.com/vaakian/muro/locales"
	"github.com/vaakian/muro/modules/av"
)

func aspects(n int) []float32 {
	out := make([]float32, n)
	pattern := []float32{1.5, 0.8, 1, 1.78, 0.56, 2.4, 1.25}
	for i := range out {
		out[i] = pattern[i%len(pattern)]
	}
	return out
}

func overlaps(a, b rect) bool {
	const e = 0.5
	return a.X+a.W > b.X+e && b.X+b.W > a.X+e && a.Y+a.H > b.Y+e && b.Y+b.H > a.Y+e
}

func checkLayout(t *testing.T, name string, rs []rect, width, height float32) {
	t.Helper()
	for i, r := range rs {
		if r.W <= 0 || r.H <= 0 {
			t.Fatalf("%s: tile %d is empty: %+v", name, i, r)
		}
		if r.X < -0.5 || r.X+r.W > width+0.5 {
			t.Fatalf("%s: tile %d leaves the width %v: %+v", name, i, width, r)
		}
		if r.Y+r.H > height+0.5 {
			t.Fatalf("%s: tile %d below the height %v: %+v", name, i, height, r)
		}
		for j := i + 1; j < len(rs); j++ {
			if overlaps(r, rs[j]) {
				t.Fatalf("%s: tiles %d and %d overlap: %+v %+v", name, i, j, r, rs[j])
			}
		}
	}
}

func TestLayouts(t *testing.T) {
	for _, n := range []int{0, 1, 2, 7, 50, 333} {
		as := aspects(n)
		for _, w := range []float32{300, 1000, 2400} {
			rs, h := layoutMasonry(as, w, 260, 8)
			checkLayout(t, "masonry", rs, w, h)
			rs, h = layoutGrid(n, w, 220, 8)
			checkLayout(t, "grid", rs, w, h)
			rs, h = layoutJustified(as, w, 200, 8)
			checkLayout(t, "justified", rs, w, h)
			rs, h = layoutMosaic(as, func(i int) bool { return i%5 == 0 }, w, 180, 8)
			checkLayout(t, "mosaic", rs, w, h)
			rs = layoutLive(min(n, 16), 1.6, w, 700, 8)
			checkLayout(t, "live", rs, w, 700)
		}
	}
}

// Justified rows fill the width but the last.
func TestJustifiedRowsFill(t *testing.T) {
	rs, _ := layoutJustified(aspects(40), 1000, 200, 8)
	rows := map[float32]float32{}
	for _, r := range rs {
		rows[r.Y] = max(rows[r.Y], r.X+r.W)
	}
	last := rs[len(rs)-1].Y
	for y, right := range rows {
		if y != last && (right < 999 || right > 1001) {
			t.Errorf("row at %v ends at %v", y, right)
		}
	}
}

func TestFitGrid(t *testing.T) {
	cases := []struct {
		n          int
		w, h       float32
		cols, rows int
	}{
		{1, 1600, 900, 1, 1},
		{4, 1600, 900, 2, 2},
		{9, 1600, 900, 3, 3},
		{3, 1600, 500, 3, 1},
	}
	for _, c := range cases {
		cols, rows := fitGrid(c.n, 16.0/9, c.w, c.h, 8)
		if cols != c.cols || rows != c.rows {
			t.Errorf("fitGrid(%d, %vx%v) = %dx%d, want %dx%d", c.n, c.w, c.h, cols, rows, c.cols, c.rows)
		}
	}
}

func TestNaturalLess(t *testing.T) {
	if !naturalLess("img2.jpg", "img10.jpg") || naturalLess("img10.jpg", "img2.jpg") || !naturalLess("a", "b") {
		t.Fatal("natural order")
	}
}

func TestDownscaleAndOrient(t *testing.T) {
	src := writeTestJPEG(t, 1200, 800)
	data, err := makeThumb(src, 300)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ui.DecodeBitmap(data)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := b.Size(); w != 300 || h != 200 {
		t.Fatalf("thumb is %dx%d", w, h)
	}
	w, h, err := probeImage(src)
	if err != nil || w != 1200 || h != 800 {
		t.Fatalf("probe %dx%d %v", w, h, err)
	}
}

// A JPEG of halved chroma shrunk less than twice keeps its colors: its
// chroma planes, smaller than the thumbnail, are stretched, not left with
// gaps of zero (which showed as green stripes on the wall).
func TestDownscaleStretchesChroma(t *testing.T) {
	const w, h = 1200, 800
	data, err := makeThumb(writeTestJPEG(t, w, h), 1024)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != 1024 || b.Dy() != 682 {
		t.Fatalf("thumb is %dx%d", b.Dx(), b.Dy())
	}
	worst := 0
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			// writeTestJPEG's colors at the place the pixel shows.
			sx, sy := x*w/b.Dx(), y*h/b.Dy()
			want := [3]int{sx * 255 / w, sy * 255 / h, 120}
			for i, got := range [3]int{int(r >> 8), int(g >> 8), int(bl >> 8)} {
				worst = max(worst, iabs(got-want[i]))
			}
		}
	}
	if worst > 24 {
		t.Fatalf("a channel is off by %d", worst)
	}
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// newTestApp makes an app of four photos, with no window.
func newTestApp(t *testing.T) (*app, []*Media) {
	t.Helper()
	// Not t.TempDir: the store and the index save in the background, and
	// may write after the test.
	dir, _ := os.MkdirTemp("", "muro-test")
	t.Cleanup(func() { time.AfterFunc(time.Second, func() { os.RemoveAll(dir) }) })
	media := filepath.Join(dir, "media")
	os.MkdirAll(media, 0o755)
	for i, sz := range [][2]int{{1200, 800}, {800, 1200}, {1000, 1000}, {1600, 900}} {
		p := writeTestJPEG(t, sz[0], sz[1])
		os.Rename(p, filepath.Join(media, "photo"+string(rune('a'+i))+".jpg"))
	}
	store := loadStore(filepath.Join(dir, "data"))
	lib := newLibrary(filepath.Join(dir, "cache"))
	a := newApp(store, lib, newPictures(filepath.Join(dir, "cache")))
	var found []*Media
	scan(media, nil, func([]*Media) {}, func(all []*Media) { found = all })
	if len(found) != 4 {
		t.Fatalf("found %d", len(found))
	}
	store.Roots = []string{media}
	lib.merge(media, found)
	return a, found
}

// The window's view runs without a window: a wall is there, the library
// shows in the drawer, media go onto the wall, move, undo, and open.
func TestView(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	b := a.board()
	if !tt.HasText("My Wall") || !tt.HasText("All Media") || !tt.HasText("A blank wall") {
		t.Fatalf("texts %q", tt.Texts())
	}
	// A double-click in the drawer puts the photo on the wall.
	r, ok := tt.Find("photoa.jpg")
	if !ok {
		t.Fatalf("no tile; texts %q", tt.Texts())
	}
	at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tt.ClickAt(at)
	tt.ClickCount(at, 2)
	tt.Frame()
	if len(b.Items) != 1 || !a.cv.sel[b.Items[0].UID] {
		t.Fatalf("items %+v", b.Items)
	}
	tt.Frame()
	tt.Frame()

	// Dragging it moves it, by the pointer's distance over the zoom.
	p := &b.Items[0]
	x0 := p.X
	cm := a.cams[b.ID]
	sb := a.cv.stageBounds
	bx := p.box(a.itemMedia(p))
	cx, cy := sb.X+bx.cx()*cm.zoom+cm.tx, sb.Y+bx.cy()*cm.zoom+cm.ty
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	for i := 1; i <= 10; i++ {
		tt.MoveTo(ui.Point{X: cx + float32(i)*10, Y: cy})
		tt.Frame()
		if a.cv.marquee != nil {
			t.Fatal("dragging an item started a marquee")
		}
	}
	tt.Release(ui.Point{X: cx + 100, Y: cy})
	tt.Frame()
	zoom := a.cams[b.ID].zoom
	if d := b.Items[0].X - x0; d < 100/zoom-2 || d > 100/zoom+2 {
		t.Fatalf("moved by %v at zoom %v", d, zoom)
	}
	// Undo puts it back.
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if b.Items[0].X != x0 {
		t.Fatalf("undo: x %v, want %v", b.Items[0].X, x0)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Frame()
	if b.Items[0].X == x0 {
		t.Fatal("redo did nothing")
	}

	// Return opens it.
	t.Logf("sel %v items %v", a.cv.sel, b.Items)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.viewer == nil {
		t.Fatal("the viewer did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.viewer != nil {
		t.Fatal("Escape did not close the viewer")
	}

	// Delete removes it; undo brings it back.
	a.cv.sel = map[string]bool{b.Items[0].UID: true}
	a.dirty()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if len(b.Items) != 0 {
		t.Fatal("Delete did not remove")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if len(b.Items) != 1 {
		t.Fatal("undo did not restore")
	}

	// A new wall becomes the one shown.
	nb := a.newBoard("Moodboard")
	a.dirty()
	tt.Frame()
	if a.board() != nb || !tt.HasText("Moodboard") {
		t.Fatalf("texts %q", tt.Texts())
	}
	// Every signal is read in a binding, and every effect follows one.
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside bindings: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("effects that follow no signal: %q", e)
	}
	_ = time.Second
}

// Arranging the whole wall in a grid leaves no overlaps, and layering
// orders the items.
func TestWallEditing(t *testing.T) {
	a, found := newTestApp(t)
	b := a.board()
	var ids []string
	for _, m := range found {
		ids = append(ids, m.ID, m.ID)
	}
	a.place(b, ids, ui.Point{})
	if len(b.Items) != 8 {
		t.Fatalf("%d items", len(b.Items))
	}
	for i := range b.Items {
		b.Items[i].X, b.Items[i].Y, b.Items[i].Rot = 0, 0, 10
	}
	a.cv.sel = map[string]bool{}
	for _, tool := range []Tool{ToolGrid, ToolMasonry, ToolRows, ToolRow, ToolColumn, ToolUnoverlap} {
		a.applyTool(b, tool)
		for i := range b.Items {
			for j := i + 1; j < len(b.Items); j++ {
				bi, bj := b.Items[i].box(a.itemMedia(&b.Items[i])), b.Items[j].box(a.itemMedia(&b.Items[j]))
				if ov := overlapArea(bi, bj); ov > 1 {
					t.Fatalf("%s: items %d and %d overlap by %v", tool, i, j, ov)
				}
			}
		}
	}
	// Align the first two to the left.
	a.cv.sel = map[string]bool{b.Items[0].UID: true, b.Items[1].UID: true}
	a.applyTool(b, ToolStraighten)
	a.applyTool(b, ToolAlignLeft)
	if b.Items[0].X != b.Items[1].X {
		t.Fatalf("align left: %v %v", b.Items[0].X, b.Items[1].X)
	}
	// To the front, then to the back.
	a.cv.sel = map[string]bool{b.Items[3].UID: true}
	a.layer(b, 2)
	if b.Items[3].Z != b.maxZ() {
		t.Fatal("not in front")
	}
	a.layer(b, -2)
	for i := range b.Items {
		if i != 3 && b.Items[i].Z <= b.Items[3].Z {
			t.Fatal("not at the back")
		}
	}
	// Duplicate, then undo it.
	a.duplicateSelected(b)
	if len(b.Items) != 9 {
		t.Fatal("no duplicate")
	}
	a.undo(b)
	if len(b.Items) != 8 {
		t.Fatal("undo of duplicate")
	}
}

// Resizing by a corner keeps the opposite corner where it is, turned or
// not, and the item's proportions.
func TestResizeKeepsAnchor(t *testing.T) {
	a, found := newTestApp(t)
	b := a.board()
	a.place(b, []string{found[0].ID}, ui.Point{X: 100, Y: 100})
	p := &b.Items[0]
	m := a.itemMedia(p)
	for _, rot := range []float32{0, 30, -75} {
		for corner := 0; corner < 4; corner++ {
			p.Rot, p.W = rot, 300
			bx := p.box(m)
			anchor := corners(bx)[(corner+2)%4]
			a.cv.resize = &resizeOp{uid: p.UID, corner: corner, anchor: anchor, rot: rot}
			// Pull the corner out along the diagonal.
			far := corners(bx)[corner]
			w := ui.Point{X: anchor.X + (far.X-anchor.X)*1.5, Y: anchor.Y + (far.Y-anchor.Y)*1.5}
			a.updateResize(b, w)
			nb := p.box(m)
			got := corners(nb)[(corner+2)%4]
			if abs(got.X-anchor.X) > 0.01 || abs(got.Y-anchor.Y) > 0.01 {
				t.Fatalf("rot %v corner %d: anchor moved from %v to %v", rot, corner, anchor, got)
			}
			if abs(nb.W/bx.W-1.5) > 0.01 || abs(nb.W/nb.H-bx.W/bx.H) > 0.001 {
				t.Fatalf("rot %v corner %d: %vx%v from %vx%v", rot, corner, nb.W, nb.H, bx.W, bx.H)
			}
		}
	}
	a.cv.resize = nil
}

// A corner dragged faster than it can follow keeps resizing, and an item
// let go after a drag stays exactly where it was dropped.
func TestFastHandles(t *testing.T) {
	a, found := newTestApp(t)
	b := a.board()
	a.place(b, []string{found[0].ID}, ui.Point{})
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	tt.Frame()
	p := &b.Items[0]
	cm, sb := a.cams[b.ID], a.cv.stageBounds
	screen := func(q ui.Point) (float32, float32) { return sb.X + q.X*cm.zoom + cm.tx, sb.Y + q.Y*cm.zoom + cm.ty }
	w0 := p.W
	x, y := screen(corners(p.box(a.itemMedia(p)))[2])
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: x + 250, Y: y + 250}) // far off the handle in one move
	tt.Frame()
	tt.MoveTo(ui.Point{X: x + 300, Y: y + 300})
	tt.Frame()
	if a.cv.resize == nil {
		t.Fatal("the resize let go as the pointer left the handle")
	}
	tt.Release(ui.Point{X: x + 300, Y: y + 300})
	tt.Frame()
	if p.W < w0+250/cm.zoom {
		t.Fatalf("width %v from %v", p.W, w0)
	}

	// Drag the item fast, then let go: no glide after.
	bx := p.box(a.itemMedia(p))
	x, y = screen(ui.Point{X: bx.cx(), Y: bx.cy()})
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: x + 200, Y: y})
	tt.Frame()
	tt.MoveTo(ui.Point{X: x + 400, Y: y + 40})
	tt.Frame()
	tt.Release(ui.Point{X: x + 400, Y: y + 40})
	tt.Frame()
	if a.cv.drag != nil {
		t.Fatal("the drag did not end")
	}
	if a.cv.animating() {
		t.Fatal("a drag made the items glide")
	}
}

// A dragged item is drawn under the pointer in the very frame the pointer
// moves: no spring, no easing, however fast it goes.
func TestDragFollowsPointer(t *testing.T) {
	a, found := newTestApp(t)
	a.store.Settings.Drawer = false // so that the item's name is the wall's alone
	b := a.board()
	a.place(b, []string{found[2].ID}, ui.Point{})
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	tt.Frame()
	a.cv.animUntil = time.Time{}
	a.dirty()
	tt.Frame()
	name := a.itemMedia(&b.Items[0]).Name
	r0, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no item; texts %q", tt.Texts())
	}
	x, y := r0.X+r0.W/2, r0.Y+r0.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	for i, d := range []float32{40, 260, 270, 600, 20} {
		tt.MoveTo(ui.Point{X: x + d, Y: y + d/3})
		tt.Frame()
		r, _ := tt.Find(name)
		if abs(r.X-(r0.X+d)) > 1.5 || abs(r.Y-(r0.Y+d/3)) > 1.5 {
			t.Fatalf("step %d: drawn at %v,%v, want %v,%v", i, r.X, r.Y, r0.X+d, r0.Y+d/3)
		}
	}
	tt.Release(ui.Point{X: x + 20, Y: y + 20.0/3})
	tt.Frame()
	r, _ := tt.Find(name)
	if abs(r.X-(r0.X+20)) > 1.5 {
		t.Fatalf("moved after release: %v, want %v", r.X, r0.X+20)
	}
}

// The sidebar folds to a rail of walls and back, and Settings opens with
// ⌘, and changes the appearance and the frame of new items.
func TestRailAndSettings(t *testing.T) {
	a, found := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	if !tt.HasText("Walls") {
		t.Fatalf("no open sidebar; texts %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Advance(time.Second)
	tt.Frame()
	if a.set().Sidebar || tt.HasText("Walls") {
		t.Fatalf("sidebar still open; texts %q", tt.Texts())
	}
	// The rail shows the wall's initial while it is empty.
	if !tt.HasText("M") {
		t.Fatalf("no wall on the rail; texts %q", tt.Texts())
	}

	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Advance(time.Second)
	tt.Frame()
	if !a.prefs.Peek() || !tt.HasText("Appearance") || !tt.HasText("Language") {
		t.Fatalf("no settings; texts %q", tt.Texts())
	}
	// Wall keys stay with the sheet.
	b := a.board()
	a.place(b, []string{found[0].ID}, ui.Point{})
	a.dirty()
	tt.Key(0, ui.KeyBackspace)
	if len(b.Items) != 1 {
		t.Fatalf("Delete reached the wall under Settings")
	}
	if err := tt.Click("Light"); err != nil {
		t.Fatal(err)
	}
	if a.set().Appearance != AppearanceLight || a.dark() {
		t.Fatalf("appearance %d", a.set().Appearance)
	}
	if err := tt.Click("Walls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Polaroid"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	if a.set().Frame != FramePolaroid {
		t.Fatalf("frame %d", a.set().Frame)
	}
	a.place(b, []string{found[1].ID}, ui.Point{})
	if p := b.Items[len(b.Items)-1]; p.Frame != FramePolaroid {
		t.Fatalf("new item's frame %d", p.Frame)
	}
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.prefs.Peek() {
		t.Fatal("Settings still open")
	}
}

// A store from before Appearance keeps its look: dark unless light was on.
func TestAppearanceMigrates(t *testing.T) {
	for _, c := range []struct {
		json string
		want Appearance
	}{
		{`{"settings":{"light":true}}`, AppearanceLight},
		{`{"settings":{"light":false}}`, AppearanceDark},
		{`{"settings":{"appearance":0}}`, AppearanceSystem},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "library.json"), []byte(c.json), 0o644)
		if got := loadStore(dir).Settings.Appearance; got != c.want {
			t.Errorf("%s: appearance %d, want %d", c.json, got, c.want)
		}
	}
	if got := loadStore(t.TempDir()).Settings.Appearance; got != AppearanceSystem {
		t.Errorf("new store: appearance %d", got)
	}
}

// Every message is in Chinese too, with its plurals and arguments.
func TestChinese(t *testing.T) {
	zh, en := msg.In("zh-Hans"), msg.In("en")
	for _, c := range [][2]string{
		{zh.SourceAll(), "全部媒体"},
		{en.WallItems(1), "1 item"},
		{en.WallItems(3), "3 items"},
		{zh.WallItems(3), "3 项"},
		{en.AddedToWall(2, "Trip"), "Added 2 items to Trip"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
	// A language the app isn't written in falls back to English.
	if got := msg.In("fr").SourceAll(); got != "All Media" {
		t.Errorf("fr: %q", got)
	}
}

// HDR videos are told by their sample entries' colors.
func TestProbeHDR(t *testing.T) {
	colr := func(transfer uint16) []byte {
		b := []byte("nclx\x00\x09\x00\x00\x00\x09\x00")
		binary.BigEndian.PutUint16(b[6:], transfer)
		return mp4Box("colr", b)
	}
	entry := func(children ...[]byte) []byte {
		return mp4Box("hvc1", append(make([]byte, 78), bytes.Join(children, nil)...))
	}
	minf := func(e []byte) []byte {
		stsd := mp4Box("stsd", append([]byte{0, 0, 0, 0, 0, 0, 0, 1}, e...))
		return mp4Box("stbl", stsd)
	}
	for _, c := range []struct {
		name string
		minf []byte
		want bool
	}{
		{"PQ", minf(entry(colr(16))), true},
		{"HLG", minf(entry(colr(18))), true},
		{"BT.709", minf(entry(colr(1))), false},
		{"none", minf(entry()), false},
		{"Dolby Vision", minf(entry(mp4Box("dvcC", make([]byte, 24)))), true},
	} {
		if got := sampleEntryHDR(c.minf); got != c.want {
			t.Errorf("%s: HDR %v", c.name, got)
		}
	}
}

// mp4Box makes an MP4 box.
func mp4Box(typ string, body []byte) []byte {
	b := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(b, uint32(8+len(body)))
	copy(b[4:], typ)
	return append(b, body...)
}

// The generated HDR clips probe as HDR, when they are there.
func TestProbeHDRFiles(t *testing.T) {
	for name, want := range map[string]bool{"hdr_pq.mp4": true, "hdr_hlg.mov": true, "sdr_ref.mp4": false} {
		if findTool("ffprobe") == "" {
			t.Skip("no ffprobe")
		}
		vi, err := probeVideo(filepath.Join("/tmp/muro-demo/hdr", name))
		if err != nil {
			t.Skip("no clips")
		}
		if vi.HDR != want {
			t.Errorf("%s: HDR %v", name, vi.HDR)
		}
	}
}

// Videos on a wall play and pause: with the button over them, K, a tap
// of Space, and the setting that says what they do by default.
func TestWallPlayback(t *testing.T) {
	a, found := newTestApp(t)
	v := *found[0]
	v.ID, v.Name, v.Kind, v.Path = "vid", "clip.mp4", KindVideo, filepath.Join(filepath.Dir(v.Path), "clip.mp4")
	a.lib.merge(filepath.Dir(v.Path), append(found, &v))
	a.store.Settings.Drawer = false
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	b := a.board()
	a.place(b, []string{"vid"}, ui.Point{})
	a.cv.sel = map[string]bool{}
	a.dirty()
	tt.Advance(time.Second)
	tt.Frame()
	p := &b.Items[0]
	if !a.plays(p) {
		t.Fatal("a video doesn't play by default")
	}
	// The button over the video, while the pointer is on it.
	cm, sb := a.cams[b.ID], a.cv.stageBounds
	bx := p.box(a.itemMedia(p))
	x, y := sb.X+(bx.X+bx.W/2)*cm.zoom+cm.tx, sb.Y+(bx.Y+bx.H/2)*cm.zoom+cm.ty
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	if err := tt.Click("Pause (K)"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	if a.plays(p) || p.Play != PlayOff {
		t.Fatalf("not paused: %d", p.Play)
	}
	tt.Key(0, ui.KeyK)
	if !a.plays(p) {
		t.Fatal("K didn't play it")
	}
	// A tap of Space plays and pauses what is chosen.
	a.cv.sel = map[string]bool{p.UID: true}
	a.dirty()
	tt.KeyPress(0, ui.KeySpace)
	tt.Frame()
	tt.KeyRelease(0, ui.KeySpace)
	tt.Frame()
	if a.plays(p) {
		t.Fatalf("Space didn't pause it; sel %v down %v panned %v", a.cv.sel, a.cv.spaceDown, a.cv.spacePanned)
	}
	// The setting holds for every item again once changed.
	a.store.Settings.WallVideos = false
	a.wallVideosChanged()
	if a.plays(p) || p.Play != PlayDefault {
		t.Fatalf("setting: play %d", p.Play)
	}
}

// fakePlayer stands for the system's player, counting what it is told.
type fakePlayer struct {
	plays, pauses, turns, mutes int
	closed                      bool
}

func (f *fakePlayer) NativeView() uintptr                     { return 0 }
func (f *fakePlayer) Close() error                            { f.closed = true; return nil }
func (f *fakePlayer) Load(string)                             {}
func (f *fakePlayer) Play()                                   { f.plays++ }
func (f *fakePlayer) Pause()                                  { f.pauses++ }
func (f *fakePlayer) Seek(time.Duration)                      {}
func (f *fakePlayer) SetRate(float64)                         {}
func (f *fakePlayer) SetVolume(float64)                       {}
func (f *fakePlayer) SetMuted(bool)                           { f.mutes++ }
func (f *fakePlayer) SetLoop(bool)                            {}
func (f *fakePlayer) SetTurn(float64, bool, float64, float64) { f.turns++ }
func (f *fakePlayer) State() av.PlayerState                   { return av.PlayerState{} }
func (f *fakePlayer) OnChange(func()) io.Closer               { return nopCloser{} }

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

// A wall's HDR player is told only what changed, and closes once no frame
// asks for it.
func TestWallHDRPlayer(t *testing.T) {
	a, _ := newTestApp(t)
	f := &fakePlayer{}
	w := &wallHDR{view: f, changes: nopCloser{}, muted: true}
	a.wallHDR["w:x"] = w
	for range 3 {
		w.setPlaying(true)
		w.setMuted(true)
		w.setTurn(30, true, 1.5, 0.5)
	}
	if f.plays != 1 || f.mutes != 0 || f.turns != 1 {
		t.Fatalf("told again: %+v", f)
	}
	w.setPlaying(false)
	w.setTurn(30, false, 1.5, 0.5)
	w.setTurn(30, false, 1.5, 0.045) // another frame
	if f.pauses != 1 || f.turns != 3 {
		t.Fatalf("changes untold: %+v", f)
	}
	w.used, w.usedAt = a.play.frame, time.Now()
	a.play.asked = true
	a.play.tick()
	if !a.sweepWallHDR() || f.closed {
		t.Fatal("closed at once")
	}
	w.usedAt = time.Now().Add(-time.Second)
	a.sweepWallHDR()
	if !f.closed || len(a.wallHDR) != 0 {
		t.Fatal("not closed")
	}
}

// fakeTools stands for the native module, which finds nothing.
type fakeTools struct{}

func (fakeTools) VideoIsHDR(context.Context, string) (bool, error) { return false, nil }
func (fakeTools) PhotoIsHDR(string) bool                           { return false }
func (fakeTools) Poster(context.Context, string, time.Duration, int) ([]byte, error) {
	return nil, errors.New("no poster")
}
func (fakeTools) ToneMap(context.Context, string, string, int) error { return errors.New("no copy") }

// HDR items on a wall, huge and far out, play in the system's view and
// still choose and move as any item, from one to the other and back.
func TestWallHDRSelect(t *testing.T) {
	avTools = fakeTools{}
	t.Cleanup(func() { avTools = nil })
	a, found := newTestApp(t)
	var all []*Media
	for _, id := range []string{"hdr1", "hdr2"} {
		v := *found[0]
		v.ID, v.Name, v.Kind, v.HDR, v.Path = id, id+".mov", KindVideo, true, filepath.Join(filepath.Dir(v.Path), id+".mov")
		all = append(all, &v)
	}
	a.lib.merge(filepath.Dir(found[0].Path), append(found, all...))
	b := a.board()
	a.place(b, []string{"hdr1", "hdr2"}, ui.Point{})
	views := map[string]*fakePlayer{}
	for i := range b.Items {
		p := &b.Items[i]
		p.X, p.Y, p.W, p.Rot = float32(i)*4000, 0, 3700, float32(i)*-60
		views[p.UID] = &fakePlayer{}
		a.wallHDR["w:"+p.UID] = &wallHDR{view: views[p.UID], changes: nopCloser{}, muted: true}
	}
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	tt.Frame()
	a.cv.animUntil = time.Time{}
	a.dirty()
	tt.Frame()
	cm, sb := a.cams[b.ID], a.cv.stageBounds
	if cm.zoom > 0.2 {
		t.Fatalf("zoom %v: not far out", cm.zoom)
	}
	center := func(uid string) ui.Point {
		p := a.placement(b, uid)
		bx := p.box(a.itemMedia(p))
		return ui.Point{X: sb.X + bx.cx()*cm.zoom + cm.tx, Y: sb.Y + bx.cy()*cm.zoom + cm.ty}
	}
	u1, u2 := b.Items[0].UID, b.Items[1].UID
	for i, uid := range []string{u1, u2, u1, u2, u1} {
		tt.ClickAt(center(uid))
		tt.Frame()
		if len(a.cv.sel) != 1 || !a.cv.sel[uid] {
			t.Fatalf("click %d: chose %v, want %s", i, a.cv.sel, uid)
		}
	}
	for _, uid := range []string{u2, u1} {
		c := center(uid)
		x0 := a.placement(b, uid).X
		tt.Press(c, 0)
		tt.Frame()
		tt.MoveTo(ui.Point{X: c.X + 60, Y: c.Y})
		tt.Frame()
		tt.Release(ui.Point{X: c.X + 60, Y: c.Y})
		tt.Frame()
		if dx := a.placement(b, uid).X - x0; abs(dx-60/cm.zoom) > 1/cm.zoom {
			t.Fatalf("dragged %s by %v, want %v", uid, dx, 60/cm.zoom)
		}
	}
	for uid, f := range views {
		if f.plays == 0 || f.turns == 0 {
			t.Fatalf("%s: the system's player was not told to play and turn: %+v", uid, f)
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

// Without the native module, an HDR video on a wall plays the tone mapped
// copy in native UI's player.
func TestWallHDRFallback(t *testing.T) {
	a, found := newTestApp(t)
	v := *found[0]
	v.ID, v.Name, v.Kind, v.HDR, v.Path = "hdr", "hdr.mov", KindVideo, true, filepath.Join(filepath.Dir(v.Path), "hdr.mov")
	a.lib.merge(filepath.Dir(v.Path), append(found, &v))
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	b := a.board()
	a.place(b, []string{"hdr"}, ui.Point{})
	a.dirty()
	tt.Frame()
	if len(a.wallHDR) != 0 {
		t.Fatal("a system player without the module")
	}
	if _, ok := a.play.entries["w:"+b.Items[0].UID]; !ok {
		t.Fatal("no fallback player")
	}
}

// The viewer steps with the arrows, zooms, and goes on by itself in a
// slideshow.
func TestViewer(t *testing.T) {
	a, found := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	a.openViewer(found, 0, false)
	a.dirty()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(found[0].Name) || !tt.HasText("1 of 4") {
		t.Fatalf("texts %q", tt.Texts())
	}
	v := a.viewer
	tt.Key(0, ui.KeyRight)
	if v.idx != 1 || !tt.HasText("2 of 4") {
		t.Fatalf("Right: at %d; texts %q", v.idx, tt.Texts())
	}
	tt.Key(0, ui.KeyEqual)
	if v.zoom <= 1 {
		t.Fatal("= did not zoom")
	}
	tt.Key(0, ui.Key0)
	tt.Key(0, ui.KeyS)
	if !v.slideshow {
		t.Fatal("S did not start the slideshow")
	}
	tt.Advance(time.Duration(a.set().Interval*float64(time.Second)) + 100*time.Millisecond)
	if v.idx != 2 {
		t.Fatalf("the slideshow is at %d", v.idx)
	}
	tt.Key(0, ui.KeyEscape)
	if a.viewer != nil {
		t.Fatal("Escape did not close the viewer")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside bindings: %q", u)
	}
}
