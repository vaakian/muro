package main

import (
	"fmt"
	"github.com/egoist/mygo/i18n"
	msg "github.com/vaakian/muro/locales"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// viewer shows one item at a time over the window, large: pictures to zoom
// into, videos with their sound and controls, a strip of the others, and
// slideshows.
type viewer struct {
	list []*Media
	idx  int

	zoom       float32
	panX, panY float32

	player    vplayer
	playerFor string
	playerErr error
	muted     bool
	volume    float64
	loop      bool

	info        bool
	chromeUntil time.Time
	lastPtr     ui.Point

	slideshow bool
	slideAt   time.Time // when the item of the slideshow showed

	opened time.Time
	dir    float32 // which way the last step went
	moved  bool    // the item changed this frame, for the strip to follow
	film   ui.ScrollState
}

func newViewer(list []*Media, idx int) *viewer {
	return &viewer{
		list:        list,
		idx:         idx,
		zoom:        1,
		volume:      0.8,
		opened:      time.Now(),
		slideAt:     time.Now(),
		chromeUntil: time.Now().Add(3 * time.Second),
		moved:       true,
	}
}

func (v *viewer) cur() *Media { return v.list[v.idx] }

func (v *viewer) step(d int) {
	n := len(v.list)
	if n == 0 {
		return
	}
	v.go_((v.idx + d + n) % n)
	v.dir = float32(d)
}

func (v *viewer) go_(i int) {
	if i == v.idx {
		return
	}
	v.dir = 1
	if i < v.idx {
		v.dir = -1
	}
	v.idx = i
	v.zoom, v.panX, v.panY = 1, 0, 0
	v.slideAt = time.Now()
	v.moved = true
}

func (v *viewer) close() {
	if v.player != nil {
		v.player.Close()
		v.player = nil
	}
}

// ensurePlayer opens the player of the current item, when it is a video,
// and closes that of the item before: the system's for HDR, which shows
// it in HDR, else native UI's.
func (v *viewer) ensurePlayer(a *app) vplayer {
	m := v.cur()
	if v.playerFor == m.ID {
		return v.player
	}
	if v.player != nil {
		v.player.Close()
		v.player = nil
	}
	v.playerFor, v.playerErr = m.ID, nil
	switch m.Kind {
	case KindVideo:
		if view := a.hdrView(); m.HDR && view != nil {
			view.Load(m.Path)
			v.player = &hdrPlayer{view: view}
		} else {
			p, err := video.Open(m.Path)
			if err != nil {
				v.playerErr = err
				return nil
			}
			v.player = uiPlayer{p}
		}
		v.player.setVolume(v.volume)
		v.player.setMuted(v.muted)
		v.player.setLoop(v.loop && !v.slideshow)
		if hp, ok := v.player.(*hdrPlayer); ok {
			hp.Play()
		}
	case KindAnimated:
		// The pool decodes GIFs; the viewer takes its own from it.
		if p := a.play.get(a, m.ID, m); p != nil {
			return uiPlayer{p}
		}
		return nil
	}
	if v.player == nil {
		return nil
	}
	return v.player
}

func (a *app) viewerView(c *ui.Context, k colors) {
	v := a.viewer
	if v.idx >= len(v.list) {
		a.closeViewer()
		return
	}
	m := v.cur()
	now := time.Now()
	white := ui.RGB(255, 255, 255)
	chrome := now.Before(v.chromeUntil) || v.info || (m.Kind == KindVideo && v.player != nil && !v.player.Playing())
	if !chrome {
		// The pointer hides with the chrome, as in a film.
	} else {
		c.After(time.Until(v.chromeUntil) + 50*time.Millisecond)
	}

	player := v.ensurePlayer(a)
	if hp, ok := v.player.(*hdrPlayer); ok {
		hp.refresh()
	}
	if v.player != nil {
		if err := v.player.Err(); err != nil {
			v.playerErr = err
		}
	}

	// The pictures around the current one, so that stepping shows them at
	// once.
	for _, d := range []int{1, -1, 2} {
		j := (v.idx + d + len(v.list)) % len(v.list)
		a.pics.prefetch(v.list[j], picLarge)
	}

	// Slideshows go on by themselves.
	var progress float32
	if v.slideshow {
		interval := time.Duration(a.set().Interval * float64(time.Second))
		switch {
		case m.Kind == KindVideo && player != nil:
			if player.Ended() || v.playerErr != nil {
				v.step(1)
			}
			progress = 0
		default:
			el := now.Sub(v.slideAt)
			progress = float32(el.Seconds() / interval.Seconds())
			if el >= interval {
				v.step(1)
				progress = 0
			}
			c.AnimationFrame()
		}
	}

	v.keys(c, a)
	if a.viewer == nil {
		return
	}
	m = v.cur()

	ui.Overlay(c, func() {
		backdrop := ui.Box(c.Key("viewer")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(5, 5, 7, 0.985)).
			Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0}, Duration: 220 * time.Millisecond})
		if x, y, ok := backdrop.PointerPosition(); ok && (x != v.lastPtr.X || y != v.lastPtr.Y) {
			v.lastPtr = ui.Point{X: x, Y: y}
			v.chromeUntil = now.Add(2500 * time.Millisecond)
		}
		if !chrome && v.slideshow {
			backdrop.Cursor(ui.CursorNone)
		}
		backdrop.Children(func() {
			ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					a.viewerStage(c, k, v, m, player, progress)
					if !v.slideshow || chrome {
						a.filmstrip(c, k, v)
					}
				})
				if v.info {
					a.infoPanel(c, k, m)
				}
			})
			// The bar along the top.
			bar := c.TitleBar()
			top := ui.Row(c).Absolute().Top(0).Left(0).Right(b2f(v.info, 300, 0)).Height(max(bar.Height, 52)).
				Padding(0, bar.Right+14, 0, bar.Left+14).Gap(6).AlignItems(ui.Center).DragWindow().
				LinearGradient(ui.LinearGradient{Angle: 180, From: ui.RGBA(0, 0, 0, 0.55), To: ui.RGBA(0, 0, 0, 0)})
			if !chrome {
				top.Opacity(0).IgnoreInput(true)
			}
			top.Transition(ui.ElementTransition{Colors: true, Duration: 200 * time.Millisecond})
			top.Children(func() {
				ui.Column(c).Gap(1).MinWidth(0).Shrink(1).Children(func() {
					ui.Text(c, m.Name).FontSize(13).FontWeight(600).TextColor(white).SingleLine()
					ui.Text(c, msg.ViewerCounter(v.idx+1, len(v.list))).FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.55)).FontFeatures("tnum")
				})
				_, nativeHDR := v.player.(*hdrPlayer)
				if (m.Kind == KindVideo && nativeHDR) || a.photoIsHDR(m) {
					ui.Text(c, msg.Hdr()).FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(ui.RGB(255, 214, 102)).
						Padding(2, 6).Radius(5).Border(1, ui.RGBA(255, 214, 102, 0.55)).Shrink(0).MarginLeft(4)
				}
				ui.Spacer(c)
				dk := k
				dk.muted, dk.text, dk.hover, dk.accentSoft = ui.RGBA(255, 255, 255, 0.75), white, ui.RGBA(255, 255, 255, 0.12), ui.RGBA(255, 255, 255, 0.16)
				if m.Kind != KindVideo {
					if a.iconButton(c, "v-zoomout", icZoomOut, tip(msg.ZoomOut(), "−"), false, dk).Clicked() {
						v.setZoom(v.zoom / 1.4)
					}
					if a.iconButton(c, "v-zoomin", icZoomIn, tip(msg.ZoomIn(), "+"), false, dk).Clicked() {
						v.setZoom(v.zoom * 1.4)
					}
				}
				ic := icPresent
				if v.slideshow {
					ic = icPause
				}
				if a.iconButton(c, "v-slides", ic, tip(msg.Slideshow(), "S"), v.slideshow, dk).Clicked() {
					v.toggleSlideshow()
				}
				fav := icHeart
				if a.store.Favorites[m.ID] {
					fav = icHeartOn
				}
				if a.iconButton(c, "v-fav", fav, tip(msg.Favorite(), "F"), a.store.Favorites[m.ID], dk).Clicked() {
					a.toggleFavorite(m.ID)
				}
				add := a.iconButton(c, "v-board", icBoard, msg.AddToWall(), false, dk)
				add.Menu(func(mn *ui.Menu) { a.addToBoardMenu(mn, []string{m.ID}) })
				if a.iconButton(c, "v-reveal", icReveal, msg.RevealInFinder(), false, dk).Clicked() {
					a.reveal(m)
				}
				if a.iconButton(c, "v-info", icInfo, tip(msg.Info(), "I"), v.info, dk).Clicked() {
					v.info = !v.info
				}
				fs := icExpand
				if a.fullScreen() {
					fs = icShrink
				}
				if a.iconButton(c, "v-fs", fs, tip(msg.FullScreen(), "⌃⌘F"), false, dk).Clicked() {
					a.win.ToggleFullScreen()
				}
				if a.iconButton(c, "v-close", icClose, tip(msg.Close(), "Esc"), false, dk).Clicked() {
					a.closeViewer()
				}
			})
			// A slideshow's progress, a hairline along the top.
			if v.slideshow && progress > 0 {
				ui.Box(c).Absolute().Top(0).Left(0).Height(2).WidthPercent(clamp(progress, 0, 1) * 100).Background(k.accent.Alpha(0.9))
			}
		})
	})
	v.moved = false
}

func (v *viewer) toggleSlideshow() {
	v.slideshow = !v.slideshow
	v.slideAt = time.Now()
	if v.player != nil {
		v.player.setLoop(v.loop && !v.slideshow)
	}
}

func (v *viewer) setZoom(z float32) {
	v.zoom = clamp(z, 1, 12)
	if v.zoom == 1 {
		v.panX, v.panY = 0, 0
	}
}

// viewerStage is the picture or the video, with the arrows by its sides.
func (a *app) viewerStage(c *ui.Context, k colors, v *viewer, m *Media, player vplayer, progress float32) {
	white := ui.RGB(255, 255, 255)
	stage := ui.Box(c.Key("stage")).Grow(1).MinHeight(0).Clip()
	sb := stage.Bounds()
	stage.HandleInput(func(ev ui.InputEvent) bool {
		if m.Kind == KindVideo {
			return false
		}
		switch ev.Kind {
		case ui.InputZoom:
			v.zoomAt(ev.Scale, ev.X, ev.Y, sb)
			return true
		case ui.InputScroll:
			if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 || !ev.Precise {
				f := float32(math.Pow(1.0025, float64(-ev.DY)))
				if !ev.Precise {
					f = b2f(ev.DY < 0, 1.25, 0.8)
				}
				v.zoomAt(f, ev.X, ev.Y, sb)
				return true
			}
			if v.zoom > 1 {
				v.panX -= ev.DX
				v.panY -= ev.DY
				v.clampPan(sb)
				return true
			}
			// A swipe sideways steps, as a touchpad flicks through photos.
			if !ev.Momentum && math.Abs(float64(ev.DX)) > 30 && math.Abs(float64(ev.DX)) > 2*math.Abs(float64(ev.DY)) {
				if ev.DX > 0 {
					v.step(1)
				} else {
					v.step(-1)
				}
				return true
			}
		}
		return false
	})
	if dx, dy, held := stage.Dragged(); held && v.zoom > 1 {
		v.panX += dx
		v.panY += dy
		v.clampPan(sb)
	}
	if v.zoom > 1 {
		stage.Cursor(ui.CursorGrab)
	}
	if stage.DoubleClicked() && m.Kind != KindVideo {
		if v.zoom > 1 {
			v.setZoom(1)
		} else {
			x, y, _ := stage.PointerPosition()
			v.zoomAt(2.5, x, y, sb)
		}
	}
	stage.Children(func() {
		// The item, keyed, so that stepping slides one out and the next in.
		enter := &ui.Motion{X: 60 * v.dir, Opacity: 0}
		exit := &ui.Motion{X: -60 * v.dir, Opacity: 0}
		if v.slideshow {
			enter, exit = &ui.Motion{Opacity: 0, Scale: 1.02}, &ui.Motion{Opacity: 0}
		}
		tr := ui.ElementTransition{Enter: enter, Exit: exit, Duration: 320 * time.Millisecond, Ease: ui.EaseOut}
		if v.slideshow {
			tr.Duration = 900 * time.Millisecond
			tr.Ease = ui.EaseInOut
		}
		item := ui.Box(c.Key(m.ID)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(56, 24, 24, 24).Transition(tr)
		item.Children(func() {
			switch {
			case m.Kind.moves() && player != nil:
				if !player.Ready() {
					if bmp := a.pics.get(m, picLarge); bmp != nil {
						ui.Image(c, bmp).Fill().Fit(ui.Contain)
					}
				}
				switch p := player.(type) {
				case uiPlayer:
					ui.Video(c, p.VideoPlayer).Absolute().Top(56).Left(24).Right(24).Bottom(24).Fit(ui.Contain)
				case *hdrPlayer:
					ui.NativeView(c, p.view).Absolute().Top(56).Left(24).Right(24).Bottom(24)
				}
				if !player.Ready() && v.playerErr == nil {
					ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() { ui.Spinner(c) })
				}
			default:
				// An HDR photo shows in the system's view, as bright as the
				// screen allows, unless zoomed or pushed in by Ken Burns.
				if a.photoIsHDR(m) && v.zoom <= 1.01 && !(v.slideshow && a.set().KenBurns) {
					if view := a.photoView(); view != nil {
						view.Load(m.Path)
						ui.NativeView(c, view).Absolute().Top(56).Left(24).Right(24).Bottom(24)
						break
					}
				}
				bmp := a.pics.get(m, picFull)
				if bmp == nil {
					if a.pics.failed(m, picFull) {
						ui.Column(c).Fill().Center().Gap(8).Children(func() {
							ui.Icon(c, icImage).Size(40, 40).TextColor(ui.RGBA(255, 255, 255, 0.4))
							ui.Text(c, msg.CantShow()).TextColor(ui.RGBA(255, 255, 255, 0.6))
						})
					} else {
						ui.Box(c).Fill().Center().Children(func() { ui.Spinner(c) })
					}
					break
				}
				img := ui.Image(c.Key("pic"), bmp).Fill().Fit(ui.Contain)
				z := v.zoom
				tx, ty := v.panX, v.panY
				if v.slideshow && a.set().KenBurns && m.Kind == KindImage {
					// A slow push in, each picture its own way.
					p := clamp(progress, 0, 1.2)
					z *= 1 + 0.07*p
					dir := float32(len(m.ID)%2*2 - 1)
					tx += dir * 18 * p
					ty += -10 * p
				}
				img.Scale(z, z).Translate(tx, ty)
				if time.Since(v.opened) < 120*time.Millisecond {
					img.Transition(ui.ElementTransition{Match: picMatch{m.ID}, Fly: true, Animation: &ui.Snappy})
				}
			}
			if m.Kind == KindVideo && (player == nil || v.playerErr != nil) {
				if v.playerErr != nil {
					ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(8).Children(func() {
						ui.Text(c, msg.CantPlay()).FontSize(15).FontWeight(600).TextColor(white)
						ui.Text(c, v.playerErr.Error()).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.6)).MaxWidth(420).TextAlign(ui.Center)
						if ui.Button(c, msg.OpenWithDefaultApp()).Clicked() {
							a.openExternal(m)
						}
					})
				}
			}
		})
		// Clicking a video plays and pauses it.
		if m.Kind == KindVideo && player != nil && item.Clicked() {
			togglePlay(player)
			v.chromeUntil = time.Now().Add(2500 * time.Millisecond)
		}

		chrome := time.Now().Before(v.chromeUntil)
		// The arrows by the sides.
		if len(v.list) > 1 {
			for _, d := range []int{-1, 1} {
				ic := icLeft
				if d > 0 {
					ic = icRight
				}
				arrow := ui.ButtonBase(c.Key(fmt.Sprint("arrow", d))).Absolute().TopPercent(50).Size(44, 44).Margin(-22, 0, 0, 0).
					Radius(22).Center().Background(ui.RGBA(255, 255, 255, 0.10)).Label(map[int]string{-1: msg.Previous(), 1: msg.Next()}[d])
				if d < 0 {
					arrow.Left(16)
				} else {
					arrow.Right(16)
				}
				if arrow.Hovered() {
					arrow.Background(ui.RGBA(255, 255, 255, 0.2))
				}
				if !chrome {
					arrow.Opacity(0)
				}
				arrow.Transition(ui.ElementTransition{Colors: true, Duration: 150 * time.Millisecond})
				arrow.Children(func() { ui.Icon(c, ic).Size(22, 22).TextColor(white) })
				if arrow.Clicked() {
					v.step(d)
				}
			}
		}
		if m.Kind == KindVideo && player != nil && (chrome || !player.Playing()) {
			a.videoControls(c, k, v, player)
		}
		if v.zoom > 1.01 {
			ui.Text(c, fmt.Sprintf("%.0f%%", v.zoom*100)).FontSize(11).FontWeight(600).TextColor(white).
				Absolute().Bottom(14).Left(16).Padding(3, 8).Radius(99).Background(ui.RGBA(0, 0, 0, 0.5))
		}
	})
}

func (v *viewer) zoomAt(f, x, y float32, b ui.Rect) {
	old := v.zoom
	v.setZoom(v.zoom * f)
	if v.zoom == old || v.zoom == 1 {
		return
	}
	// Keep the point under the pointer where it is.
	cx, cy := x-b.W/2, y-b.H/2
	r := v.zoom / old
	v.panX = cx - (cx-v.panX)*r
	v.panY = cy - (cy-v.panY)*r
	v.clampPan(b)
}

func (v *viewer) clampPan(b ui.Rect) {
	mx := b.W * (v.zoom - 1) / 2
	my := b.H * (v.zoom - 1) / 2
	v.panX = clamp(v.panX, -mx, mx)
	v.panY = clamp(v.panY, -my, my)
}

func togglePlay(p vplayer) {
	if p.Playing() {
		p.Pause()
	} else {
		p.Play()
	}
}

// videoControls is the bar of a video: play, its time, the seek bar, the
// sound, the speed and looping.
func (a *app) videoControls(c *ui.Context, k colors, v *viewer, p vplayer) {
	white := ui.RGB(255, 255, 255)
	dim := ui.RGBA(255, 255, 255, 0.7)
	dk := k
	dk.muted, dk.text, dk.hover, dk.accentSoft = dim, white, ui.RGBA(255, 255, 255, 0.12), ui.RGBA(255, 255, 255, 0.16)
	if p.Playing() {
		c.After(250 * time.Millisecond)
	}
	ui.Row(c.Key("controls")).Absolute().Bottom(18).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
		ui.Row(c).Width(640).MaxWidthPercent(92).Padding(6, 10).Gap(8).Radius(14).AlignItems(ui.Center).
			Background(ui.RGBA(20, 20, 24, 0.78)).Border(1, ui.RGBA(255, 255, 255, 0.08)).
			Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Enter: &ui.Motion{Opacity: 0, Y: 10}, Exit: &ui.Motion{Opacity: 0, Y: 10}, Duration: 180 * time.Millisecond}).
			Children(func() {
				ic := icPlay
				if p.Playing() {
					ic = icPause
				}
				if a.iconButton(c, "play", ic, tip(msg.PlayPause(), "Space"), false, dk).Clicked() {
					togglePlay(p)
				}
				dur := p.Duration()
				pos := p.Position()
				ui.Text(c, clock(pos)).FontSize(11).TextColor(dim).FontFeatures("tnum").Width(40).TextAlign(ui.End)
				// The seek bar: press or drag anywhere along it.
				track := ui.Box(c.Key("seek")).Grow(1).Height(22).Cursor(ui.CursorPointer).Center()
				hover := track.Hovered() || track.Pressed()
				if x, _, _ := track.PointerPosition(); track.Pressed() && dur > 0 {
					w := track.Bounds().W
					if w > 0 {
						f := clamp(x/w, 0, 1)
						p.Seek(time.Duration(float64(f) * float64(dur)))
					}
				}
				track.Children(func() {
					f := float32(0)
					if dur > 0 {
						f = float32(pos.Seconds() / dur.Seconds())
					}
					h := b2f(hover, 6, 4)
					ui.Box(c).FillWidth().Height(h).Radius(3).Background(ui.RGBA(255, 255, 255, 0.18)).Children(func() {
						ui.Box(c).Height(h).WidthPercent(clamp(f, 0, 1) * 100).Radius(3).Background(k.accent)
					})
				})
				ui.Text(c, clock(dur)).FontSize(11).TextColor(dim).FontFeatures("tnum").Width(40)
				vic := icVolume
				if v.muted || v.volume == 0 {
					vic = icMuted
				}
				if a.iconButton(c, "mute", vic, tip(msg.Mute(), "M"), false, dk).Clicked() {
					v.muted = !v.muted
					p.setMuted(v.muted)
				}
				vol := v.volume
				if ui.Slider(c.Key("vol"), &vol, 0, 1).Width(70).Label(msg.Volume()).Changed() {
					v.volume, v.muted = vol, false
					p.setVolume(vol)
					p.setMuted(false)
				}
				rate := ui.ButtonBase(c.Key("rate")).Padding(4, 6).Radius(6).Label(msg.Speed()).Tooltip(msg.Speed())
				if rate.Hovered() {
					rate.Background(dk.hover)
				}
				rate.Children(func() {
					ui.Text(c, fmt.Sprintf("%gx", p.Rate())).FontSize(11).FontWeight(650).TextColor(dim).FontFeatures("tnum")
				})
				rate.Menu(func(mn *ui.Menu) {
					for _, r := range []float64{0.25, 0.5, 1, 1.25, 1.5, 2} {
						if mn.Item(fmt.Sprintf("%gx", r)).Checked(p.Rate() == r).Chosen() {
							p.setRate(r)
						}
					}
				})
				if a.iconButton(c, "loop", icRepeat, tip(msg.Loop(), "L"), v.loop, dk).Clicked() {
					v.loop = !v.loop
					p.setLoop(v.loop)
				}
			})
	})
}

// filmstrip is a strip of the items around the current one, to jump to.
func (a *app) filmstrip(c *ui.Context, k colors, v *viewer) {
	if len(v.list) < 2 {
		return
	}
	const h = 54
	from := max(0, v.idx-40)
	to := min(len(v.list), v.idx+41)
	strip := ui.ScrollHorizontal(c.Key("film")).TrackScroll(&v.film).Height(h+20).Shrink(0).Padding(6, 16, 14, 16).Gap(4).Scrollbars(false)
	strip.Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Margin(0, ui.Auto).Children(func() {
			for i := from; i < to; i++ {
				m := v.list[i]
				on := i == v.idx
				w := clamp(h*m.Aspect(), h*0.6, h*1.8)
				t := ui.ButtonBase(c.Key(m.ID)).Size(w, h).Radius(5).Clip().Background(placeholderColor(m.ID, true)).Label(m.Name)
				if on {
					t.Border(2, ui.RGB(255, 255, 255))
				} else {
					t.Opacity(b2f(t.Hovered(), 0.95, 0.5))
				}
				t.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
				t.Children(func() {
					if bmp := a.pics.get(m, picSmall); bmp != nil {
						ui.Image(c, bmp).Fill().Fit(ui.Cover)
					}
					if m.Kind == KindVideo {
						ui.Icon(c, icPlay).Size(10, 10).TextColor(ui.RGB(255, 255, 255)).Absolute().Bottom(4).Left(4)
					}
				})
				if on && v.moved {
					t.ScrollIntoView(ui.ScrollIntoViewOptions{Inline: ui.ScrollCenter, Animation: &ui.Smooth})
				}
				if t.Clicked() {
					v.go_(i)
				}
			}
		})
	})
}

// infoPanel tells about the item.
func (a *app) infoPanel(c *ui.Context, k colors, m *Media) {
	white := ui.RGB(255, 255, 255)
	dim := ui.RGBA(255, 255, 255, 0.5)
	ui.Scroll(c.Key("info")).Width(300).Shrink(0).Background(ui.RGBA(255, 255, 255, 0.04)).
		BorderWidth(0, 0, 0, 1).BorderColor(ui.RGBA(255, 255, 255, 0.07)).Padding(64, 20, 20, 20).Gap(16).
		Transition(ui.ElementTransition{Enter: &ui.Motion{X: 40, Opacity: 0}, Exit: &ui.Motion{X: 40, Opacity: 0}, Duration: 200 * time.Millisecond}).
		Children(func() {
			ui.Text(c, m.Name).FontSize(16).FontWeight(650).TextColor(white).Wrap()
			row := func(label, value string) {
				if value == "" {
					return
				}
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, strings.ToUpper(label)).FontSize(10.5).FontWeight(600).TextColor(dim).LetterSpacing(0.4)
					ui.Text(c, value).FontSize(13).TextColor(white).Selectable()
				})
			}
			kind := map[Kind]string{KindImage: msg.KindPhoto(), KindVideo: msg.KindVideo(), KindAnimated: msg.KindGIF()}[m.Kind]
			row(msg.InfoKind(), kind+" · "+filepath.Ext(m.Name))
			if m.W > 0 {
				mp := float64(m.W*m.H) / 1e6
				row(msg.InfoDimensions(), fmt.Sprintf("%d × %d  (%.1f MP)", m.W, m.H, mp))
			}
			if m.Duration > 0 {
				row(msg.InfoDuration(), clock(m.Duration))
			}
			if m.HDR || a.photoIsHDR(m) {
				row(msg.InfoRange(), msg.Hdr())
			}
			row(msg.InfoSize(), humanSize(m.Size))
			row(msg.InfoModified(), i18n.FormatDate(i18n.Locale(), m.ModTime, i18n.DateOptions{Date: i18n.MediumStyle, Time: i18n.ShortStyle}))
			row(msg.InfoFolder(), filepath.Dir(m.Path))
			var walls []string
			for _, b := range a.store.Boards {
				if b.has(m.ID) {
					walls = append(walls, b.Name)
				}
			}
			if len(walls) > 0 {
				s := walls[0]
				for _, w := range walls[1:] {
					s += ", " + w
				}
				row(msg.InfoOnWalls(), s)
			}
			ui.Row(c).Gap(8).MarginTop(6).Children(func() {
				if ui.Button(c, msg.Reveal()).Clicked() {
					a.reveal(m)
				}
				if ui.Button(c, msg.OpenWith()).Clicked() {
					a.openExternal(m)
				}
				if ui.Button(c, msg.CopyPath()).Clicked() {
					mygo.Clipboard.WriteText(m.Path)
					a.toast(msg.CopiedPath())
				}
			})
		})
}

// keys of the viewer.
func (v *viewer) keys(c *ui.Context, a *app) {
	if a.palette.Open {
		return
	}
	m := v.cur()
	wake := func() { v.chromeUntil = time.Now().Add(2500 * time.Millisecond) }
	switch {
	case c.Shortcut(0, ui.KeyEscape):
		if v.zoom > 1 {
			v.setZoom(1)
		} else if a.fullScreen() && v.slideshow {
			a.win.SetFullScreen(false)
			v.slideshow = false
		} else {
			a.closeViewer()
		}
	case c.Shortcut(0, ui.KeyRight), c.Shortcut(0, ui.KeyPageDown):
		v.step(1)
	case c.Shortcut(0, ui.KeyLeft), c.Shortcut(0, ui.KeyPageUp):
		v.step(-1)
	case c.Shortcut(0, ui.KeyHome):
		v.go_(0)
	case c.Shortcut(0, ui.KeyEnd):
		v.go_(len(v.list) - 1)
	case c.Shortcut(0, ui.KeySpace):
		if m.Kind == KindVideo && v.player != nil {
			togglePlay(v.player)
			wake()
		} else {
			v.toggleSlideshow()
		}
	case c.Shortcut(0, ui.KeyS):
		v.toggleSlideshow()
	case c.Shortcut(0, ui.KeyI):
		v.info = !v.info
	case c.Shortcut(0, ui.KeyF):
		a.toggleFavorite(m.ID)
	case c.Shortcut(0, ui.KeyM):
		v.muted = !v.muted
		if v.player != nil {
			v.player.setMuted(v.muted)
		}
		wake()
	case c.Shortcut(0, ui.KeyL):
		v.loop = !v.loop
		if v.player != nil {
			v.player.setLoop(v.loop)
		}
	case c.Shortcut(0, ui.KeyEqual), c.Shortcut(ui.Cmd, ui.KeyEqual):
		v.setZoom(v.zoom * 1.4)
	case c.Shortcut(0, ui.KeyMinus), c.Shortcut(ui.Cmd, ui.KeyMinus):
		v.setZoom(v.zoom / 1.4)
	case c.Shortcut(0, ui.Key0), c.Shortcut(ui.Cmd, ui.Key0):
		v.setZoom(1)
	case c.Shortcut(ui.Shift, ui.KeyRight) && v.player != nil:
		v.player.Seek(v.player.Position() + 5*time.Second)
		wake()
	case c.Shortcut(ui.Shift, ui.KeyLeft) && v.player != nil:
		v.player.Seek(max(0, v.player.Position()-5*time.Second))
		wake()
	case c.Shortcut(0, ui.KeyUp):
		if v.player != nil {
			v.volume = min(1, v.volume+0.1)
			v.player.setVolume(v.volume)
			wake()
		} else {
			v.step(-1)
		}
	case c.Shortcut(0, ui.KeyDown):
		if v.player != nil {
			v.volume = max(0, v.volume-0.1)
			v.player.setVolume(v.volume)
			wake()
		} else {
			v.step(1)
		}
	}
}
