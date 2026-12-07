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
	asked   bool // a binding asked for a player since the frame began
}

func newPlayerPool() *playerPool {
	return &playerPool{entries: map[string]*poolEntry{}, limit: 24}
}

// get returns a muted, looping player of m, under key, for a tile, or nil
// while it opens, when it does not play, or when too many play already.
// Tiles of the same media share a key; items of a wall have their own, to
// play and pause apart.
func (pp *playerPool) get(a *app, key string, m *Media) *ui.VideoPlayer {
	if !m.Kind.moves() {
		return nil
	}
	e := pp.entries[key]
	if e == nil {
		if pp.active() >= pp.limit {
			return nil
		}
		e = &poolEntry{}
		pp.entries[key] = e
		pp.open(a, key, m, e)
	}
	e.used, e.usedAt = pp.frame, time.Now()
	pp.asked = true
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

// peek returns the player under key, without asking for it.
func (pp *playerPool) peek(key string) *ui.VideoPlayer {
	if e := pp.entries[key]; e != nil && e.err == nil {
		return e.p
	}
	return nil
}

// has reports whether there is a player under key, playing or paused.
func (pp *playerPool) has(key string) bool {
	e := pp.entries[key]
	return e != nil && e.p != nil
}

func (pp *playerPool) open(a *app, key string, m *Media, e *poolEntry) {
	if m.Kind == KindVideo {
		path := m.Path
		if m.HDR && avTools != nil {
			// HDR frames show dim and flat in native UI, which draws in
			// standard range: play a copy the system tone mapped.
			sdr := a.pics.sdrPath(m)
			if _, err := os.Stat(sdr); err != nil {
				e.loading = true
				go a.pics.toneMap(m, func(err error) {
					a.post(func() {
						e.loading = false
						if pp.entries[key] != e {
							return
						}
						if err != nil {
							sdr = m.Path // the original, dim as it is
						}
						pp.openVideo(sdr, e)
					})
				})
				return
			}
			path = sdr
		}
		pp.openVideo(path, e)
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
		a.post(func() {
			e.loading = false
			if pp.entries[key] != e {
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

// openVideo opens the player of a video file for e.
func (pp *playerPool) openVideo(path string, e *poolEntry) {
	p, err := video.Open(path)
	if err != nil {
		e.err = err
		return
	}
	e.p = p.SetMuted(true).SetLoop(true)
}

// tick starts a frame as the state changes, and sweep ends it: players no
// binding asked for in the last moment close, and their sound with them.
// A frame no binding asked in yet goes on, so that changes coming at once
// count as one.
func (pp *playerPool) tick() {
	if pp.asked {
		pp.frame++
		pp.asked = false
	}
}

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
