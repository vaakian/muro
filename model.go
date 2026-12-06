package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// Placement is where a board's item sits on its canvas, in canvas units.
type Placement struct {
	MediaID string  `json:"id"`
	X       float32 `json:"x"`
	Y       float32 `json:"y"`
	W       float32 `json:"w"`
	Z       int     `json:"z"`
	// Rot tilts the item by as many degrees, as a print pinned to a wall.
	Rot float32 `json:"rot,omitempty"`
}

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
	Light      bool    `json:"light"`
	Sidebar    bool    `json:"sidebar"`
	KenBurns   bool    `json:"kenBurns"`
	LivePage   int     `json:"livePage"`
	LiveTarget int     `json:"liveTarget"` // tiles per screen of the live wall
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

var sortNames = []string{"Newest", "Oldest", "Name", "Size", "Shuffle"}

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

func clamp[T ~float32 | ~float64 | ~int](v, lo, hi T) T {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
