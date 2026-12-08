package main

import (
	"errors"
	"io"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/vaakian/muro/modules/av"
)

// avTools is the native module's tools, nil where it isn't built, as in
// tests: then posters come from FFmpeg and HDR shows in standard range.
var avTools av.Tools

// vplayer is a player of the viewer: native UI's, or the system's for
// HDR video.
type vplayer interface {
	Ready() bool
	Playing() bool
	Ended() bool
	Err() error
	Play()
	Pause()
	Seek(to time.Duration)
	Position() time.Duration
	Duration() time.Duration
	Rate() float64
	setRate(r float64)
	setVolume(v float64)
	setMuted(m bool)
	setLoop(l bool)
	Close()
}

// uiPlayer is native UI's player, which shows frames in standard range.
type uiPlayer struct{ *ui.VideoPlayer }

func (p uiPlayer) setRate(r float64)   { p.SetRate(r) }
func (p uiPlayer) setVolume(v float64) { p.SetVolume(v) }
func (p uiPlayer) setMuted(m bool)     { p.SetMuted(m) }
func (p uiPlayer) setLoop(l bool)      { p.SetLoop(l) }

// hdrPlayer is the system's player in its own view, which plays HDR as
// bright as the screen allows. Its state is read once a frame.
type hdrPlayer struct {
	view av.Player
	st   av.PlayerState
}

func (h *hdrPlayer) refresh()                { h.st = h.view.State() }
func (h *hdrPlayer) Ready() bool             { return h.st.Ready }
func (h *hdrPlayer) Playing() bool           { return h.st.Playing }
func (h *hdrPlayer) Ended() bool             { return h.st.Ended }
func (h *hdrPlayer) Position() time.Duration { return h.st.Position }
func (h *hdrPlayer) Duration() time.Duration { return h.st.Duration }
func (h *hdrPlayer) Rate() float64           { return h.st.Rate }
func (h *hdrPlayer) setRate(r float64)       { h.view.SetRate(r); h.st.Rate = r }
func (h *hdrPlayer) setVolume(v float64)     { h.view.SetVolume(v) }
func (h *hdrPlayer) setMuted(m bool)         { h.view.SetMuted(m) }
func (h *hdrPlayer) setLoop(l bool)          { h.view.SetLoop(l) }
func (h *hdrPlayer) Play()                   { h.view.Play(); h.st.Playing, h.st.Ended = true, false }
func (h *hdrPlayer) Pause()                  { h.view.Pause(); h.st.Playing = false }
func (h *hdrPlayer) Close()                  { h.view.Load("") }

func (h *hdrPlayer) Seek(to time.Duration) {
	h.view.Seek(to)
	h.st.Position, h.st.Ended = to, false
}

func (h *hdrPlayer) Err() error {
	if h.st.Error != "" {
		return errors.New(h.st.Error)
	}
	return nil
}

// hdrView returns the system's player view, made once, or nil without the
// native module.
func (a *app) hdrView() av.Player {
	if a.hdrPlayer == nil && a.hdrPlayerErr == nil && avTools != nil {
		a.hdrPlayer, a.hdrPlayerErr = av.NewPlayer()
		if a.hdrPlayer != nil {
			a.hdrPlayer.OnChange(func() {
				a.onMain(func() {
					if a.viewer != nil {
						a.viewer.refreshHDR()
					}
				})
			})
		}
	}
	return a.hdrPlayer
}

// photoView returns the system's photo view, made once, or nil without
// the native module.
func (a *app) photoView() av.Photo {
	if a.hdrPhoto == nil && a.hdrPhotoErr == nil && avTools != nil {
		a.hdrPhoto, a.hdrPhotoErr = av.NewPhoto()
	}
	return a.hdrPhoto
}

// photoIsHDR reports whether a photo has HDR, asking the system once off
// the main thread; false until it answers.
func (a *app) photoIsHDR(m *Media) bool {
	if avTools == nil || m.Kind != KindImage {
		return false
	}
	st, ok := a.hdrPhotos[m.ID]
	if !ok {
		a.hdrPhotos[m.ID] = hdrChecking
		path := m.Path
		go func() {
			hdr := avTools.PhotoIsHDR(path)
			a.post(func() {
				a.hdrPhotos[m.ID] = map[bool]int8{true: hdrYes, false: hdrNo}[hdr]
			})
		}()
		return false
	}
	return st == hdrYes
}

// What is known of a photo's HDR.
const (
	hdrChecking int8 = iota
	hdrNo
	hdrYes
)

// maxWallHDR is how many HDR videos of the walls play in the system's
// player at once; more play the tone mapped copy, in standard range.
const maxWallHDR = 8

// wallHDR is the system's player of an HDR video on a wall, in a view of
// its own that native UI shows in the item, under what paints after it:
// as bright as the screen allows, where native UI draws in standard range.
// Its state is read once a frame.
type wallHDR struct {
	view    av.Player
	st      av.PlayerState
	changes io.Closer
	// What it was last told, so a frame tells only what changed.
	playing, muted bool
	turn           [4]float64
	used           int64 // the frame that last asked for it
	usedAt         time.Time
	failed         bool
}

// wallPlayer returns the system's player of HDR video m under key, made
// as the item first asks, muted and looping, or nil without the native
// module, past maxWallHDR, or when it failed: then the item plays the tone
// mapped copy.
func (a *app) wallPlayer(key string, m *Media) *wallHDR {
	if avTools == nil || m.Kind != KindVideo || !m.HDR {
		return nil
	}
	w := a.wallHDR[key]
	if w == nil {
		if a.liveWallHDR() >= maxWallHDR {
			return nil
		}
		view, err := av.NewPlayer()
		if err != nil {
			return nil
		}
		w = &wallHDR{view: view, muted: true}
		w.changes = view.OnChange(func() {
			a.onMain(func() {
				// The item looks again as a frame first shows, or as it
				// fails; playing on, it needs nothing of the window.
				st := w.view.State()
				if st.Shown != w.st.Shown || st.Error != w.st.Error {
					a.dirty()
				}
			})
		})
		view.SetMuted(true)
		view.SetLoop(true)
		view.Load(m.Path)
		a.wallHDR[key] = w
	}
	w.used, w.usedAt = a.play.frame, time.Now()
	a.play.asked = true
	if w.failed {
		return nil
	}
	w.st = w.view.State()
	if w.st.Error != "" {
		w.failed = true
		w.view.Load("")
		return nil
	}
	return w
}

// liveWallHDR counts the wall's players that did not fail.
func (a *app) liveWallHDR() int {
	n := 0
	for _, w := range a.wallHDR {
		if !w.failed {
			n++
		}
	}
	return n
}

// setPlaying plays or pauses the video.
func (w *wallHDR) setPlaying(on bool) {
	if on == w.playing {
		return
	}
	w.playing = on
	if on {
		w.view.Play()
	} else {
		w.view.Pause()
	}
}

// setMuted mutes the video or lets it be heard.
func (w *wallHDR) setMuted(on bool) {
	if on != w.muted {
		w.muted = on
		w.view.SetMuted(on)
	}
}

// setTurn turns and mirrors the video as its item, of aspect width over
// height, and cuts it to the item's frame, of corners rounded by radius,
// a fraction of its width.
func (w *wallHDR) setTurn(degrees float64, flip bool, aspect, radius float64) {
	t := [4]float64{degrees, float64(b2f(flip, 1, 0)), aspect, radius}
	if t != w.turn {
		w.turn = t
		w.view.SetTurn(degrees, flip, aspect, radius)
	}
}

// sweepWallHDR closes the wall's players no frame asked for lately, and
// returns whether some wait to close, for the view to look again.
func (a *app) sweepWallHDR() bool {
	waiting := false
	for key, w := range a.wallHDR {
		if w.used == a.play.frame {
			continue
		}
		if time.Since(w.usedAt) < 600*time.Millisecond {
			waiting = true
			continue
		}
		w.close()
		delete(a.wallHDR, key)
	}
	return waiting
}

// closeWallHDR closes every player of the walls.
func (a *app) closeWallHDR() {
	for key, w := range a.wallHDR {
		w.close()
		delete(a.wallHDR, key)
	}
}

func (w *wallHDR) close() {
	w.changes.Close()
	w.view.Close()
}
