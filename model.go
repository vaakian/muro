package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	msg "github.com/vaakian/muro/locales"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Kind is what a media file is.
type Kind uint8

const (
	KindImage Kind = iota
	KindVideo
	// KindAnimated is an animated GIF: a picture that moves, without
	// sound, decoded in Go.
	KindAnimated
)

func (k Kind) moves() bool { return k == KindVideo || k == KindAnimated }

// Media is one file of the library.
type Media struct {
	ID       string        `json:"id"`
	Path     string        `json:"path"`
	Name     string        `json:"name"`
	Kind     Kind          `json:"kind"`
	Size     int64         `json:"size"`
	ModTime  time.Time     `json:"mtime"`
	W        int           `json:"w,omitempty"`
	H        int           `json:"h,omitempty"`
	Duration time.Duration `json:"dur,omitempty"`
	// Root is the folder of the library the file was found in.
	Root string `json:"root"`
	// Color is the picture's average color, 0xRRGGBB+1 (0 while unknown),
	// for arranging by color.
	Color uint32 `json:"color,omitempty"`
	// HDR says a video's frames have a high dynamic range.
	HDR bool `json:"hdr,omitempty"`
	// Probed is the version of probing that found the above.
	Probed int `json:"probed,omitempty"`
}

// probeVersion is bumped when probing finds more, for files to be probed
// again: 2 found HDR.
const probeVersion = 2

// hue returns the hue of the media's average color, from 0 to 1, with
// grays after the colors, darkest first.
func (m *Media) hue() float64 {
	if m.Color == 0 {
		return 2
	}
	c := m.Color - 1
	r, g, b := float64(c>>16&255)/255, float64(c>>8&255)/255, float64(c&255)/255
	mx, mn := max(r, g, b), min(r, g, b)
	d := mx - mn
	if d < 0.08 {
		return 1 + mx/2 // gray
	}
	var h float64
	switch mx {
	case r:
		h = (g - b) / d
		if h < 0 {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6
}

// Aspect is the width over the height, 1 when unknown.
func (m *Media) Aspect() float32 {
	if m.W <= 0 || m.H <= 0 {
		if m.Kind == KindVideo {
			return 16.0 / 9
		}
		return 1
	}
	a := float32(m.W) / float32(m.H)
	return clamp(a, 0.2, 5)
}

// mediaID names a file by its path.
func mediaID(path string) string {
	h := sha1.Sum([]byte(path))
	return hex.EncodeToString(h[:8])
}

// Layout is how a wall arranges its media.
type Layout int

const (
	LayoutMasonry Layout = iota
	LayoutJustified
	LayoutGrid
	LayoutMosaic
	LayoutLive
	LayoutCanvas
)

var layoutNames = []string{"Masonry", "Justified", "Grid", "Mosaic", "Live", "Canvas"}

func (l Layout) String() string { return layoutNames[l] }

// Frame is how an item on a wall is framed.
type Frame uint8

const (
	FramePlain Frame = iota
	FrameRounded
	FramePolaroid
	FrameCircle
	FrameFloat
)

// frames are the frames, in their order in menus.
var frames = []Frame{FramePlain, FrameRounded, FramePolaroid, FrameCircle, FrameFloat}

// name is the frame's name in the language the app shows.
func (f Frame) name() string {
	switch f {
	case FrameRounded:
		return msg.FrameRounded()
	case FramePolaroid:
		return msg.FramePolaroid()
	case FrameCircle:
		return msg.FrameCircle()
	case FrameFloat:
		return msg.FrameFloating()
	}
	return msg.FramePlain()
}

// Placement is where a board's item sits on its canvas, in canvas units:
// its box before it turns, about its center, by Rot degrees clockwise.
type Placement struct {
	// UID tells apart the items of a board, the same media perhaps twice.
	UID     string  `json:"uid"`
	MediaID string  `json:"id"`
	X       float32 `json:"x"`
	Y       float32 `json:"y"`
	W       float32 `json:"w"`
	Z       int     `json:"z"`
	// Rot tilts the item by as many degrees, as a print pinned to a wall.
	Rot    float32 `json:"rot,omitempty"`
	Flip   bool    `json:"flip,omitempty"`
	Frame  Frame   `json:"frame,omitempty"`
	Locked bool    `json:"locked,omitempty"`
	// Play is whether a video or GIF plays: PlayDefault as the settings
	// say, else as the user chose for this item.
	Play Playback `json:"play,omitempty"`
}

// Playback is whether an item that moves plays.
type Playback int8

const (
	PlayDefault Playback = iota
	PlayOn
	PlayOff
)

// shape is the item's proportions in its frame: its height is
// W/aspect + W*extra.
func (p *Placement) shape(m *Media) (aspect, extra float32) {
	a := float32(1)
	if m != nil {
		a = m.Aspect()
	}
	switch p.Frame {
	case FrameCircle:
		return 1, 0
	case FramePolaroid:
		return a / (1 - 2*polaroidPad), polaroidPad + polaroidBottom
	}
	return a, 0
}

const polaroidPad, polaroidBottom = 0.05, 0.17

// height is the item's height on the canvas.
func (p *Placement) height(m *Media) float32 {
	a, e := p.shape(m)
	return p.W/a + p.W*e
}

func (p *Placement) box(m *Media) box {
	a, e := p.shape(m)
	return box{X: p.X, Y: p.Y, W: p.W, H: p.W/a + p.W*e, Rot: p.Rot, aspect: a, extra: e}
}

func newUID() string { return fmt.Sprintf("%x", time.Now().UnixNano()^int64(uidSeq.Add(1))<<40) }

// Board is a wall the user composes: media from anywhere, in an order of
// its own, with a free canvas.
type Board struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Items   []Placement `json:"items"`
	Layout  Layout      `json:"layout"`
	Created time.Time   `json:"created"`
	// Placed is false until the canvas arranged its items once.
	Placed bool `json:"placed"`
}

func (b *Board) item(uid string) *Placement {
	for i := range b.Items {
		if b.Items[i].UID == uid {
			return &b.Items[i]
		}
	}
	return nil
}

func (b *Board) has(id string) bool {
	for _, it := range b.Items {
		if it.MediaID == id {
			return true
		}
	}
	return false
}

func (b *Board) index(id string) int {
	for i, it := range b.Items {
		if it.MediaID == id {
			return i
		}
	}
	return -1
}

func (b *Board) maxZ() int {
	z := 0
	for _, it := range b.Items {
		z = max(z, it.Z)
	}
	return z
}

// Settings are the user's choices that last.
type Settings struct {
	Layout     Layout  `json:"layout"`
	Density    float64 `json:"density"` // the target size of a tile, in DIPs
	Gap        float64 `json:"gap"`
	Radius     float64 `json:"radius"`
	Captions   bool    `json:"captions"`
	HoverPlay  bool    `json:"hoverPlay"`
	AutoPlay   bool    `json:"autoPlay"` // every video in view plays
	Interval   float64 `json:"interval"` // slideshow seconds
	Sort       Sort    `json:"sort"`
	Light      bool    `json:"light,omitempty"` // before Appearance
	Sidebar    bool    `json:"sidebar"`
	KenBurns   bool    `json:"kenBurns"`
	LivePage   int     `json:"livePage"`
	LiveTarget int     `json:"liveTarget"` // tiles per screen of the live wall
	LastBoard  string  `json:"lastBoard"`
	Drawer     bool    `json:"drawer"`
	Order      Order   `json:"order"`
	Snap       bool    `json:"snap"`
	DrawerW    float64 `json:"drawerW"`
	// Names is when the items of a wall show their names.
	Names NameMode `json:"names"`
	// Appearance is light, dark or the system's.
	Appearance Appearance `json:"appearance"`
	// Frame is the frame of the items put on a wall.
	Frame Frame `json:"frame"`
	// Grid shows the dot grid behind a wall.
	Grid bool `json:"grid"`
	// WallVideos plays the videos and GIFs of walls, but those paused.
	WallVideos bool `json:"wallVideos"`
}

// Appearance is the look of the app: the system's, light or dark.
type Appearance int

const (
	AppearanceSystem Appearance = iota
	AppearanceLight
	AppearanceDark
)

var appearances = []Appearance{AppearanceSystem, AppearanceLight, AppearanceDark}

func (ap Appearance) name() string {
	switch ap {
	case AppearanceLight:
		return msg.AppearanceLight()
	case AppearanceDark:
		return msg.AppearanceDark()
	}
	return msg.AppearanceSystem()
}

// NameMode is when an item on a wall shows its name.
type NameMode int

const (
	NamesOff NameMode = iota
	// NamesHover shows an item's name over its picture while the pointer
	// is on it.
	NamesHover
	// NamesAlways shows every name: in a polaroid's strip, else over the
	// foot of the picture, without a border.
	NamesAlways
)

var nameModes = []NameMode{NamesOff, NamesHover, NamesAlways}

func (n NameMode) name() string {
	switch n {
	case NamesHover:
		return msg.NamesHover()
	case NamesAlways:
		return msg.NamesAlways()
	}
	return msg.NamesOff()
}

// Sort orders the media of a view.
type Sort int

const (
	SortNewest Sort = iota
	SortOldest
	SortName
	SortSize
	SortShuffle
)

var sorts = []Sort{SortNewest, SortOldest, SortName, SortSize, SortShuffle}

func (s Sort) name() string {
	switch s {
	case SortOldest:
		return msg.SortOldest()
	case SortName:
		return msg.SortName()
	case SortSize:
		return msg.SortSize()
	case SortShuffle:
		return msg.SortShuffle()
	}
	return msg.SortNewest()
}

func defaultSettings() Settings {
	return Settings{
		Layout:     LayoutMasonry,
		Density:    260,
		Gap:        8,
		Radius:     10,
		Captions:   false,
		HoverPlay:  true,
		AutoPlay:   false,
		Interval:   4,
		Sidebar:    true,
		KenBurns:   true,
		LiveTarget: 9,
		Drawer:     true,
		Snap:       true,
		DrawerW:    300,
		Grid:       true,
		WallVideos: true,
	}
}

// Store is what the app keeps across runs: the folders of the library,
// the boards, the favorites and the settings, as JSON in the user data
// directory. The media found in the folders are kept apart, in the cache
// directory, as an index that makes the next start quick.
type Store struct {
	Roots     []string        `json:"roots"`
	Boards    []*Board        `json:"boards"`
	Favorites map[string]bool `json:"favorites"`
	Settings  Settings        `json:"settings"`
	// Loose are files added on their own, dropped or opened, outside the
	// folders.
	Loose []string `json:"loose"`

	path string
	mu   sync.Mutex
	// saveTimer coalesces saves.
	saveTimer *time.Timer
}

func loadStore(dir string) *Store {
	s := &Store{
		Favorites: map[string]bool{},
		Settings:  defaultSettings(),
		path:      filepath.Join(dir, "library.json"),
	}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, s)
	}
	if s.Favorites == nil {
		s.Favorites = map[string]bool{}
	}
	if s.Settings.Density < 80 {
		s.Settings.Density = 260
	}
	if s.Settings.Interval <= 0 {
		s.Settings.Interval = 4
	}
	if s.Settings.LiveTarget <= 0 {
		s.Settings.LiveTarget = 9
	}
	// Light was the only choice of appearance before Appearance; dark was
	// the default.
	if data, err := os.ReadFile(s.path); err == nil && !strings.Contains(string(data), `"appearance"`) {
		if s.Settings.Light {
			s.Settings.Appearance = AppearanceLight
		} else {
			s.Settings.Appearance = AppearanceDark
		}
	}
	s.Settings.Light = false
	if s.Settings.DrawerW < 220 {
		s.Settings.DrawerW = 300
	}
	for _, b := range s.Boards {
		for i := range b.Items {
			if b.Items[i].UID == "" {
				b.Items[i].UID = newUID()
			}
		}
	}
	return s
}

// save writes the store soon, once changes settle. Call it on the main
// thread; it snapshots the store there.
func (s *Store) save() {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	path := s.path
	s.saveTimer = time.AfterFunc(400*time.Millisecond, func() {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		tmp := path + ".tmp"
		if os.WriteFile(tmp, data, 0o644) == nil {
			_ = os.Rename(tmp, path)
		}
	})
}

// flush writes pending changes at once, as the app quits.
func (s *Store) flush() {
	s.mu.Lock()
	t := s.saveTimer
	s.mu.Unlock()
	if t != nil && t.Stop() {
		data, err := json.MarshalIndent(s, "", "  ")
		if err == nil {
			_ = os.WriteFile(s.path, data, 0o644)
		}
	}
}

func (s *Store) board(id string) *Board {
	for _, b := range s.Boards {
		if b.ID == id {
			return b
		}
	}
	return nil
}

// Media file types, by extension.
var (
	imageExts = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".bmp": true,
		".heic": true, ".heif": true, ".tif": true, ".tiff": true, ".avif": true,
	}
	videoExts = map[string]bool{
		".mp4": true, ".m4v": true, ".mov": true, ".webm": true, ".mkv": true,
		".avi": true, ".3gp": true, ".ts": true, ".m2ts": true, ".mts": true,
	}
)

// kindOf tells a media file by its name.
func kindOf(path string) (Kind, bool) {
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case ext == ".gif":
		return KindAnimated, true
	case imageExts[ext]:
		return KindImage, true
	case videoExts[ext]:
		return KindVideo, true
	}
	return 0, false
}

var uidSeq atomic.Int64

func clamp[T ~float32 | ~float64 | ~int](v, lo, hi T) T {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
