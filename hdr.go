package main

import (
	"errors"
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
				if a.win != nil {
					a.win.Invalidate()
				}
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
			a.win.Update(func() {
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
