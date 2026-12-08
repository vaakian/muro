// Package av is Muro's native module: what macOS's media frameworks do
// that native UI and Go don't, implemented in Swift (see AGENTS.md).
// High dynamic range above all: HDR video and photos shown as bright as
// the screen allows, and tone mapped to standard range where they can't
// be.
package av

import (
	"context"
	"io"
	"time"

	"github.com/egoist/mygo/native"
)

// Tools reads and converts media with AVFoundation and ImageIO.
//
//mygo:native
type Tools interface {
	// VideoIsHDR reports whether a video has HDR frames: HLG, PQ (HDR10)
	// or Dolby Vision.
	VideoIsHDR(ctx context.Context, path string) (bool, error)
	// PhotoIsHDR reports whether a photo has more than standard dynamic
	// range: a gain map, as iPhones and recent cameras write, or colors
	// with an HDR transfer (PQ, HLG).
	PhotoIsHDR(path string) bool
	// Poster returns a JPEG of the frame of a video at `at`, at most side
	// pixels long, tone mapped to standard dynamic range.
	Poster(ctx context.Context, path string, at time.Duration, side int) ([]byte, error)
	// ToneMap writes to out an MPEG-4 copy of an HDR video in standard
	// dynamic range, at most side pixels long, for where HDR can't show.
	ToneMap(ctx context.Context, path string, out string, side int) error
}

// Player plays a video with the system's player, in HDR on screens that
// show it.
//
//mygo:native
type Player interface {
	native.View
	io.Closer
	// Load plays the video of a file, from its start, paused; "" lets go
	// of the video.
	Load(path string)
	Play()
	Pause()
	// Seek goes to a position.
	Seek(to time.Duration)
	// SetRate sets the speed it plays at, 1 for normal.
	SetRate(rate float64)
	// SetVolume sets how loud it plays, from 0 to 1.
	SetVolume(volume float64)
	SetMuted(muted bool)
	// SetLoop plays it again from the start as it ends.
	SetLoop(loop bool)
	// SetTurn turns the video by degrees clockwise about its center, and
	// mirrors it left to right when flip, for a view standing upright over
	// the bounds of a turned box: the video then covers the largest box of
	// aspect (its width over its height) that turns within the view's
	// bounds, cut to that box with its corners rounded by radius, a
	// fraction of its width (0.5 for a circle). An aspect of 0 fits the
	// video upright into the bounds, as it is at first.
	SetTurn(degrees float64, flip bool, aspect float64, radius float64)
	// State tells where the player is.
	State() PlayerState
	// OnChange calls f as the state changes, and a few times a second as
	// it plays.
	OnChange(f func()) io.Closer
}

// PlayerState is what a Player tells of its video.
type PlayerState struct {
	// Ready says it can play: the duration and the size are known.
	Ready bool
	// Shown says a frame shows in the view.
	Shown bool
	// Playing says it plays now, and Ended that it got to the end.
	Playing bool
	Ended   bool
	// Position is where it is, and Duration how long the video is.
	Position time.Duration
	Duration time.Duration
	// Rate is the speed it plays at when it plays.
	Rate float64
	// Error says why it can't play, if so.
	Error string
}

// Photo shows a photo with the system, in HDR on screens that show it.
//
//mygo:native
type Photo interface {
	native.View
	// Load shows the photo of a file, fit into the view; "" none.
	Load(path string)
}
