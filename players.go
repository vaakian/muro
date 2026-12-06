package main

import (
	"os"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// poolEntry is a player of a tile.
type poolEntry struct {
	p       *ui.VideoPlayer
	err     error
	loading bool
	used    int64 // the frame that last asked for it
	usedAt  time.Time
}

// playerPool holds the players of the tiles that play, as many as play at
// once, and closes those no frame asked for lately. Its methods run on the
// main thread.
type playerPool struct {
	entries map[string]*poolEntry
	frame   int64
	limit   int
}

func newPlayerPool() *playerPool {
	return &playerPool{entries: map[string]*poolEntry{}, limit: 24}
}

// get returns a muted, looping player of m for a tile, or nil while it
// opens, when it does not play, or when too many play already.
func (pp *playerPool) get(a *app, m *Media) *ui.VideoPlayer {
	if !m.Kind.moves() {
		return nil
	}
	e := pp.entries[m.ID]
	if e == nil {
		if pp.active() >= pp.limit {
			return nil
		}
		e = &poolEntry{}
		pp.entries[m.ID] = e
		pp.open(a, m, e)
	}
	e.used, e.usedAt = pp.frame, time.Now()
	if e.p == nil || e.err != nil {
		return nil
	}
	if e.p.Err() != nil {
		e.err = e.p.Err()
		return nil
	}
	return e.p
}

func (pp *playerPool) active() int {
	n := 0
	for _, e := range pp.entries {
		if e.err == nil {
			n++
		}
	}
	return n
}

func (pp *playerPool) open(a *app, m *Media, e *poolEntry) {
	if m.Kind == KindVideo {
		p, err := video.Open(m.Path)
		if err != nil {
			e.err = err
			return
		}
		e.p = p.SetMuted(true).SetLoop(true)
		return
	}
	// A GIF decodes in Go: read it off the main thread.
	e.loading = true
	path := m.Path
	go func() {
		data, err := os.ReadFile(path)
		var p *ui.VideoPlayer
		if err == nil {
			var d ui.VideoDecoder
			d, err = ui.NewGIFDecoder(data)
			if err == nil {
				p, err = ui.NewVideoPlayer(d)
			}
		}
		a.win.Update(func() {
			e.loading = false
			if pp.entries[m.ID] != e {
				if p != nil {
					p.Close()
				}
				return
			}
			if err != nil {
				e.err = err
				return
			}
			e.p = p.SetMuted(true).SetLoop(true)
		})
	}()
}

// tick starts a frame, and sweep ends it: players no frame asked for in
// the last moment close, and their sound with them.
func (pp *playerPool) tick() { pp.frame++ }

// sweep closes the players not asked for lately, and returns whether some
// wait to close, for the view to look again.
func (pp *playerPool) sweep() bool {
	waiting := false
	for id, e := range pp.entries {
		if e.used == pp.frame {
			continue
		}
		if time.Since(e.usedAt) < 600*time.Millisecond {
			waiting = true
			continue
		}
		if e.p != nil {
			e.p.Close()
		}
		delete(pp.entries, id)
	}
	return waiting
}

// closeAll closes every player.
func (pp *playerPool) closeAll() {
	for id, e := range pp.entries {
		if e.p != nil {
			e.p.Close()
		}
		delete(pp.entries, id)
	}
}
