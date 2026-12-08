package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	msg "github.com/vaakian/muro/locales"
)

// viewer shows one item at a time over the window, large: pictures to zoom
// into, videos with their sound and controls, a strip of the others, and
// slideshows.
type viewer struct {
	a    *app
	list []*Media
	idx  int

	zoom       float32
	panX, panY float32
	drag       *ui.Point // where a drag panning the zoomed picture was

	player    vplayer
	playerFor int // the index the player is of, or -1
	playerErr error
	muted     bool
	volume    *ui.Signal[float64]
	loop      bool

	info        bool
	chromeUntil time.Time
	hiding      bool // a timer hides the chrome

	slideshow bool
	slideFor  time.Duration       // how long the item of the slideshow showed
	progress  *ui.Signal[float32] // of the slideshow's item, 0 to 1
	clock     *ui.Signal[int]     // moves as the system's player plays

	opened time.Time
	dir    float32 // which way the last step went
	film   *ui.ScrollState
}

func newViewer(a *app, list []*Media, idx int) *viewer {
	return &viewer{
		a:           a,
		list:        list,
		idx:         idx,
		zoom:        1,
		playerFor:   -1,
		volume:      ui.NewSignal(0.8),
		progress:    ui.NewSignal[float32](0),
		clock:       ui.NewSignal(0),
		film:        ui.NewScrollState(),
		opened:      time.Now(),
		chromeUntil: time.Now().Add(3 * time.Second),
		dir:         1,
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
	v.slideFor = 0
	v.progress.Set(0)
	v.ensurePlayer()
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
func (v *viewer) ensurePlayer() {
	a := v.a
	if v.playerFor == v.idx {
		return
	}
	if v.player != nil {
		v.player.Close()
		v.player = nil
	}
	m := v.cur()
	v.playerFor, v.playerErr = v.idx, nil
	if m.Kind != KindVideo {
		return
	}
	if view := a.hdrView(); m.HDR && view != nil {
		view.Load(m.Path)
		v.player = &hdrPlayer{view: view}
	} else {
		p, err := video.Open(m.Path)
		if err != nil {
			v.playerErr = err
			return
		}
		v.player = uiPlayer{p}
	}
	v.player.setVolume(v.volume.Peek())
	v.player.setMuted(v.muted)
	v.player.setLoop(v.loop && !v.slideshow)
	v.player.Play()
}

// chrome reports whether the bars and arrows show: for a moment after the
// pointer moves, while the info shows, and while a video is paused.
func (v *viewer) chrome() bool {
	if time.Now().Before(v.chromeUntil) || v.info {
		return true
	}
	return v.cur().Kind == KindVideo && v.player != nil && !v.player.Playing()
}

// wake shows the chrome for a moment.
func (v *viewer) wake() {
	v.chromeUntil = time.Now().Add(2500 * time.Millisecond)
	v.hideLater()
}

// hideLater has the window look again as the chrome's moment ends.
func (v *viewer) hideLater() {
	a := v.a
	if v.hiding || a.c == nil {
		return
	}
	v.hiding = true
	a.c.After(time.Until(v.chromeUntil)+50*time.Millisecond, func() {
		v.hiding = false
		if a.viewer != v {
			return
		}
		if time.Now().Before(v.chromeUntil) {
			v.hideLater()
			return
		}
		a.dirty()
	})
}

// refreshHDR reads the state of the system's player as it tells of a
// change: the window looks again as it starts, stops or fails, and the
// clock moves as it plays.
func (v *viewer) refreshHDR() {
	hp, ok := v.player.(*hdrPlayer)
	if !ok {
		return
	}
	was := hp.st
	hp.refresh()
	st := hp.st
	if v.slideshow && st.Ended && !was.Ended {
		v.step(1)
		v.a.dirty()
		return
	}
	if st.Ready != was.Ready || st.Playing != was.Playing || st.Ended != was.Ended || st.Error != was.Error || st.Rate != was.Rate {
		v.a.dirty()
	}
	v.clock.Set(v.clock.Peek() + 1)
}

var (
	viewerIcon   = s.Of(s.Padding(6), s.Radius(7), s.NoShrink(true), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.12))), s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.18))))
	viewerIconOn = s.Of(s.Background(s.RGBA(255, 255, 255, 0.16)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.2))))
	dimWhite     = s.RGBA(255, 255, 255, 0.7)
	// viewerGlass is the glass of the viewer's bars: clear, over the
	// photo or the video, and darkened so that white reads on it in
	// either look.
	viewerGlass = glass.Glass{Style: glass.Clear, Tint: s.RGBA(0, 0, 0, 0.4)}
	viewerInset = s.Of(s.Position(s.Absolute), s.Top(56), s.Left(24), s.Right(24), s.Bottom(24))
)

// viewerButton is an icon button of the viewer, light over its dark.
func (a *app) viewerButton[I ui.SVGValue, T ui.StringValue](ic I, tip T, on func() bool) ui.Element {
	b := ui.ButtonBase().Label(tip).Tooltip(tip).Group().Style(viewerIcon)
	if on != nil {
		b.Style(s.When(a.is(on), viewerIconOn))
	}
	return b.Children(func() {
		ui.Icon(ic).Style(s.Width(17), s.Height(17), s.TextColor(dimWhite), s.GroupHover(s.TextColor(white)))
	})
}

// viewerView shows the viewer open, anew for each opening.
func (a *app) viewerView() {
	rebuild(a, func() *viewer { return a.viewer }, func(v *viewer) {
		if v != nil {
			a.viewerOf(v)
		}
	})
}

func (a *app) viewerOf(v *viewer) {
	c := a.c
	v.hideLater()

	// The pictures around the current one, so that stepping shows them at
	// once.
	ui.Effect(func() {
		a.r()
		if a.viewer != v || len(v.list) == 0 {
			return
		}
		for _, d := range []int{1, -1, 2} {
			j := (v.idx + d + len(v.list)) % len(v.list)
			a.pics.prefetch(v.list[j], picLarge)
		}
	})

	// Slideshows go on by themselves; a video's goes on as it ends.
	slides := ui.OnFrame(func(f ui.Frame) bool {
		if a.viewer != v || !v.slideshow {
			v.progress.Set(0)
			return false
		}
		if v.cur().Kind == KindVideo && v.player != nil {
			return true
		}
		interval := time.Duration(a.set().Interval * float64(time.Second))
		v.slideFor += f.Delta
		el := v.slideFor
		if el >= interval {
			v.step(1)
			a.dirty()
			return true
		}
		v.progress.Set(float32(el.Seconds() / interval.Seconds()))
		return true
	})
	ui.Watch(a.is(func() bool { return v.slideshow }), func(on, _ bool) {
		if on {
			slides.Start()
		}
	})

	v.keys()

	ui.Overlay(func() {
		backdrop := ui.Box().Style(absFill, s.Background(s.RGBA(5, 5, 7, 0.985)),
			s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 220 * time.Millisecond}}),
			a.dyn(func() s.Attr { return s.When(v.slideshow && !v.chrome(), s.Cursor(s.CursorNone)) }))
		backdrop.OnPointerMove(func(x, y float32) {
			// The chrome shows as the pointer moves, and hides as it rests.
			if !time.Now().Before(v.chromeUntil) {
				v.wake()
				a.dirty()
				return
			}
			v.wake()
		})
		backdrop.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					a.viewerStage(v)
					a.show(func() bool { return len(v.list) > 1 && (!v.slideshow || v.chrome()) }, func() { a.filmstrip(v) })
				})
				a.show(func() bool { return v.info }, func() {
					rebuild(a, func() int { return v.idx }, func(int) { a.infoPanel(v.cur()) })
				})
			})
			a.viewerBar(v)
			// A slideshow's progress, a hairline along the top.
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Height(2), s.Background(pal.accent.Alpha(0.9)),
				s.Width(func() s.Length { return s.Percent(clamp(v.progress.Get(), 0, 1) * 100) }))
		})
	})
	_ = c
}

// viewerBar is the bar along the top: the name and the item's buttons.
func (a *app) viewerBar(v *viewer) {
	bar := a.c.TitleBar()
	top := ui.Row().DragWindow().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Gap(6), s.Align(s.Center),
		ui.GradientFill(ui.LinearGradient{Angle: 180, From: s.RGBA(0, 0, 0, 0.55), To: s.RGBA(0, 0, 0, 0)}),
		ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}),
		a.dyn(func() s.Attr {
			b := bar.Get()
			return s.Of(s.Right(b2f(v.info, 300, 0)), s.Height(max(b.Height, 52)), s.Padding(0, b.Right+14, 0, b.Left+14),
				s.Opacity(b2f(v.chrome(), 1, 0)))
		}))
	top.PassThrough(a.is(func() bool { return !v.chrome() }))
	cur := func() *Media { a.r(); return v.cur() }
	top.Children(func() {
		ui.Column().Style(s.Gap(1), s.MinWidth(0), s.Shrink(1)).Children(func() {
			ui.Text(func() string { return cur().Name }).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(white), s.SingleLine(true))
			ui.Text(a.str(func() string { return msg.ViewerCounter(v.idx+1, len(v.list)) })).
				Style(s.FontSize(11), s.TextColor(s.RGBA(255, 255, 255, 0.55)), s.FontFeatures("tnum"))
		})
		a.show(func() bool {
			m := v.cur()
			_, nativeHDR := v.player.(*hdrPlayer)
			return (m.Kind == KindVideo && nativeHDR) || a.photoIsHDR(m)
		}, func() {
			gold := s.RGB(255, 214, 102)
			ui.Text(msg.Hdr()).Style(s.FontSize(10), s.FontWeight(700), s.LetterSpacing(0.6), s.TextColor(gold),
				s.Padding(2, 6), s.Radius(5), s.BorderWidth(1), s.BorderColor(gold.Alpha(0.55)), s.NoShrink(true), s.MarginLeft(4))
		})
		ui.Spacer()
		a.show(func() bool { return v.cur().Kind != KindVideo }, func() {
			a.viewerButton(icZoomOut, tip(msg.ZoomOut(), "−"), nil).OnClick(a.do(func() { v.setZoom(v.zoom / 1.4) }))
			a.viewerButton(icZoomIn, tip(msg.ZoomIn(), "+"), nil).OnClick(a.do(func() { v.setZoom(v.zoom * 1.4) }))
		})
		a.viewerButton(func() *ui.SVG {
			if a.is(func() bool { return v.slideshow })() {
				return icPause
			}
			return icPresent
		}, tip(msg.Slideshow(), "S"), func() bool { return v.slideshow }).OnClick(a.do(v.toggleSlideshow))
		fav := func() bool { return a.store.Favorites[v.cur().ID] }
		a.viewerButton(func() *ui.SVG {
			if a.is(fav)() {
				return icHeartOn
			}
			return icHeart
		}, tip(msg.Favorite(), "F"), fav).OnClick(a.do(func() { a.toggleFavorite(v.cur().ID) }))
		a.viewerButton(icBoard, msg.AddToWall(), nil).Menu(func(mn *ui.Menu) { a.addToBoardMenu(mn, []string{v.cur().ID}) })
		a.viewerButton(icReveal, msg.RevealInFinder(), nil).OnClick(func() { a.reveal(v.cur()) })
		a.viewerButton(icInfo, tip(msg.Info(), "I"), func() bool { return v.info }).OnClick(a.do(func() { v.info = !v.info }))
		a.viewerButton(func() *ui.SVG {
			a.r()
			if a.fullScreen() {
				return icShrink
			}
			return icExpand
		}, tip(msg.FullScreen(), "⌃⌘F"), nil).OnClick(a.do(func() { a.win.ToggleFullScreen() }))
		a.viewerButton(icClose, tip(msg.Close(), "Esc"), nil).OnClick(a.do(a.closeViewer))
	})
}

func (v *viewer) toggleSlideshow() {
	v.slideshow = !v.slideshow
	v.slideFor = 0
	v.progress.Set(0)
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
func (a *app) viewerStage(v *viewer) {
	var stage ui.Element
	size := func() ui.Rect {
		if stage.Valid() {
			b := stage.Bounds()
			return ui.Rect{W: b.W, H: b.H}
		}
		return ui.Rect{}
	}
	stage = ui.Box().Ref(&stage).Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip),
		a.dyn(func() s.Attr { return s.When(v.zoom > 1, s.Cursor(s.CursorGrab)) }))
	stage.OnPinch(func(p ui.Pinch) {
		if v.cur().Kind == KindVideo {
			return
		}
		v.zoomAt(p.Scale, p.X, p.Y, size())
		a.dirty()
	})
	stage.OnScroll(actOK(a, func(ev ui.ScrollEvent) bool {
		if v.cur().Kind == KindVideo {
			return false
		}
		sb := size()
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
		if !ev.Momentum && abs(ev.DX) > 30 && abs(ev.DX) > 2*abs(ev.DY) {
			if ev.DX > 0 {
				v.step(1)
			} else {
				v.step(-1)
			}
			return true
		}
		return false
	}))
	stage.OnPointer(func(ev ui.PointerEvent) {
		m := v.cur()
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if ev.Clicks == 2 && m.Kind != KindVideo {
				if v.zoom > 1 {
					v.setZoom(1)
				} else {
					v.zoomAt(2.5, ev.X, ev.Y, size())
				}
				v.drag = nil
				a.dirty()
				return
			}
			v.drag = &ui.Point{X: ev.X, Y: ev.Y}
		case ui.PointerMove:
			if v.drag != nil && v.zoom > 1 {
				v.panX += ev.X - v.drag.X
				v.panY += ev.Y - v.drag.Y
				v.drag = &ui.Point{X: ev.X, Y: ev.Y}
				v.clampPan(size())
				a.dirty()
			}
		case ui.PointerRelease:
			d := v.drag
			v.drag = nil
			// Clicking a video plays and pauses it.
			if d != nil && m.Kind == KindVideo && v.player != nil && ev.Clicks <= 1 && abs(ev.X-d.X) < 4 && abs(ev.Y-d.Y) < 4 {
				togglePlay(v.player)
				v.wake()
				a.dirty()
			}
		case ui.PointerCancel:
			v.drag = nil
		}
	})
	stage.Children(func() {
		// The item, made anew for each, so that stepping slides one out and
		// the next in.
		rebuild(a, func() int { return v.idx }, func(int) { a.viewerItem(v) })

		// The arrows by the sides.
		if len(v.list) > 1 {
			for _, d := range []int{-1, 1} {
				ic, label, side := icLeft, msg.Previous(), s.Left(16)
				if d > 0 {
					ic, label, side = icRight, msg.Next(), s.Right(16)
				}
				ui.ButtonBase().Label(label).Style(s.Position(s.Absolute), side, s.Top(s.Percent(50)), s.Width(44), s.Height(44),
					s.MarginTop(-22), s.Radius(22), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.RGBA(255, 255, 255, 0.10)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.2))),
					ui.Animate(&ui.Transition{Opacity: true, Colors: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}),
					a.dyn(func() s.Attr { return s.Opacity(b2f(v.chrome(), 1, 0)) })).
					OnClick(a.do(func() { v.step(d) })).
					Children(func() { ui.Icon(ic).Style(s.Width(22), s.Height(22), s.TextColor(white)) })
			}
		}
		rebuild(a, func() vplayer {
			if v.cur().Kind != KindVideo || v.player == nil {
				return nil
			}
			return v.player
		}, func(p vplayer) {
			if p != nil {
				a.show(func() bool { return v.chrome() || !p.Playing() }, func() { a.videoControls(v, p) })
			}
		})
		a.show(func() bool { return v.zoom > 1.01 }, func() {
			ui.Text(a.str(func() string { return fmt.Sprintf("%.0f%%", v.zoom*100) })).
				Style(s.FontSize(11), s.FontWeight(600), s.TextColor(white), s.Position(s.Absolute), s.Bottom(14), s.Left(16),
					s.Padding(3, 8), s.Radius(99), s.Background(s.RGBA(0, 0, 0, 0.5)))
		})
	})
}

// viewerItem is the item shown: its picture, video or animation.
func (a *app) viewerItem(v *viewer) {
	m := v.cur()
	dir := v.dir
	// It leaves the way the next step goes, which may be back.
	enter := s.Of(s.Enter(s.X(60*dir), s.Opacity(0)), a.dyn(func() s.Attr { return s.Exit(s.X(-60*v.dir), s.Opacity(0)) }))
	anim := ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut}
	if v.slideshow {
		enter = s.Of(s.Enter(s.Opacity(0), s.Scale(1.02)), s.Exit(s.Opacity(0)))
		anim = ui.Animation{Duration: 900 * time.Millisecond, Ease: ui.EaseInOut}
	}
	item := ui.Box().Style(absFill, s.Padding(56, 24, 24, 24), enter, ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: anim}))
	item.Children(func() {
		switch {
		case m.Kind == KindVideo:
			p := v.player
			if p == nil {
				a.cantPlay(m, func() error { return v.playerErr })
				return
			}
			ui.Image(func() ui.ImageSource {
				a.r()
				if p.Ready() {
					return nil
				}
				if bmp := a.pics.get(m, picLarge); bmp != nil {
					return bmp
				}
				return nil
			}).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			switch p := p.(type) {
			case uiPlayer:
				ui.Video(p.VideoPlayer).Fit(ui.Contain).Style(viewerInset)
			case *hdrPlayer:
				ui.NativeView(p.view).PassThrough(true).Style(viewerInset).Children(pointerCover)
			}
			a.show(func() bool { return !p.Ready() && p.Err() == nil }, func() {
				ui.Box().Style(absFill, s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			})
			a.show(func() bool { return p.Err() != nil }, func() {
				a.cantPlay(m, p.Err)
			})
			// A slideshow goes on as the video ends.
			ui.Watch(func() bool { a.r(); return p.Ended() || p.Err() != nil }, func(end, _ bool) {
				if end && v.slideshow && a.viewer == v && v.cur() == m {
					v.step(1)
					a.dirty()
				}
			})
		case m.Kind == KindAnimated:
			// The pool decodes GIFs; the viewer shows its player.
			rebuild(a, func() *ui.VideoPlayer { return a.play.get(a, m.ID, m) }, func(p *ui.VideoPlayer) {
				if p == nil {
					if bmp := a.pics.get(m, picLarge); bmp != nil {
						ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					}
					return
				}
				ui.Video(p).Fit(ui.Contain).Style(viewerInset)
			})
		default:
			// An HDR photo shows in the system's view, as bright as the
			// screen allows, unless zoomed or pushed in by Ken Burns.
			rebuild(a, func() bool {
				return a.photoIsHDR(m) && v.zoom <= 1.01 && !(v.slideshow && a.set().KenBurns) && a.photoView() != nil
			}, func(hdr bool) {
				if hdr {
					view := a.photoView()
					view.Load(m.Path)
					ui.NativeView(view).PassThrough(true).Style(viewerInset).Children(pointerCover)
					return
				}
				a.viewerPicture(v, m)
			})
		}
	})
}

// pointerCover covers a native view so that the pointer stays the
// window's there, and goes on through it to the stage: AppKit would give
// it to the system's view otherwise.
func pointerCover() {
	ui.Box().Style(absFill).OnHover(func(bool) {}).PassThrough(true)
}

// viewerPicture is a photo, zoomed and panned, or pushed in slowly in a
// slideshow.
func (a *app) viewerPicture(v *viewer, m *Media) {
	rebuild(a, func() int {
		switch {
		case a.pics.get(m, picFull) != nil:
			return 2
		case a.pics.failed(m, picFull):
			return 1
		}
		return 0
	}, func(st int) {
		switch st {
		case 0:
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			return
		case 1:
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(icImage).Style(s.Width(40), s.Height(40), s.TextColor(s.RGBA(255, 255, 255, 0.4)))
				ui.Text(msg.CantShow()).Style(s.TextColor(s.RGBA(255, 255, 255, 0.6)))
			})
			return
		}
		img := ui.Image(func() ui.ImageSource {
			a.r()
			if bmp := a.pics.get(m, picFull); bmp != nil {
				return bmp
			}
			return nil
		}).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr {
			a.r()
			z := v.zoom
			tx, ty := v.panX, v.panY
			if v.slideshow && a.set().KenBurns && m.Kind == KindImage {
				// A slow push in, each picture its own way.
				p := clamp(v.progress.Get(), 0, 1.2)
				z *= 1 + 0.07*p
				dir := float32(len(m.ID)%2*2 - 1)
				tx += dir * 18 * p
				ty += -10 * p
			}
			return s.Of(s.Scale(z), s.X(tx), s.Y(ty))
		}))
		if time.Since(v.opened) < 120*time.Millisecond {
			img.Style(ui.Animate(&ui.Transition{Match: picMatch{m.ID}, Fly: true, Animation: ui.Snappy}))
		}
	})
}

// cantPlay tells that a video does not play, and why.
func (a *app) cantPlay(m *Media, err func() error) {
	ui.Column().Style(absFill, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		ui.Text(msg.CantPlay()).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(white))
		ui.Text(func() string {
			if e := err(); e != nil {
				return e.Error()
			}
			return ""
		}).Style(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.6)), s.MaxWidth(420), s.TextAlign(s.Center))
		ui.Button(msg.OpenWithDefaultApp()).OnClick(func() { a.openExternal(m) })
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
func (a *app) videoControls(v *viewer, p vplayer) {
	pos := func() time.Duration { a.r(); v.clock.Get(); return p.Position() }
	dur := func() time.Duration { a.r(); v.clock.Get(); return p.Duration() }
	ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Bottom(18), s.Left(0), s.Right(0), s.Justify(s.Center),
		s.Enter(s.Opacity(0), s.Y(10)), s.Exit(s.Opacity(0), s.Y(10)),
		ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: 180 * time.Millisecond}})).
		Children(func() {
			ui.Row().Style(s.Width(640), s.MaxWidth(s.Percent(92)), s.Padding(6, 10), s.Gap(8), s.Radius(99), s.Align(s.Center),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: s.RGBA(0, 0, 0, 0.4)})).
				Material(viewerGlass).
				Children(func() {
					a.viewerButton(func() *ui.SVG {
						a.r()
						v.clock.Get()
						if p.Playing() {
							return icPause
						}
						return icPlay
					}, tip(msg.PlayPause(), "Space"), nil).OnClick(a.do(func() { togglePlay(p) }))
					ui.Text(func() string { return clock(pos()) }).
						Style(s.FontSize(11), s.TextColor(dimWhite), s.FontFeatures("tnum"), s.Width(40), s.TextAlign(s.End))
					// The seek bar: press or drag anywhere along it.
					var track ui.Element
					seek := func(x float32) {
						d := p.Duration()
						if w := track.Bounds().W; w > 0 && d > 0 {
							p.Seek(time.Duration(float64(clamp(x/w, 0, 1)) * float64(d)))
							v.clock.Set(v.clock.Peek() + 1)
						}
					}
					track = ui.Box().Ref(&track).Group().Style(s.Grow(1), s.Height(22), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center))
					held := false
					track.OnPointer(func(ev ui.PointerEvent) {
						switch ev.Kind {
						case ui.PointerPress:
							held = ev.Button == 0
							if held {
								seek(ev.X)
							}
						case ui.PointerMove:
							if held {
								seek(ev.X)
							}
						case ui.PointerRelease, ui.PointerCancel:
							held = false
						}
					})
					track.Children(func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(3), s.Background(s.RGBA(255, 255, 255, 0.18)),
							s.GroupHover(s.Height(6)), s.GroupPressed(s.Height(6))).Children(func() {
							ui.Box().Style(s.Height(s.Fill), s.Radius(3), s.Background(pal.accent), s.Width(func() s.Length {
								f := float32(0)
								if d := dur(); d > 0 {
									f = float32(pos().Seconds() / d.Seconds())
								}
								return s.Percent(clamp(f, 0, 1) * 100)
							}))
						})
					})
					ui.Text(func() string { return clock(dur()) }).
						Style(s.FontSize(11), s.TextColor(dimWhite), s.FontFeatures("tnum"), s.Width(40))
					a.viewerButton(func() *ui.SVG {
						a.r()
						if v.muted || v.volume.Get() == 0 {
							return icMuted
						}
						return icVolume
					}, tip(msg.Mute(), "M"), nil).OnClick(a.do(func() {
						v.muted = !v.muted
						p.setMuted(v.muted)
					}))
					ui.Slider(v.volume, 0, 1).Label(msg.Volume()).Style(s.Width(70)).OnChange(a.do(func() {
						v.muted = false
						p.setVolume(v.volume.Peek())
						p.setMuted(false)
					}))
					rate := func() string { a.r(); v.clock.Get(); return fmt.Sprintf("%gx", p.Rate()) }
					ui.ButtonBase().Label(msg.Speed()).Tooltip(msg.Speed()).
						Style(s.Padding(4, 6), s.Radius(6), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.12)))).
						Menu(func(mn *ui.Menu) {
							for _, r := range []float64{0.25, 0.5, 1, 1.25, 1.5, 2} {
								mn.Item(fmt.Sprintf("%gx", r)).Checked(p.Rate() == r).OnClick(a.do(func() { p.setRate(r) }))
							}
						}).
						Children(func() {
							ui.Text(rate).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(dimWhite), s.FontFeatures("tnum"))
						})
					a.viewerButton(icRepeat, tip(msg.Loop(), "L"), func() bool { return v.loop }).OnClick(a.do(func() {
						v.loop = !v.loop
						p.setLoop(v.loop)
					}))
				})
		})
}

// filmstrip is a strip of the items around the current one, to jump to.
func (a *app) filmstrip(v *viewer) {
	const h = 54
	ui.ScrollView().TrackScroll(v.film).Scrollbars(false).
		Style(s.Overflow(s.ScrollX), s.Height(h+20), s.NoShrink(true), s.Padding(6, 16, 14, 16)).
		Children(func() {
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MarginX(s.AutoMargin)).Children(func() {
				list(a, func() []int {
					from := max(0, v.idx-40)
					to := min(len(v.list), v.idx+41)
					ids := make([]int, 0, to-from)
					for i := from; i < to; i++ {
						ids = append(ids, i)
					}
					return ids
				}, func(i int) { a.filmTile(v, i) })
			})
		})
}

// filmTile is an item of the strip.
func (a *app) filmTile(v *viewer, i int) {
	const h = 54
	m := v.list[i]
	w := clamp(h*m.Aspect(), h*0.6, h*1.8)
	on := a.is(func() bool { return v.idx == i })
	var t ui.Element
	t = ui.ButtonBase().Ref(&t).Label(m.Name).Style(s.Width(w), s.Height(h), s.Radius(5), s.Overflow(s.Clip),
		s.Background(placeholderColor(m.ID)), s.Opacity(0.5), s.Hover(s.Opacity(0.95)),
		s.When(on, s.BorderWidth(2), s.BorderColor(white), s.Opacity(1), s.Hover(s.Opacity(1))),
		ui.Animate(&ui.Transition{Opacity: true, Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}})).
		OnClick(a.do(func() { v.go_(i) }))
	t.Children(func() {
		ui.Image(func() ui.ImageSource {
			a.r()
			if bmp := a.pics.get(m, picSmall); bmp != nil {
				return bmp
			}
			return nil
		}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		if m.Kind == KindVideo {
			ui.Icon(icPlay).Style(s.Width(10), s.Height(10), s.TextColor(white), s.Position(s.Absolute), s.Bottom(4), s.Left(4))
		}
	})
	// The strip follows the item shown.
	ui.Watch(on, func(now, _ bool) {
		if now {
			a.c.Post(func() {
				if t.Valid() {
					t.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
				}
			})
		}
	})
}

// infoPanel tells about the item.
func (a *app) infoPanel(m *Media) {
	dim := s.RGBA(255, 255, 255, 0.5)
	ui.ScrollView().Style(s.Width(300), s.NoShrink(true), s.Background(s.RGBA(255, 255, 255, 0.04)),
		s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.RGBA(255, 255, 255, 0.07)), s.Padding(64, 20, 20, 20), s.Gap(16),
		s.Enter(s.X(40), s.Opacity(0)), s.Exit(s.X(40), s.Opacity(0)),
		ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}})).
		Children(func() {
			ui.Text(m.Name).Style(s.FontSize(16), s.FontWeight(650), s.TextColor(white), s.Wrap(true))
			row := func(label, value string) {
				if value == "" {
					return
				}
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(strings.ToUpper(label)).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(dim), s.LetterSpacing(0.4))
					ui.Text(value).Selectable().Style(s.FontSize(13), s.TextColor(white))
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
				row(msg.InfoOnWalls(), strings.Join(walls, ", "))
			}
			ui.Row().Style(s.Gap(8), s.Wrap(true), s.MarginTop(6)).Children(func() {
				ui.Button(msg.Reveal()).OnClick(func() { a.reveal(m) })
				ui.Button(msg.OpenWith()).OnClick(func() { a.openExternal(m) })
				ui.Button(msg.CopyPath()).OnClick(func() {
					mygo.Clipboard.WriteText(m.Path)
					a.toast(msg.CopiedPath())
				})
			})
		})
}

// keys of the viewer, while it shows.
func (v *viewer) keys() {
	a := v.a
	key := func(mods ui.Modifiers, k ui.Key, fn func()) {
		ui.Shortcut(mods, k, func() {
			if a.viewer != v {
				return
			}
			fn()
			a.dirty()
		})
	}
	key(0, ui.KeyEscape, func() {
		if v.zoom > 1 {
			v.setZoom(1)
		} else if a.fullScreen() && v.slideshow {
			a.win.SetFullScreen(false)
			v.slideshow = false
		} else {
			a.closeViewer()
		}
	})
	for _, k := range []ui.Key{ui.KeyRight, ui.KeyPageDown} {
		key(0, k, func() { v.step(1) })
	}
	for _, k := range []ui.Key{ui.KeyLeft, ui.KeyPageUp} {
		key(0, k, func() { v.step(-1) })
	}
	key(0, ui.KeyHome, func() { v.go_(0) })
	key(0, ui.KeyEnd, func() { v.go_(len(v.list) - 1) })
	key(0, ui.KeySpace, func() {
		if v.cur().Kind == KindVideo && v.player != nil {
			togglePlay(v.player)
			v.wake()
		} else {
			v.toggleSlideshow()
		}
	})
	key(0, ui.KeyS, v.toggleSlideshow)
	key(0, ui.KeyI, func() { v.info = !v.info })
	key(0, ui.KeyF, func() { a.toggleFavorite(v.cur().ID) })
	key(0, ui.KeyM, func() {
		v.muted = !v.muted
		if v.player != nil {
			v.player.setMuted(v.muted)
		}
		v.wake()
	})
	key(0, ui.KeyL, func() {
		v.loop = !v.loop
		if v.player != nil {
			v.player.setLoop(v.loop)
		}
	})
	for _, mods := range []ui.Modifiers{0, ui.Cmd} {
		key(mods, ui.KeyEqual, func() { v.setZoom(v.zoom * 1.4) })
		key(mods, ui.KeyMinus, func() { v.setZoom(v.zoom / 1.4) })
		key(mods, ui.Key0, func() { v.setZoom(1) })
	}
	key(ui.Shift, ui.KeyRight, func() {
		if v.player != nil {
			v.player.Seek(v.player.Position() + 5*time.Second)
			v.clock.Set(v.clock.Peek() + 1)
			v.wake()
		}
	})
	key(ui.Shift, ui.KeyLeft, func() {
		if v.player != nil {
			v.player.Seek(max(0, v.player.Position()-5*time.Second))
			v.clock.Set(v.clock.Peek() + 1)
			v.wake()
		}
	})
	volume := func(d float64) {
		v.volume.Set(clamp(v.volume.Peek()+d, 0, 1))
		v.player.setVolume(v.volume.Peek())
		v.wake()
	}
	key(0, ui.KeyUp, func() {
		if v.player != nil {
			volume(0.1)
		} else {
			v.step(-1)
		}
	})
	key(0, ui.KeyDown, func() {
		if v.player != nil {
			volume(-0.1)
		} else {
			v.step(1)
		}
	})
}
