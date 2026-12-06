package main

import (
	msg "github.com/vaakian/muro/locales"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
)

// box is an item being arranged: where it is and its size on the canvas,
// its frame included, and its aspect, which resizing keeps.
type box struct {
	X, Y, W, H float32
	Rot        float32
	aspect     float32 // the item's height for a width: H = W/aspect + extra
	extra      float32 // the frame's height beyond the picture's, per unit of width
}

func (b box) cx() float32 { return b.X + b.W/2 }
func (b box) cy() float32 { return b.Y + b.H/2 }

// withWidth resizes b to width w, keeping its aspect.
func (b box) withWidth(w float32) box {
	b.W = w
	b.H = w/b.aspect + w*b.extra
	return b
}

// withHeight resizes b to height h, keeping its aspect.
func (b box) withHeight(h float32) box {
	return b.withWidth(h / (1/b.aspect + b.extra))
}

func bounds(bs []box) (x0, y0, x1, y1 float32) {
	x0, y0 = float32(math.MaxFloat32), float32(math.MaxFloat32)
	x1, y1 = -x0, -y0
	for _, b := range bs {
		x0, y0 = min(x0, b.X), min(y0, b.Y)
		x1, y1 = max(x1, b.X+b.W), max(y1, b.Y+b.H)
	}
	return
}

func medianWidth(bs []box) float32 {
	ws := make([]float32, len(bs))
	for i, b := range bs {
		ws[i] = b.W
	}
	slices.Sort(ws)
	return ws[len(ws)/2]
}

func medianHeight(bs []box) float32 {
	hs := make([]float32, len(bs))
	for i, b := range bs {
		hs[i] = b.H
	}
	slices.Sort(hs)
	return hs[len(hs)/2]
}

// Tool is an arrangement the user applies to the items chosen.
type Tool string

const (
	ToolGrid      Tool = "grid"
	ToolMasonry   Tool = "masonry"
	ToolRows      Tool = "rows"
	ToolRow       Tool = "row"
	ToolColumn    Tool = "column"
	ToolCircle    Tool = "circle"
	ToolFan       Tool = "fan"
	ToolStack     Tool = "stack"
	ToolScatter   Tool = "scatter"
	ToolUnoverlap Tool = "unoverlap"

	ToolAlignLeft   Tool = "align-left"
	ToolAlignCenter Tool = "align-center"
	ToolAlignRight  Tool = "align-right"
	ToolAlignTop    Tool = "align-top"
	ToolAlignMiddle Tool = "align-middle"
	ToolAlignBottom Tool = "align-bottom"
	ToolDistributeH Tool = "distribute-h"
	ToolDistributeV Tool = "distribute-v"
	ToolSameWidth   Tool = "same-width"
	ToolSameHeight  Tool = "same-height"
	ToolStraighten  Tool = "straighten"
	ToolTilt        Tool = "tilt"
	ToolSmaller     Tool = "smaller"
	ToolLarger      Tool = "larger"
)

// arrange moves bs as tool says, around where they are, in their order,
// with gap between them, and returns them anew.
func arrange(tool Tool, in []box, gap float32, seed uint64) []box {
	bs := slices.Clone(in)
	n := len(bs)
	if n == 0 {
		return bs
	}
	x0, y0, x1, y1 := bounds(bs)
	cx, cy := (x0+x1)/2, (y0+y1)/2
	straight := func() {
		for i := range bs {
			bs[i].Rot = 0
		}
	}
	// recenter moves the arrangement so that its center is where the
	// items' center was.
	recenter := func() {
		nx0, ny0, nx1, ny1 := bounds(bs)
		dx, dy := cx-(nx0+nx1)/2, cy-(ny0+ny1)/2
		for i := range bs {
			bs[i].X += dx
			bs[i].Y += dy
		}
	}
	switch tool {
	case ToolGrid:
		straight()
		cols := int(math.Ceil(math.Sqrt(float64(n) * 1.3)))
		cell := medianWidth(bs)
		for i := range bs {
			b := bs[i]
			// Contain the item in a square cell.
			if b.aspect >= 1 {
				b = b.withWidth(cell)
			} else {
				b = b.withHeight(cell)
			}
			r, c := i/cols, i%cols
			b.X = float32(c)*(cell+gap) + (cell-b.W)/2
			b.Y = float32(r)*(cell+gap) + (cell-b.H)/2
			bs[i] = b
		}
		recenter()
	case ToolMasonry:
		straight()
		cols := max(1, int(math.Round(math.Sqrt(float64(n)*0.8))))
		w := medianWidth(bs)
		heights := make([]float32, cols)
		for i := range bs {
			c := 0
			for k := range heights {
				if heights[k] < heights[c] {
					c = k
				}
			}
			b := bs[i].withWidth(w)
			b.X, b.Y = float32(c)*(w+gap), heights[c]
			heights[c] += b.H + gap
			bs[i] = b
		}
		recenter()
	case ToolRows:
		straight()
		h := medianHeight(bs)
		var area float32
		for _, b := range bs {
			area += b.W * b.H
		}
		width := float32(math.Sqrt(float64(area))) * 1.5
		aspects := make([]float32, n)
		for i, b := range bs {
			aspects[i] = b.W / b.H
		}
		rs, _ := layoutJustified(aspects, width, h, gap)
		for i, r := range rs {
			b := bs[i].withHeight(r.H)
			b.X, b.Y = r.X+(r.W-b.W)/2, r.Y
			bs[i] = b
		}
		recenter()
	case ToolRow:
		straight()
		h := medianHeight(bs)
		var x float32
		for i := range bs {
			b := bs[i].withHeight(h)
			b.X, b.Y = x, 0
			x += b.W + gap
			bs[i] = b
		}
		recenter()
	case ToolColumn:
		straight()
		w := medianWidth(bs)
		var y float32
		for i := range bs {
			b := bs[i].withWidth(w)
			b.X, b.Y = 0, y
			y += b.H + gap
			bs[i] = b
		}
		recenter()
	case ToolCircle:
		w := medianWidth(bs)
		for i := range bs {
			bs[i] = bs[i].withWidth(w)
		}
		if n == 1 {
			bs[0].X, bs[0].Y, bs[0].Rot = cx-bs[0].W/2, cy-bs[0].H/2, 0
			break
		}
		// A ring long enough for the items side by side.
		r := max(float32(n)*(w+gap)/(2*math.Pi), w)
		for i := range bs {
			a := 2*math.Pi*float64(i)/float64(n) - math.Pi/2
			bs[i].X = cx + r*float32(math.Cos(a)) - bs[i].W/2
			bs[i].Y = cy + r*float32(math.Sin(a)) - bs[i].H/2
			bs[i].Rot = 0
		}
	case ToolFan:
		w := medianWidth(bs)
		spread := min(float64(n-1)*9, 70)
		for i := range bs {
			b := bs[i].withWidth(w)
			t := 0.5
			if n > 1 {
				t = float64(i) / float64(n-1)
			}
			a := (t - 0.5) * spread
			rad := a * math.Pi / 180
			// Cards pivot around a point below them, as a hand of cards.
			pr := float64(w) * 2.2
			b.X = cx + float32(pr*math.Sin(rad)) - b.W/2
			b.Y = cy - float32(pr*math.Cos(rad)) + float32(pr) - b.H/2
			b.Rot = float32(a)
			bs[i] = b
		}
	case ToolStack:
		r := rand.New(rand.NewPCG(seed, 11))
		w := medianWidth(bs)
		for i := range bs {
			b := bs[i].withWidth(w)
			b.X = cx - b.W/2 + float32(r.NormFloat64()*6)
			b.Y = cy - b.H/2 + float32(r.NormFloat64()*6)
			b.Rot = float32(r.Float64()*16 - 8)
			bs[i] = b
		}
	case ToolScatter:
		r := rand.New(rand.NewPCG(seed, 13))
		var area float32
		for _, b := range bs {
			area += (b.W + gap) * (b.H + gap)
		}
		side := float32(math.Sqrt(float64(area))) * 1.35
		var placed []box
		for i := range bs {
			b := bs[i]
			best, bestOver := b, float32(math.MaxFloat32)
			for try := 0; try < 24; try++ {
				c := b
				c.X = cx - side/2 + r.Float32()*(side-b.W)
				c.Y = cy - side/2 + r.Float32()*(side-b.H)
				var over float32
				for _, p := range placed {
					over += overlapArea(c, p)
				}
				if over < bestOver {
					best, bestOver = c, over
				}
				if over == 0 {
					break
				}
			}
			best.Rot = float32(r.Float64()*10 - 5)
			placed = append(placed, best)
			bs[i] = best
		}
	case ToolUnoverlap:
		bs = unoverlap(bs, gap)
	case ToolAlignLeft:
		for i := range bs {
			bs[i].X = x0
		}
	case ToolAlignCenter:
		for i := range bs {
			bs[i].X = cx - bs[i].W/2
		}
	case ToolAlignRight:
		for i := range bs {
			bs[i].X = x1 - bs[i].W
		}
	case ToolAlignTop:
		for i := range bs {
			bs[i].Y = y0
		}
	case ToolAlignMiddle:
		for i := range bs {
			bs[i].Y = cy - bs[i].H/2
		}
	case ToolAlignBottom:
		for i := range bs {
			bs[i].Y = y1 - bs[i].H
		}
	case ToolDistributeH, ToolDistributeV:
		if n < 3 {
			break
		}
		idx := make([]int, n)
		for i := range idx {
			idx[i] = i
		}
		h := tool == ToolDistributeH
		sort.Slice(idx, func(a, b int) bool {
			if h {
				return bs[idx[a]].cx() < bs[idx[b]].cx()
			}
			return bs[idx[a]].cy() < bs[idx[b]].cy()
		})
		var total float32
		for _, b := range bs {
			if h {
				total += b.W
			} else {
				total += b.H
			}
		}
		span := y1 - y0
		if h {
			span = x1 - x0
		}
		space := (span - total) / float32(n-1)
		pos := x0
		if !h {
			pos = y0
		}
		for _, i := range idx {
			if h {
				bs[i].X = pos
				pos += bs[i].W + space
			} else {
				bs[i].Y = pos
				pos += bs[i].H + space
			}
		}
	case ToolSameWidth:
		w := medianWidth(bs)
		for i := range bs {
			c := bs[i].cx()
			cy := bs[i].cy()
			bs[i] = bs[i].withWidth(w)
			bs[i].X, bs[i].Y = c-bs[i].W/2, cy-bs[i].H/2
		}
	case ToolSameHeight:
		h := medianHeight(bs)
		for i := range bs {
			c := bs[i].cx()
			cy := bs[i].cy()
			bs[i] = bs[i].withHeight(h)
			bs[i].X, bs[i].Y = c-bs[i].W/2, cy-bs[i].H/2
		}
	case ToolStraighten:
		straight()
	case ToolTilt:
		r := rand.New(rand.NewPCG(seed, 17))
		for i := range bs {
			bs[i].Rot = float32(r.Float64()*8 - 4)
		}
	case ToolSmaller, ToolLarger:
		// Scale the arrangement about its center, items and gaps alike.
		f := float32(0.8)
		if tool == ToolLarger {
			f = 1.25
		}
		for i := range bs {
			c, cyy := bs[i].cx(), bs[i].cy()
			bs[i] = bs[i].withWidth(bs[i].W * f)
			nx, ny := cx+(c-cx)*f, cy+(cyy-cy)*f
			bs[i].X, bs[i].Y = nx-bs[i].W/2, ny-bs[i].H/2
		}
	}
	return bs
}

func overlapArea(a, b box) float32 {
	w := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	h := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// unoverlap pushes overlapping items apart, as little as it takes, each
// keeping its size and turn.
func unoverlap(bs []box, gap float32) []box {
	for iter := 0; iter < 200; iter++ {
		moved := false
		for i := range bs {
			for j := i + 1; j < len(bs); j++ {
				a, b := bs[i], bs[j]
				ox := min(a.X+a.W, b.X+b.W) - max(a.X, b.X) + gap
				oy := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y) + gap
				if ox <= 0 || oy <= 0 {
					continue
				}
				moved = true
				// Push along the axis that overlaps less, half each.
				if ox < oy {
					d := ox / 2
					if a.cx() < b.cx() {
						bs[i].X -= d
						bs[j].X += d
					} else {
						bs[i].X += d
						bs[j].X -= d
					}
				} else {
					d := oy / 2
					if a.cy() < b.cy() {
						bs[i].Y -= d
						bs[j].Y += d
					} else {
						bs[i].Y += d
						bs[j].Y -= d
					}
				}
			}
		}
		if !moved {
			break
		}
	}
	return bs
}

// Order is how arranging orders the items.
type Order int

const (
	OrderPlace Order = iota // as they are on the wall, reading order
	OrderName
	OrderDate
	OrderKind
	OrderSize
	OrderColor
	OrderShuffle
)

var orders = []Order{OrderPlace, OrderName, OrderDate, OrderKind, OrderSize, OrderColor, OrderShuffle}

func (o Order) name() string {
	switch o {
	case OrderName:
		return msg.OrderName()
	case OrderDate:
		return msg.OrderDate()
	case OrderKind:
		return msg.OrderKind()
	case OrderSize:
		return msg.OrderSize()
	case OrderColor:
		return msg.OrderColor()
	case OrderShuffle:
		return msg.OrderShuffle()
	}
	return msg.OrderPlaced()
}

// isLayout tells the tools that lay the items out anew, rather than adjust
// them.
func (t Tool) isLayout() bool {
	switch t {
	case ToolGrid, ToolMasonry, ToolRows, ToolRow, ToolColumn, ToolCircle, ToolFan, ToolStack, ToolScatter:
		return true
	}
	return false
}
