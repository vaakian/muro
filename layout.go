package main

import "math"

// rect is a tile's box on the wall, in DIPs.
type rect struct{ X, Y, W, H float32 }

func (r rect) intersectsY(top, bottom float32) bool { return r.Y+r.H >= top && r.Y <= bottom }

// columnsFor is how many columns of about target DIPs fit width.
func columnsFor(width, target, gap float32) int {
	return max(1, int(math.Round(float64((width+gap)/(target+gap)))))
}

// layoutMasonry puts each item at the bottom of the shortest column, at
// the column's width and its own height, as Pinterest does.
func layoutMasonry(aspects []float32, width, target, gap float32) ([]rect, float32) {
	cols := columnsFor(width, target, gap)
	colW := (width - gap*float32(cols-1)) / float32(cols)
	heights := make([]float32, cols)
	out := make([]rect, len(aspects))
	for i, a := range aspects {
		c := 0
		for k := 1; k < cols; k++ {
			if heights[k] < heights[c]-0.5 {
				c = k
			}
		}
		h := colW / clamp(a, 0.33, 3)
		out[i] = rect{X: float32(c) * (colW + gap), Y: heights[c], W: colW, H: h}
		heights[c] += h + gap
	}
	var total float32
	for _, h := range heights {
		total = max(total, h)
	}
	return out, max(0, total-gap)
}

// layoutGrid puts items in square cells.
func layoutGrid(n int, width, target, gap float32) ([]rect, float32) {
	cols := columnsFor(width, target, gap)
	cell := (width - gap*float32(cols-1)) / float32(cols)
	out := make([]rect, n)
	for i := range out {
		r, c := i/cols, i%cols
		out[i] = rect{X: float32(c) * (cell + gap), Y: float32(r) * (cell + gap), W: cell, H: cell}
	}
	rows := (n + cols - 1) / cols
	return out, max(0, float32(rows)*(cell+gap)-gap)
}

// layoutJustified fills rows edge to edge, each row as high as makes its
// items, at their aspect ratios, fill the width, about target high, as
// Flickr and Google Photos do. The last row keeps the target height rather
// than blowing up a few items.
func layoutJustified(aspects []float32, width, target, gap float32) ([]rect, float32) {
	out := make([]rect, len(aspects))
	var y float32
	start := 0
	var sum float32
	flush := func(end int, last bool) {
		n := end - start
		if n == 0 {
			return
		}
		avail := width - gap*float32(n-1)
		h := avail / sum
		if last && h > target*1.15 {
			h = target
		}
		x := float32(0)
		for i := start; i < end; i++ {
			w := clamp(aspects[i], 0.4, 3) * h
			if i == end-1 && !(last && h == target) {
				w = width - x // absorb rounding
			}
			out[i] = rect{X: x, Y: y, W: w, H: h}
			x += w + gap
		}
		y += h + gap
		start, sum = end, 0
	}
	for i, a := range aspects {
		sum += clamp(a, 0.4, 3)
		if sum*target+gap*float32(i-start) >= width {
			flush(i+1, false)
		}
	}
	flush(len(aspects), true)
	return out, max(0, y-gap)
}

// span is how many cells of the mosaic an item takes across and down.
type span struct{ w, h int }

// mosaicSpan picks an item's span: features take four cells, wide pictures
// two across, tall ones two down, and the rest one, with a rhythm of
// larger tiles that keeps the wall from looking like a grid.
func mosaicSpan(i int, a float32, featured bool, cols int) span {
	if cols < 3 {
		if a > 1.6 && cols == 2 {
			return span{2, 1}
		}
		return span{1, 1}
	}
	switch {
	case featured || i%11 == 0:
		return span{2, 2}
	case a > 1.55:
		return span{2, 1}
	case a < 0.7:
		return span{1, 2}
	}
	return span{1, 1}
}

// layoutMosaic packs items into square cells of about target DIPs, each
// taking the span mosaicSpan gives it, in the first place it fits, row by
// row, as a bento wall.
func layoutMosaic(aspects []float32, featured func(int) bool, width, target, gap float32) ([]rect, float32) {
	cols := columnsFor(width, target*0.85, gap)
	cell := (width - gap*float32(cols-1)) / float32(cols)
	var grid [][]bool // rows of cols
	taken := func(r, c int) bool { return r < len(grid) && grid[r][c] }
	out := make([]rect, len(aspects))
	firstFree := 0 // no free cell above this row
	for i, a := range aspects {
		s := mosaicSpan(i, a, featured != nil && featured(i), cols)
		s.w = min(s.w, cols)
	search:
		for r := firstFree; ; r++ {
			for c := 0; c+s.w <= cols; c++ {
				fits := true
				for dr := 0; dr < s.h && fits; dr++ {
					for dc := 0; dc < s.w; dc++ {
						if taken(r+dr, c+dc) {
							fits = false
							break
						}
					}
				}
				if !fits {
					continue
				}
				for len(grid) < r+s.h {
					grid = append(grid, make([]bool, cols))
				}
				for dr := 0; dr < s.h; dr++ {
					for dc := 0; dc < s.w; dc++ {
						grid[r+dr][c+dc] = true
					}
				}
				out[i] = rect{
					X: float32(c) * (cell + gap),
					Y: float32(r) * (cell + gap),
					W: float32(s.w)*cell + float32(s.w-1)*gap,
					H: float32(s.h)*cell + float32(s.h-1)*gap,
				}
				break search
			}
		}
		for firstFree < len(grid) && !hasFree(grid[firstFree]) {
			firstFree++
		}
	}
	return out, max(0, float32(len(grid))*(cell+gap)-gap)
}

func hasFree(row []bool) bool {
	for _, t := range row {
		if !t {
			return true
		}
	}
	return false
}

// fitGrid is the grid of n tiles of aspect a that fills a box of w×h with
// the largest tiles, as a video call lays out its people: how many columns
// and rows.
func fitGrid(n int, a, w, h, gap float32) (cols, rows int) {
	if n <= 0 {
		return 1, 1
	}
	best := float32(-1)
	for c := 1; c <= n; c++ {
		r := (n + c - 1) / c
		cw := (w - gap*float32(c-1)) / float32(c)
		ch := (h - gap*float32(r-1)) / float32(r)
		if cw <= 0 || ch <= 0 {
			continue
		}
		// The picture's size in its cell, contained.
		pw, ph := cw, cw/a
		if ph > ch {
			ph, pw = ch, ch*a
		}
		// Prefer filling the cells: empty cells waste the wall.
		area := pw * ph * float32(n) / float32(c*r)
		if area > best {
			best, cols, rows = area, c, r
		}
	}
	return max(cols, 1), max(rows, 1)
}

// layoutLive fills a box of w×h with n tiles, cell by cell, the last row's
// tiles centered.
func layoutLive(n int, a, w, h, gap float32) []rect {
	cols, rows := fitGrid(n, a, w, h, gap)
	cw := (w - gap*float32(cols-1)) / float32(cols)
	ch := (h - gap*float32(rows-1)) / float32(rows)
	out := make([]rect, n)
	for i := range out {
		r, c := i/cols, i%cols
		inRow := cols
		if r == rows-1 {
			inRow = n - r*cols
		}
		offset := (w - (float32(inRow)*cw + float32(inRow-1)*gap)) / 2
		out[i] = rect{X: offset + float32(c)*(cw+gap), Y: float32(r) * (ch + gap), W: cw, H: ch}
	}
	return out
}

// layoutCanvas places items for a board's canvas the first time, as a
// masonry of pictures with a little scatter, so that a new board starts
// tidy but alive.
func layoutCanvas(aspects []float32, cols int) []Placement {
	const w, gap = 320, 40
	heights := make([]float32, cols)
	out := make([]Placement, len(aspects))
	for i, a := range aspects {
		c := 0
		for k := 1; k < cols; k++ {
			if heights[k] < heights[c] {
				c = k
			}
		}
		h := w / clamp(a, 0.33, 3)
		jitter := float32((i*37)%17-8) * 1.5
		out[i] = Placement{X: float32(c)*(w+gap) + jitter, Y: heights[c] + jitter/2, W: w, Z: i + 1, Rot: float32((i*53)%7-3) * 0.6}
		heights[c] += h + gap
	}
	return out
}
