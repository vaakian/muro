package main

import (
	"fmt"
	msg "github.com/vaakian/muro/locales"
	"github.com/vaakian/muro/modules/av"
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
	win *mygo.Window
	// c is the window's context, once its view is made.
	c *ui.Context
	// rev counts the changes of the state (react.go).
	rev      *ui.Signal[int]
	sweeping bool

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
	scroll    *ui.ScrollState
	scrollFor string // the source the scroll offset is of

	selection map[string]bool
	anchor    int // where Shift-click selects from
	hoverID   string
	// itemIndex finds the media in items by their IDs, for the layout.
	itemIndex map[string]int
	// onWallOf is the media on the wall shown, as of revision onWallAt.
	onWallAt int
	onWallOf map[string]bool

	viewer *viewer

	// Boards' canvases, and the editing of the one shown.
	cams      map[string]*camera
	cv        *canvas
	renaming  string // the board being renamed in the sidebar
	draftName *ui.Signal[string]

	palette *command.State
	// settings is whether the popover of options is open.
	settings *ui.Signal[bool]
	// prefs is whether the Settings sheet is open, and prefsTab its page.
	prefs    *ui.Signal[bool]
	prefsTab int
	// query is the drawer's search, as typed.
	queryIn *ui.Signal[string]
	// lang is the language chosen in Settings, "" for the system's, and
	// setLocale shows another; nil in tests.
	lang      string
	setLocale func(tag string)
	// cacheSize is the size of the thumbnail cache, -1 while unknown.
	cacheSize int64
	// The system's views of HDR video and photos, made once, and what is
	// known of photos' HDR.
	hdrPlayer    av.Player
	hdrPlayerErr error
	hdrPhoto     av.Photo
	hdrPhotoErr  error
	hdrPhotos    map[string]int8
	// wallHDR are the system's players of HDR videos on walls.
	wallHDR map[string]*wallHDR
	// version is the app's version, for About.
	version string
	search  ui.Element
	// countsOf are the counts of the library as of revision countsAt.
	countsAt int
	countsOf sourceCounts

	// dropOn is the sidebar row media are dragged over.
	dropOn       string
	pendingToast []string
	lastScan     time.Time
}

func newApp(store *Store, lib *Library, pics *Pictures) *app {
	return &app{
		rev:       ui.NewSignal(0),
		scroll:    ui.NewScrollState(),
		draftName: ui.NewSignal(""),
		settings:  ui.NewSignal(false),
		prefs:     ui.NewSignal(false),
		queryIn:   ui.NewSignal(""),
		palette:   command.NewState(),
		store:     store,
		lib:       lib,
		pics:      pics,
		play:      newPlayerPool(),
		selection: map[string]bool{},
		cams:      map[string]*camera{},
		cv:        newCanvas(),
		shuffle:   rand.Uint64(),
		cacheSize: -1,
		hdrPhotos: map[string]int8{},
		wallHDR:   map[string]*wallHDR{},
		version:   "dev",
	}
}

func (a *app) set() *Settings { return &a.store.Settings }

// board is the wall shown; there is always one.
func (a *app) board() *Board {
	if b := a.store.board(a.set().LastBoard); b != nil {
		return b
	}
	if len(a.store.Boards) == 0 {
		a.store.Boards = append(a.store.Boards, &Board{ID: fmt.Sprintf("b%x", time.Now().UnixNano()), Name: msg.WallDefaultName(), Created: time.Now(), Layout: LayoutCanvas})
	}
	b := a.store.Boards[0]
	a.store.Settings.LastBoard = b.ID
	a.store.save()
	return b
}

// openBoard shows another wall.
func (a *app) openBoard(id string) {
	if a.set().LastBoard == id || a.store.board(id) == nil {
		return
	}
	a.store.Settings.LastBoard = id
	a.cv.sel = map[string]bool{}
	a.cv.drag, a.cv.resize, a.cv.rotate, a.cv.marquee = nil, nil, nil, nil
	a.store.save()
}

// refreshItems derives the items shown when what they come from changed.
func (a *app) refreshItems() {
	s := a.set()
	key := fmt.Sprintf("%s|%d|%s|%d|%d", a.src.id(), a.lib.version, a.query, s.Sort, a.shuffle)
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

// goTo shows a part of the library in the drawer.
func (a *app) goTo(s source) {
	a.store.Settings.Drawer = true
	if a.src == s {
		return
	}
	a.src = s
	a.selection = map[string]bool{}
	a.scroll.ScrollTo(0, 0)
	a.setQuery("")
}

// setQuery searches the drawer for q.
func (a *app) setQuery(q string) {
	a.query = q
	a.queryIn.Set(q)
}

func (a *app) title() (string, *ui.SVG) {
	switch a.src.kind {
	case srcPhotos:
		return msg.SourcePhotos(), icImage
	case srcVideos:
		return msg.SourceVideos(), icFilm
	case srcFavorites:
		return msg.SourceFavorites(), icHeart
	case srcFolder:
		return filepath.Base(a.src.key), icFolder
	}
	return msg.SourceAll(), icAll
}

// sourceCounts are the counts of the library's sidebar entries.
type sourceCounts struct {
	all, photos, videos, favs int
	roots                     map[string]int
}

// counts counts the library's sidebar entries, once per change of the
// state.
func (a *app) counts() sourceCounts {
	if a.countsAt == a.rev.Peek() && a.countsOf.roots != nil {
		return a.countsOf
	}
	n := sourceCounts{roots: map[string]int{}}
	for _, m := range a.lib.order {
		n.all++
		if m.Kind == KindVideo || m.Kind == KindAnimated {
			n.videos++
		}
		if m.Kind != KindVideo {
			n.photos++
		}
		if a.store.Favorites[m.ID] {
			n.favs++
		}
		n.roots[m.Root]++
	}
	a.countsAt, a.countsOf = a.rev.Peek(), n
	return n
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
			a.goTo(source{srcFolder, p})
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
		at := a.viewCenter(board)
		a.scanFiles(files, func(found []*Media) {
			var ids []string
			for _, m := range found {
				ids = append(ids, m.ID)
			}
			a.place(board, ids, at)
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
		a.post(func() {
			a.lib.add(batch)
			a.lib.scanned += len(batch)
		})
	}, func(all []*Media) {
		a.post(func() {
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
		a.post(func() {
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
			Title:       msg.DialogAddTitle(),
			ButtonLabel: msg.DialogAddButton(),
			Message:     msg.DialogAddMessage(),
			Directory:   true,
			Multiple:    true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.addPaths(paths) })
	}()
}

func (a *app) chooseFiles() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       msg.DialogFilesTitle(),
			ButtonLabel: msg.DialogAddButton(),
			Multiple:    true,
			Filters: []mygo.FileFilter{{Name: msg.DialogFilesFilter(), Extensions: []string{
				"jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif", "tif", "tiff", "avif",
				"mp4", "m4v", "mov", "webm", "mkv", "avi", "3gp", "ts", "m2ts", "mts",
			}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.addPaths(paths) })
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

// newBoard makes a wall and shows it.
func (a *app) newBoard(name string) *Board {
	if name == "" {
		name = msg.WallNumbered(len(a.store.Boards) + 1)
	}
	b := &Board{ID: fmt.Sprintf("b%x", time.Now().UnixNano()), Name: name, Created: time.Now(), Layout: LayoutCanvas}
	a.store.Boards = append(a.store.Boards, b)
	a.openBoard(b.ID)
	a.store.save()
	return b
}

func (a *app) deleteBoard(id string) {
	a.store.Boards = slices.DeleteFunc(a.store.Boards, func(b *Board) bool { return b.ID == id })
	delete(a.cv.hist, id)
	delete(a.cams, id)
	if a.set().LastBoard == id {
		a.store.Settings.LastBoard = ""
		a.cv.sel = map[string]bool{}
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
	v := newViewer(a, list, clamp(idx, 0, len(list)-1))
	v.slideshow = slideshow
	if slideshow {
		v.chromeUntil = time.Time{}
	}
	a.viewer = v
	v.ensurePlayer()
}

func (a *app) closeViewer() {
	if a.viewer == nil {
		return
	}
	a.viewer.close()
	a.viewer = nil
}

// toast shows a short message.
func (a *app) toast(msg string) {
	if a.c == nil {
		a.pendingToast = append(a.pendingToast, msg)
		return
	}
	a.c.Toast(msg)
}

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

// fullScreen tells whether the window is in full screen; false without a
// window, as in tests.
func (a *app) fullScreen() bool { return a.win != nil && a.win.IsFullScreen() }
