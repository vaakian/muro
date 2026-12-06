package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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

// The window's view runs without a window: the library shows, a layout
// switches, and the viewer opens and steps.
func TestView(t *testing.T) {
	dir := t.TempDir()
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

	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("All Media") || !tt.HasText("4 items") {
		t.Fatalf("texts %q", tt.Texts())
	}
	for i, l := range layoutNames {
		if Layout(i) == LayoutCanvas {
			continue
		}
		if err := tt.Click(l); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if a.layout() != Layout(i) {
			t.Fatalf("layout %v after clicking %s", a.layout(), l)
		}
		tt.Frame()
	}
	tt.Click("Masonry")
	tt.Frame()
	if err := tt.Click("photoa.jpg"); err != nil {
		t.Fatal(err)
	}
	if a.viewer == nil {
		t.Fatal("the viewer did not open")
	}
	before := a.viewer.idx
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.viewer.idx != (before+1)%len(a.viewer.list) {
		t.Fatal("Right did not step")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.viewer != nil {
		t.Fatal("Escape did not close the viewer")
	}

	// A new wall, on a canvas.
	b := a.newBoard("Moodboard", []string{found[0].ID, found[1].ID})
	a.goTo(source{srcBoard, b.ID})
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Moodboard") || !b.Placed || len(b.Items) != 2 {
		t.Fatalf("board %+v, texts %q", b, tt.Texts())
	}
	_ = time.Second
}
