package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	toolMu    sync.Mutex
	toolCache = map[string]string{}
)

// Picture sizes: thumbnails for tiles, larger ones for big tiles, and the
// picture the viewer shows.
type picSize uint8

const (
	picSmall picSize = iota
	picLarge
	picFull
)

var picSides = [...]int{480, 1024, 4096}

// thumbVersion names the thumbnails made as now: bump it when they are
// made differently, and those of before are made anew and deleted.
const thumbVersion = 2

// sizeFor picks the picture for a tile of side DIPs, on a screen of two
// pixels a DIP.
func sizeFor(side float32) picSize {
	if side*2 <= 560 {
		return picSmall
	}
	return picLarge
}

type picKey struct {
	id   string
	size picSize
}

type picState uint8

const (
	picPending picState = iota
	picReady
	picFailed
)

// picEntry is a picture in memory, or on its way. Its fields belong to the
// main thread but for wanted, which workers read.
type picEntry struct {
	key      picKey
	media    *Media
	state    picState
	bmp      *ui.Bitmap
	lastUse  int64 // the frame it was last asked for
	uses     int
	released bool
	// wanted is when the view last asked for it, in Unix nanoseconds:
	// workers skip what scrolled away before they came to it.
	wanted atomic.Int64
}

// Pictures makes and caches the pictures of the library: thumbnails on
// disk, in the cache directory, and bitmaps in memory, as many as the
// view uses lately. Its methods but start run on the main thread.
type Pictures struct {
	dir     string
	entries map[picKey]*picEntry
	frame   int64
	asked   bool // a binding asked for a picture since the frame began

	mu    sync.Mutex
	cond  *sync.Cond
	stack []*picEntry // newest last: what the view asked for last comes first

	results chan picResult
	post    func(func()) // runs on the main thread, and shows what changed
	// colored counts the colors found since the index was saved.
	colored int
}

type picResult struct {
	e     *picEntry
	bmp   *ui.Bitmap
	err   error
	color uint32
}

func newPictures(cacheDir string) *Pictures {
	p := &Pictures{
		dir:     filepath.Join(cacheDir, "thumbs"),
		entries: map[picKey]*picEntry{},
		results: make(chan picResult, 256),
	}
	p.cond = sync.NewCond(&p.mu)
	_ = os.MkdirAll(p.dir, 0o755)
	go p.dropOldThumbs()
	return p
}

// dropOldThumbs deletes the thumbnails of an older thumbVersion.
func (p *Pictures) dropOldThumbs() {
	old, _ := filepath.Glob(filepath.Join(p.dir, "*.thumb"))
	keep := fmt.Sprintf("_v%d.thumb", thumbVersion)
	for _, f := range old {
		if !strings.HasSuffix(f, keep) {
			os.Remove(f)
		}
	}
}

// start runs the workers, which hand pictures to the main thread through
// post.
func (p *Pictures) start(post func(func())) {
	p.post = post
	n := clamp(runtime.NumCPU()-2, 2, 6)
	for range n {
		go p.work()
	}
	go p.deliver()
}

// tick marks a new frame of the view as the state changes, for the cache
// to know what it uses. A frame no binding asked in yet goes on, so that
// changes coming at once count as one.
func (p *Pictures) tick() {
	if !p.asked {
		return
	}
	p.asked = false
	p.frame++
	p.evict()
}

// get returns the picture of m at size, or the best one in memory while
// it comes, or nil.
func (p *Pictures) get(m *Media, size picSize) *ui.Bitmap {
	if m == nil {
		return nil
	}
	if m.Kind == KindVideo && size == picFull {
		size = picLarge // a video's poster
	}
	k := picKey{m.ID, size}
	e := p.entries[k]
	now := time.Now().UnixNano()
	if e == nil {
		e = &picEntry{key: k, media: m}
		p.entries[k] = e
		e.wanted.Store(now)
		p.push(e)
	} else {
		e.wanted.Store(now)
	}
	p.asked = true
	if e.lastUse != p.frame {
		e.lastUse = p.frame
		e.uses++
	}
	if e.state == picReady {
		// Once shown, the picture draws from the GPU: its pixels need not
		// stay in memory too.
		if e.uses > 2 && !e.released {
			e.bmp.ReleasePixels()
			e.released = true
		}
		return e.bmp
	}
	// Meanwhile a picture of another size, if there is one.
	for s := picFull; ; s-- {
		if s != size {
			if o := p.entries[picKey{m.ID, s}]; o != nil && o.state == picReady {
				o.lastUse = p.frame
				return o.bmp
			}
		}
		if s == 0 {
			break
		}
	}
	return nil
}

// failed tells whether the picture of m could not be made.
func (p *Pictures) failed(m *Media, size picSize) bool {
	if m.Kind == KindVideo && size == picFull {
		size = picLarge
	}
	e := p.entries[picKey{m.ID, size}]
	return e != nil && e.state == picFailed
}

// prefetch asks for pictures before they show, as the viewer's next ones.
func (p *Pictures) prefetch(m *Media, size picSize) { p.get(m, size) }

// forget drops what is known of m, as a file that changed.
func (p *Pictures) forget(id string) {
	for s := picSmall; s <= picFull; s++ {
		delete(p.entries, picKey{id, s})
	}
}

func (p *Pictures) push(e *picEntry) {
	p.mu.Lock()
	p.stack = append(p.stack, e)
	p.mu.Unlock()
	p.cond.Signal()
}

// pop takes the job the view asked for last that it still wants.
func (p *Pictures) pop() *picEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		for len(p.stack) > 0 {
			e := p.stack[len(p.stack)-1]
			p.stack = p.stack[:len(p.stack)-1]
			// Out of sight for a while: leave it for when it shows again.
			if time.Since(time.Unix(0, e.wanted.Load())) > 1500*time.Millisecond {
				p.results <- picResult{e: e, err: errStale}
				continue
			}
			return e
		}
		p.cond.Wait()
	}
}

var errStale = errors.New("stale")

func (p *Pictures) work() {
	for {
		e := p.pop()
		bmp, data, err := p.make(e.media, e.key.size)
		var col uint32
		if err == nil && data != nil && e.key.size != picFull {
			col = averageColor(data)
		}
		p.results <- picResult{e: e, bmp: bmp, err: err, color: col}
	}
}

// deliver hands finished pictures to the view, a batch a frame.
func (p *Pictures) deliver() {
	for r := range p.results {
		batch := []picResult{r}
		timeout := time.After(16 * time.Millisecond)
	collect:
		for {
			select {
			case r := <-p.results:
				batch = append(batch, r)
			case <-timeout:
				break collect
			}
		}
		p.post(func() {
			for _, r := range batch {
				if p.entries[r.e.key] != r.e {
					continue
				}
				switch {
				case errors.Is(r.err, errStale):
					delete(p.entries, r.e.key) // asked again once it shows
				case r.err != nil:
					r.e.state = picFailed
				default:
					r.e.bmp, r.e.state = r.bmp, picReady
					if r.color != 0 && r.e.media.Color == 0 {
						r.e.media.Color = r.color
						p.colored++
					}
				}
			}
		})
	}
}

// evict lets go of pictures not used lately, beyond what the cache keeps.
func (p *Pictures) evict() {
	if p.frame%30 != 0 {
		return
	}
	limits := [...]int{700, 160, 6}
	var counts [3]int
	for _, e := range p.entries {
		counts[e.key.size]++
	}
	for s := range counts {
		over := counts[s] - limits[s]
		if over <= 0 {
			continue
		}
		var old []*picEntry
		for _, e := range p.entries {
			if int(e.key.size) == s && e.state != picPending && e.lastUse < p.frame-2 {
				old = append(old, e)
			}
		}
		sortBy(old, func(a, b *picEntry) bool { return a.lastUse < b.lastUse })
		for i := 0; i < over && i < len(old); i++ {
			delete(p.entries, old[i].key)
		}
	}
}

// make makes the picture of m at size, from the disk cache when it can.
func (p *Pictures) make(m *Media, size picSize) (*ui.Bitmap, []byte, error) {
	if m.Kind == KindVideo {
		data, err := p.poster(m)
		if err != nil {
			return nil, nil, err
		}
		b, err := ui.DecodeBitmap(data)
		return b, data, err
	}
	src := m.Path
	if needsConversion(m.Path) {
		conv, err := p.convert(m)
		if err != nil {
			return nil, nil, err
		}
		src = conv
	}
	if size == picFull {
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, nil, err
		}
		b, err := ui.DecodeBitmapScaled(data, picSides[picFull])
		return b, nil, err
	}
	cached := filepath.Join(p.dir, fmt.Sprintf("%s_%x_%d_v%d.thumb", m.ID, m.ModTime.Unix(), picSides[size], thumbVersion))
	if data, err := os.ReadFile(cached); err == nil {
		if b, err := ui.DecodeBitmap(data); err == nil {
			return b, data, nil
		}
	}
	data, err := makeThumb(src, picSides[size])
	if err != nil {
		return nil, nil, err
	}
	_ = os.WriteFile(cached, data, 0o644)
	b, err := ui.DecodeBitmap(data)
	return b, data, err
}

// averageColor returns the average color of a small picture, as
// 0xRRGGBB+1, weighing saturated pixels more, so that a red flower on a
// gray wall reads red.
func averageColor(data []byte) uint32 {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	b := img.Bounds()
	step := max(1, max(b.Dx(), b.Dy())/64)
	var rs, gs, bs, ws float64
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bb, _ := img.At(x, y).RGBA()
			fr, fg, fb := float64(r>>8), float64(g>>8), float64(bb>>8)
			sat := (max(fr, fg, fb) - min(fr, fg, fb)) / 255
			w := 0.2 + sat*sat*3
			rs += fr * w
			gs += fg * w
			bs += fb * w
			ws += w
		}
	}
	if ws == 0 {
		return 0
	}
	return (uint32(rs/ws)<<16 | uint32(gs/ws)<<8 | uint32(bs/ws)) + 1
}

// needsConversion tells the formats Go does not decode, which the system
// converts to JPEG first.
func needsConversion(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".heic", ".heif", ".tif", ".tiff", ".avif":
		return true
	}
	return false
}

// convert turns a HEIC, TIFF or AVIF into a JPEG in the cache, with sips on
// macOS or ffmpeg elsewhere.
func (p *Pictures) convert(m *Media) (string, error) {
	out := filepath.Join(p.dir, fmt.Sprintf("%s_%x_conv.jpg", m.ID, m.ModTime.Unix()))
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}
	var err error
	if runtime.GOOS == "darwin" {
		err = exec.Command("/usr/bin/sips", "-s", "format", "jpeg", "-s", "formatOptions", "90", "-Z", "4096", m.Path, "--out", out).Run()
	} else if ff := findTool("ffmpeg"); ff != "" {
		err = exec.Command(ff, "-loglevel", "error", "-y", "-i", m.Path, "-frames:v", "1", "-q:v", "3", out).Run()
	} else {
		err = errors.New("no converter for " + filepath.Ext(m.Path))
	}
	if err != nil {
		return "", err
	}
	return out, nil
}

// sdrPath is where the tone mapped copy of an HDR video goes.
func (p *Pictures) sdrPath(m *Media) string {
	return filepath.Join(p.dir, fmt.Sprintf("%s_%x_sdr.mp4", m.ID, m.ModTime.Unix()))
}

// toneSem lets one tone mapping run at a time: the system's encoder does
// one quickly, and several at once only slow the wall.
var toneSem = make(chan struct{}, 1)

// toneMap writes the standard range copy of HDR video m, and calls done.
func (p *Pictures) toneMap(m *Media, done func(error)) {
	toneSem <- struct{}{}
	defer func() { <-toneSem }()
	out := p.sdrPath(m)
	if _, err := os.Stat(out); err == nil {
		done(nil)
		return
	}
	tmp := out + ".part.mp4"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	err := avTools.ToneMap(ctx, m.Path, tmp, 1280)
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		os.Remove(tmp)
	}
	done(err)
}

// posterMu keeps two workers from making the same poster.
var posterMu sync.Map

// poster returns a JPEG or PNG of a frame of video m: with the system,
// which tone maps HDR, else ffmpeg, else Quick Look on macOS.
func (p *Pictures) poster(m *Media) ([]byte, error) {
	out := filepath.Join(p.dir, fmt.Sprintf("%s_%x_frame.jpg", m.ID, m.ModTime.Unix()))
	mu, _ := posterMu.LoadOrStore(m.ID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	if data, err := os.ReadFile(out); err == nil && len(data) > 0 {
		return data, nil
	}
	var at time.Duration
	if m.Duration > 3*time.Second {
		at = min(m.Duration/4, 8*time.Second)
	}
	if t := avTools; t != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		data, err := t.Poster(ctx, m.Path, at, 1024)
		cancel()
		if err == nil && len(data) > 0 {
			_ = os.WriteFile(out, data, 0o644)
			return data, nil
		}
	}
	if ff := findTool("ffmpeg"); ff != "" {
		at := fmt.Sprintf("%.2f", at.Seconds())
		cmd := exec.Command(ff, "-loglevel", "error", "-y", "-ss", at, "-i", m.Path,
			"-frames:v", "1", "-vf", "scale='min(1024,iw)':-2", "-q:v", "4", out)
		if err := cmd.Run(); err == nil {
			if data, err := os.ReadFile(out); err == nil && len(data) > 0 {
				return data, nil
			}
		}
	}
	if runtime.GOOS == "darwin" {
		tmp, err := os.MkdirTemp("", "muro-ql")
		if err == nil {
			defer os.RemoveAll(tmp)
			if exec.Command("/usr/bin/qlmanage", "-t", "-s", "1024", "-o", tmp, m.Path).Run() == nil {
				pngPath := filepath.Join(tmp, filepath.Base(m.Path)+".png")
				if data, err := os.ReadFile(pngPath); err == nil {
					_ = os.WriteFile(out, data, 0o644)
					return data, nil
				}
			}
		}
	}
	return nil, errors.New("no poster for " + m.Name)
}

// makeThumb decodes a picture and returns it at most side pixels long, as
// a JPEG, or a PNG where it is see-through.
func makeThumb(path string, side int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	small := downscale(img, side)
	small = orient(small, exifOrientation(data))
	var buf bytes.Buffer
	if opaque(img) {
		err = jpeg.Encode(&buf, small, &jpeg.Options{Quality: 84})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, small)
	}
	return buf.Bytes(), err
}

func opaque(img image.Image) bool {
	switch img.(type) {
	case *image.YCbCr, *image.Gray, *image.CMYK:
		return true
	}
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	return false
}

// downscale shrinks img to fit side pixels, averaging the pixels each new
// one covers, so that fine detail does not shimmer.
func downscale(img image.Image, side int) *image.RGBA {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := sw, sh
	if sw > side || sh > side {
		if sw >= sh {
			dw, dh = side, max(1, sh*side/sw)
		} else {
			dw, dh = max(1, sw*side/sh), side
		}
	}
	if yc, ok := img.(*image.YCbCr); ok && (dw < sw || dh < sh) {
		// Shrink the planes before converting: a fraction of the work.
		small := &image.YCbCr{
			Y:              boxPlane(yc.Y[yc.YOffset(b.Min.X, b.Min.Y):], sw, sh, yc.YStride, dw, dh),
			Cb:             boxPlane(yc.Cb[yc.COffset(b.Min.X, b.Min.Y):], chromaW(yc, sw), chromaH(yc, sh), yc.CStride, dw, dh),
			Cr:             boxPlane(yc.Cr[yc.COffset(b.Min.X, b.Min.Y):], chromaW(yc, sw), chromaH(yc, sh), yc.CStride, dw, dh),
			YStride:        dw,
			CStride:        dw,
			SubsampleRatio: image.YCbCrSubsampleRatio444,
			Rect:           image.Rect(0, 0, dw, dh),
		}
		dst := image.NewRGBA(small.Rect)
		draw.Draw(dst, dst.Rect, small, image.Point{}, draw.Src)
		return dst
	}
	full, ok := img.(*image.RGBA)
	if !ok || b.Min != (image.Point{}) {
		full = image.NewRGBA(image.Rect(0, 0, sw, sh))
		draw.Draw(full, full.Rect, img, b.Min, draw.Src)
	}
	if dw == sw && dh == sh {
		return full
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for c := 0; c < 4; c++ {
		boxChannel(full.Pix, sw, sh, full.Stride, c, dst.Pix, dw, dh, dst.Stride)
	}
	return dst
}

func chromaW(yc *image.YCbCr, w int) int {
	switch yc.SubsampleRatio {
	case image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio411:
		return (w + 1) / 2
	case image.YCbCrSubsampleRatio410:
		return (w + 3) / 4
	}
	return w
}

func chromaH(yc *image.YCbCr, h int) int {
	switch yc.SubsampleRatio {
	case image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio410:
		return (h + 1) / 2
	}
	return h
}

// boxPlane scales a plane of bytes to dw×dh, each byte the average of
// those it covers (spans): a chroma plane, half as large as the picture,
// may be stretched.
func boxPlane(src []uint8, sw, sh, stride, dw, dh int) []uint8 {
	dst := make([]uint8, dw*dh)
	xs, ys := spans(sw, dw), spans(sh, dh)
	for dy, yr := range ys {
		out := dst[dy*dw:]
		for dx, xr := range xs {
			var sum, n uint32
			for y := yr[0]; y < yr[1]; y++ {
				row := src[y*stride:]
				for x := xr[0]; x < xr[1] && x < len(row); x++ {
					sum += uint32(row[x])
					n++
				}
			}
			if n > 0 {
				out[dx] = uint8(sum / n)
			}
		}
	}
	return dst
}

// boxChannel scales channel c of an RGBA picture into dst, as boxPlane
// does.
func boxChannel(src []uint8, sw, sh, stride, c int, dst []uint8, dw, dh, dstride int) {
	xs, ys := spans(sw, dw), spans(sh, dh)
	for dy, yr := range ys {
		out := dst[dy*dstride:]
		for dx, xr := range xs {
			var sum, n uint32
			for y := yr[0]; y < yr[1]; y++ {
				row := src[y*stride:]
				for x := xr[0]; x < xr[1]; x++ {
					sum += uint32(row[x*4+c])
					n++
				}
			}
			if n > 0 {
				out[dx*4+c] = uint8(sum / n)
			}
		}
	}
}

// spans are, for each of d new pixels along a side of s old ones, the
// first old pixel it covers and the one past its last: all those under it
// where it shrinks, the one it falls on where it stretches.
func spans(s, d int) [][2]int {
	out := make([][2]int, d)
	for i := range d {
		a := min(i*s/d, s-1)
		b := min(max((i+1)*s/d, a+1), s)
		out[i] = [2]int{a, b}
	}
	return out
}

// orient turns a picture upright as its EXIF orientation o says.
func orient(img *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var nx, ny int
			switch o {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			si := y*img.Stride + x*4
			di := ny*dst.Stride + nx*4
			copy(dst.Pix[di:di+4], img.Pix[si:si+4])
		}
	}
	return dst
}

// placeholderColor is a muted color for a tile whose picture is on its
// way, the same for a file each time.
// It follows the look the window shows, in one of 24 hues: the colors that
// follow it are few.
func placeholderColor(id string) s.Color {
	var h uint32
	for i := 0; i < len(id); i++ {
		h = h*31 + uint32(id[i])
	}
	k := h % placeholderHues
	if c := placeholderColors[k]; c != (s.Color{}) {
		return c
	}
	hue := float64(k) / placeholderHues
	lr, lg, lb := hsl(hue, 0.18, 0.88)
	dr, dg, db := hsl(hue, 0.18, 0.20)
	c := s.LightDark(s.RGB(lr, lg, lb), s.RGB(dr, dg, db))
	placeholderColors[k] = c
	return c
}

const placeholderHues = 24

var placeholderColors [placeholderHues]s.Color

func hsl(h, s, l float64) (uint8, uint8, uint8) {
	f := func(n float64) uint8 {
		k := n + h*12
		for k >= 12 {
			k -= 12
		}
		a := s * min(l, 1-l)
		v := l - a*max(-1, min(k-3, 9-k, 1))
		return uint8(v * 255)
	}
	return f(0), f(8), f(4)
}

var _ color.Color = color.RGBA{}
