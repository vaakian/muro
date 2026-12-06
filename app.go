package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

// sourceKind is what the main area shows.
type sourceKind int

const (
	srcAll sourceKind = iota
	srcPhotos
	srcVideos
	srcFavorites
	srcFolder
	srcBoard
)

// source is a collection the sidebar chooses.
type source struct {
	kind sourceKind
	key  string // the folder's path or the board's ID
}

func (s source) id() string { return fmt.Sprintf("%d:%s", s.kind, s.key) }

// app is the state of the window.
type app struct {
	win   *mygo.Window
	store *Store
	lib   *Library
	pics  *Pictures
	play  *playerPool

	src   source
	query string

	// items are the media the main area shows, derived from the library,
	// the source, the query and the sort; itemsKey says from what.
	items    []*Media
	itemsKey string
	shuffle  uint64

	// The wall's layout, derived from the items, the width and the
	// settings.
	rects     []rect
	contentH  float32
	layoutKey string
	wallW     float32
	wallH     float32
	scroll    ui.ScrollState
	scrollFor string // the source the scroll offset is of

	selection map[string]bool
	anchor    int // where Shift-click selects from
	hoverID   string

	viewer *viewer

	// Boards' canvases.
	cams      map[string]*camera
	canvasSel string
	renaming  string // the board being renamed in the sidebar
	draftName string

	palette  command.State
	settings bool
	sortOpen bool
	search   ui.Handle

	dropHover    bool
	pendingToast []string
	frame        int64
	scanNote     string
	lastScan     time.Time
}

func newApp(store *Store, lib *Library, pics *Pictures) *app {
	return &app{
		store:     store,
		lib:       lib,
		pics:      pics,
		play:      newPlayerPool(),
		selection: map[string]bool{},
		cams:      map[string]*camera{},
		shuffle:   rand.Uint64(),
		palette:   command.State{Label: "Commands", Placeholder: "Type a command or search…"},
	}
}

func (a *app) set() *Settings { return &a.store.Settings }

// layout is the layout the current source shows in: a board keeps its
// own.
func (a *app) layout() Layout {
	if b := a.board(); b != nil {
		return b.Layout
	}
	l := a.set().Layout
	if l == LayoutCanvas {
		return LayoutMasonry
	}
	return l
}

func (a *app) setLayout(l Layout) {
	if b := a.board(); b != nil {
		b.Layout = l
	} else {
		if l == LayoutCanvas {
			return
		}
		a.store.Settings.Layout = l
	}
	a.store.save()
}

// board is the board shown, or nil.
func (a *app) board() *Board {
	if a.src.kind != srcBoard {
		return nil
	}
	return a.store.board(a.src.key)
}

// refreshItems derives the items shown when what they come from changed.
func (a *app) refreshItems() {
	s := a.set()
	key := fmt.Sprintf("%s|%d|%s|%d|%d", a.src.id(), a.lib.version, a.query, s.Sort, a.shuffle)
	if b := a.board(); b != nil {
		key += fmt.Sprintf("|%d", len(b.Items))
		for _, it := range b.Items {
			key += it.MediaID[:4]
		}
	}
	if s := a.src; s.kind == srcFavorites {
		key += fmt.Sprintf("|%d", len(a.store.Favorites))
	}
	if key == a.itemsKey {
		return
	}
	a.itemsKey = key
	var out []*Media
	q := strings.ToLower(strings.TrimSpace(a.query))
	match := func(m *Media) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(m.Name), q) || strings.Contains(strings.ToLower(filepath.Base(filepath.Dir(m.Path))), q)
	}
	if b := a.board(); b != nil {
		for _, it := range b.Items {
			if m := a.lib.get(it.MediaID); m != nil && match(m) {
				out = append(out, m)
			}
		}
		// A board keeps the order the user gave it, but when sorted.
		if s.Sort != SortNewest {
			a.sortItems(out)
		}
		a.items = out
		return
	}
	for _, m := range a.lib.order {
		ok := false
		switch a.src.kind {
		case srcAll:
			ok = true
		case srcPhotos:
			ok = m.Kind != KindVideo
		case srcVideos:
			ok = m.Kind == KindVideo || m.Kind == KindAnimated
		case srcFavorites:
			ok = a.store.Favorites[m.ID]
		case srcFolder:
			ok = m.Root == a.src.key
		}
		if ok && match(m) {
			out = append(out, m)
		}
	}
	a.sortItems(out)
	a.items = out
}

func (a *app) sortItems(items []*Media) {
	switch a.set().Sort {
	case SortNewest:
		// The library's order already.
	case SortOldest:
		slices.Reverse(items)
	case SortName:
		sort.SliceStable(items, func(i, j int) bool {
			return naturalLess(strings.ToLower(items[i].Name), strings.ToLower(items[j].Name))
		})
	case SortSize:
		sort.SliceStable(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	case SortShuffle:
		r := rand.New(rand.NewPCG(a.shuffle, 7))
		r.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	}
}

// naturalLess compares names with their numbers by value: img2 before
// img10.
func naturalLess(a, b string) bool {
	for a != "" && b != "" {
		ca, cb := a[0], b[0]
		if isDigit(ca) && isDigit(cb) {
			i, j := 0, 0
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			na, nb := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = a[i:], b[j:]
			continue
		}
		if ca != cb {
			return ca < cb
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// go switches the main area to another source.
func (a *app) goTo(s source) {
	if a.src == s {
		return
	}
	a.src = s
	a.selection = map[string]bool{}
	a.scroll.Y = 0
	a.canvasSel = ""
	a.query = ""
}

func (a *app) title() (string, *ui.SVG) {
	switch a.src.kind {
	case srcPhotos:
		return "Photos", icImage
	case srcVideos:
		return "Videos", icFilm
	case srcFavorites:
		return "Favorites", icHeart
	case srcFolder:
		return filepath.Base(a.src.key), icFolder
	case srcBoard:
		if b := a.board(); b != nil {
			return b.Name, icBoard
		}
	}
	return "All Media", icAll
}

// counts of the library's sidebar entries.
func (a *app) counts() (all, photos, videos, favs int, roots map[string]int) {
	roots = map[string]int{}
	for _, m := range a.lib.order {
		all++
		if m.Kind == KindVideo || m.Kind == KindAnimated {
			videos++
		}
		if m.Kind != KindVideo {
			photos++
		}
		if a.store.Favorites[m.ID] {
			favs++
		}
		roots[m.Root]++
	}
	return
}

// ---- Actions ----

// addPaths adds folders and files to the library: folders as folders of
// the library, files as loose ones, which the board shown takes too.
func (a *app) addPaths(paths []string) {
	var files []string
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			if !slices.Contains(a.store.Roots, p) {
				a.store.Roots = append(a.store.Roots, p)
				a.scanRoot(p, nil)
			}
			if a.board() == nil {
				a.goTo(source{srcFolder, p})
			}
			continue
		}
		if _, ok := kindOf(p); ok {
			files = append(files, p)
		}
	}
	if len(files) > 0 {
		for _, f := range files {
			if !slices.Contains(a.store.Loose, f) {
				a.store.Loose = append(a.store.Loose, f)
			}
		}
		board := a.board()
		a.scanFiles(files, func(found []*Media) {
			if board != nil {
				for _, m := range found {
					a.addToBoard(board, m.ID, nil)
				}
			}
		})
	}
	a.store.save()
}

// scanRoot scans a folder of the library in the background.
func (a *app) scanRoot(root string, after func()) {
	known := make(map[string]*Media, len(a.lib.items))
	for id, m := range a.lib.items {
		known[id] = m
	}
	a.lib.scanning++
	go scan(root, known, func(batch []*Media) {
		a.win.Update(func() {
			a.lib.add(batch)
			a.lib.scanned += len(batch)
		})
	}, func(all []*Media) {
		a.win.Update(func() {
			a.lib.merge(root, all)
			a.lib.scanning--
			if a.lib.scanning == 0 {
				a.lib.scanned = 0
			}
			if after != nil {
				after()
			}
		})
	})
}

// scanFiles probes loose files and adds them.
func (a *app) scanFiles(files []string, done func([]*Media)) {
	known := make(map[string]*Media, len(a.lib.items))
	for id, m := range a.lib.items {
		known[id] = m
	}
	go func() {
		var found []*Media
		for _, f := range files {
			if m := probe(f, "", known); m != nil {
				found = append(found, m)
			}
		}
		a.win.Update(func() {
			a.lib.add(found)
			a.lib.saveIndex()
			if done != nil {
				done(found)
			}
		})
	}()
}

// rescan scans every folder again, as the library may have changed.
func (a *app) rescan() {
	for _, r := range a.store.Roots {
		a.scanRoot(r, nil)
	}
	if len(a.store.Loose) > 0 {
		var keep []string
		for _, f := range a.store.Loose {
			if _, err := os.Stat(f); err == nil {
				keep = append(keep, f)
			}
		}
		a.store.Loose = keep
		a.scanFiles(keep, nil)
	}
	a.lastScan = time.Now()
}

func (a *app) chooseFolders() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "Add to Muro",
			ButtonLabel: "Add",
			Message:     "Choose folders or files of photos and videos",
			Directory:   true,
			Multiple:    true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.win.Update(func() { a.addPaths(paths) })
	}()
}

func (a *app) chooseFiles() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "Add Photos & Videos",
			ButtonLabel: "Add",
			Multiple:    true,
			Filters: []mygo.FileFilter{{Name: "Photos & Videos", Extensions: []string{
				"jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif", "tif", "tiff", "avif",
				"mp4", "m4v", "mov", "webm", "mkv", "avi", "3gp", "ts", "m2ts", "mts",
			}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.win.Update(func() { a.addPaths(paths) })
	}()
}

func (a *app) removeRoot(root string) {
	a.store.Roots = slices.DeleteFunc(a.store.Roots, func(r string) bool { return r == root })
	a.lib.removeRoot(root)
	if a.src.kind == srcFolder && a.src.key == root {
		a.goTo(source{})
	}
	a.store.save()
}

func (a *app) toggleFavorite(ids ...string) {
	on := false
	for _, id := range ids {
		if !a.store.Favorites[id] {
			on = true
		}
	}
	for _, id := range ids {
		if on {
			a.store.Favorites[id] = true
		} else {
			delete(a.store.Favorites, id)
		}
	}
	a.store.save()
}

func (a *app) newBoard(name string, ids []string) *Board {
	if name == "" {
		name = fmt.Sprintf("Wall %d", len(a.store.Boards)+1)
	}
	b := &Board{ID: fmt.Sprintf("b%x", time.Now().UnixNano()), Name: name, Created: time.Now(), Layout: LayoutCanvas}
	a.store.Boards = append(a.store.Boards, b)
	for _, id := range ids {
		a.addToBoard(b, id, nil)
	}
	a.store.save()
	return b
}

// addToBoard puts a media on a board, at a place of its canvas or after
// its last item.
func (a *app) addToBoard(b *Board, id string, at *ui.Point) {
	if b.has(id) {
		return
	}
	m := a.lib.get(id)
	asp := float32(1)
	if m != nil {
		asp = m.Aspect()
	}
	p := Placement{MediaID: id, W: 320, Z: b.maxZ() + 1, Rot: float32(len(b.Items)*53%7-3) * 0.6}
	if at != nil {
		p.X, p.Y = at.X-p.W/2, at.Y-p.W/asp/2
	} else if b.Placed {
		// Below what is there, at the left.
		var bottom, left float32 = 0, 1e9
		for _, it := range b.Items {
			if im := a.lib.get(it.MediaID); im != nil {
				bottom = max(bottom, it.Y+it.W/im.Aspect())
			}
			left = min(left, it.X)
		}
		if left == 1e9 {
			left = 0
		}
		n := 0
		for _, it := range b.Items {
			if it.Y > bottom-1 {
				n++
			}
		}
		p.X, p.Y = left+float32(len(b.Items)%5)*(p.W+40), bottom+40
	}
	b.Items = append(b.Items, p)
	a.store.save()
}

func (a *app) removeFromBoard(b *Board, ids ...string) {
	b.Items = slices.DeleteFunc(b.Items, func(p Placement) bool { return slices.Contains(ids, p.MediaID) })
	a.store.save()
}

func (a *app) deleteBoard(id string) {
	a.store.Boards = slices.DeleteFunc(a.store.Boards, func(b *Board) bool { return b.ID == id })
	if a.src.kind == srcBoard && a.src.key == id {
		a.goTo(source{})
	}
	a.store.save()
}

// selected returns the IDs chosen, in the order shown.
func (a *app) selected() []string {
	var out []string
	for _, m := range a.items {
		if a.selection[m.ID] {
			out = append(out, m.ID)
		}
	}
	return out
}

// targets are what an action on item id acts on: the selection when id
// is in it, else id alone.
func (a *app) targets(id string) []string {
	if a.selection[id] && len(a.selection) > 1 {
		return a.selected()
	}
	return []string{id}
}

func (a *app) openViewer(list []*Media, idx int, slideshow bool) {
	if len(list) == 0 {
		return
	}
	a.viewer = newViewer(list, clamp(idx, 0, len(list)-1))
	a.viewer.slideshow = slideshow
	if slideshow {
		a.viewer.chromeUntil = time.Time{}
	}
}

func (a *app) closeViewer() {
	if a.viewer == nil {
		return
	}
	a.viewer.close()
	a.viewer = nil
}

// toast shows a short message as the view builds next.
func (a *app) toast(msg string) { a.pendingToast = append(a.pendingToast, msg) }

func (a *app) reveal(m *Media) { go mygo.Shell.ShowItemInFolder(m.Path) }

func (a *app) openExternal(m *Media) { go mygo.Shell.OpenPath(m.Path) }

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func sortBy[T any](s []T, less func(a, b T) bool) {
	sort.Slice(s, func(i, j int) bool { return less(s[i], s[j]) })
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// fullScreen tells whether the window is in full screen; false without a
// window, as in tests.
func (a *app) fullScreen() bool { return a.win != nil && a.win.IsFullScreen() }
