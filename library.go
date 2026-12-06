package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Library is every media file the app knows: those in the folders of the
// store, and the loose ones. Its fields belong to the main thread; scans
// run on goroutines and hand what they found back to it.
type Library struct {
	items map[string]*Media
	// order is every item, newest first, rebuilt as items come and go.
	order   []*Media
	version int // bumped with every change, for views to cache what they derive

	indexPath string
	scanning  int // scans running
	scanned   int // files probed by the running scans
}

func newLibrary(cacheDir string) *Library {
	l := &Library{items: map[string]*Media{}, indexPath: filepath.Join(cacheDir, "index.json")}
	if data, err := os.ReadFile(l.indexPath); err == nil {
		var items []*Media
		if json.Unmarshal(data, &items) == nil {
			for _, m := range items {
				l.items[m.ID] = m
			}
		}
	}
	l.reorder()
	return l
}

func (l *Library) get(id string) *Media { return l.items[id] }

func (l *Library) reorder() {
	l.order = l.order[:0]
	for _, m := range l.items {
		l.order = append(l.order, m)
	}
	sort.Slice(l.order, func(i, j int) bool {
		a, b := l.order[i], l.order[j]
		if !a.ModTime.Equal(b.ModTime) {
			return a.ModTime.After(b.ModTime)
		}
		return a.Path < b.Path
	})
	l.version++
}

// saveIndex writes the index, so that the next start shows the library at
// once, before scanning it again.
func (l *Library) saveIndex() {
	items := append([]*Media(nil), l.order...)
	path := l.indexPath
	go func() {
		data, err := json.Marshal(items)
		if err != nil {
			return
		}
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		tmp := path + ".tmp"
		if os.WriteFile(tmp, data, 0o644) == nil {
			_ = os.Rename(tmp, path)
		}
	}()
}

// merge takes the result of a scan of root: the files found there replace
// those the library had under it.
func (l *Library) merge(root string, found []*Media) {
	seen := make(map[string]bool, len(found))
	for _, m := range found {
		seen[m.ID] = true
		l.items[m.ID] = m
	}
	for id, m := range l.items {
		if m.Root == root && !seen[id] {
			delete(l.items, id)
		}
	}
	l.reorder()
	l.saveIndex()
}

// add takes files found as a scan goes, before it finishes.
func (l *Library) add(found []*Media) {
	for _, m := range found {
		l.items[m.ID] = m
	}
	l.reorder()
}

// removeRoot forgets the files of a folder taken out of the library.
func (l *Library) removeRoot(root string) {
	for id, m := range l.items {
		if m.Root == root {
			delete(l.items, id)
		}
	}
	l.reorder()
	l.saveIndex()
}

// scan walks root for media files, probing those it did not know, and
// calls progress with batches of them as it goes and done with all of
// them, both from its goroutine.
func scan(root string, known map[string]*Media, progress func([]*Media), done func([]*Media)) {
	var paths []string
	info, err := os.Stat(root)
	if err != nil {
		done(nil)
		return
	}
	if !info.IsDir() {
		if _, ok := kindOf(root); ok {
			paths = append(paths, root)
		}
	} else {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" ||
					strings.HasSuffix(name, ".app") || strings.HasSuffix(name, ".photoslibrary") ||
					strings.HasSuffix(name, ".fcpbundle") || name == "$RECYCLE.BIN") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(name, ".") {
				return nil
			}
			if _, ok := kindOf(path); ok {
				paths = append(paths, path)
			}
			return nil
		})
	}

	jobs := make(chan string)
	out := make(chan *Media, 64)
	var wg sync.WaitGroup
	for range clamp(runtime.NumCPU(), 2, 8) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				if m := probe(p, root, known); m != nil {
					out <- m
				}
			}
		}()
	}
	go func() {
		for _, p := range paths {
			jobs <- p
		}
		close(jobs)
		wg.Wait()
		close(out)
	}()

	var all, batch []*Media
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case m, ok := <-out:
			if !ok {
				if len(batch) > 0 {
					progress(batch)
				}
				done(all)
				return
			}
			all = append(all, m)
			batch = append(batch, m)
		case <-tick.C:
			if len(batch) > 0 {
				progress(batch)
				batch = nil
			}
		}
	}
}

// probe reads what the library keeps of a file: its kind, size and
// dimensions, reusing what it knew while the file is unchanged.
func probe(path, root string, known map[string]*Media) *Media {
	kind, ok := kindOf(path)
	if !ok {
		return nil
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Size() == 0 {
		return nil
	}
	id := mediaID(path)
	if k := known[id]; k != nil && k.Size == fi.Size() && k.ModTime.Equal(fi.ModTime()) && (k.W > 0 || k.Kind == KindVideo) &&
		(k.Kind != KindVideo || k.Probed >= probeVersion) {
		m := *k
		m.Root = root
		return &m
	}
	m := &Media{
		ID:      id,
		Path:    path,
		Name:    filepath.Base(path),
		Kind:    kind,
		Size:    fi.Size(),
		ModTime: fi.ModTime(),
		Root:    root,
		Probed:  probeVersion,
	}
	switch kind {
	case KindImage, KindAnimated:
		if needsConversion(path) {
			m.W, m.H = probeConverted(path)
		} else if w, h, err := probeImage(path); err == nil {
			m.W, m.H = w, h
		}
	case KindVideo:
		if vi, err := probeVideo(path); err == nil {
			m.W, m.H, m.Duration, m.HDR = vi.W, vi.H, vi.Duration, vi.HDR
		}
	}
	return m
}
