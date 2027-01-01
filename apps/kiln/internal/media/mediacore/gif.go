package mediacore

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// gifColors is the GIF palette limit.
	gifColors = 256
	// histSamples bounds how many pixels the palette histogram reads over all frames; larger inputs are sampled on a regular grid.
	histSamples = 1 << 20
)

// EncodeGIF writes frames to w as an animated GIF at fps frames per second, looping forever when loop is set and playing once otherwise.
//
// The GIF is a pure function of its arguments, so equal inputs give equal bytes on every machine:
//   - One palette serves the whole animation, so colours do not shift between frames. It is built by median cut over a 5-5-5 histogram of all frames (sampled on a regular grid when the frames hold more than about a million pixels), with every tie broken by bin index, and each palette entry is the integer mean of the exact colours in its box.
//   - Each colour in keep gets its own palette entry, so a flat background such as the renderer's clear colour stays exact.
//   - Pixels map to the nearest palette colour without dithering, which keeps the flat colours of pixel art flat. EncodeDitheredGIF dithers rendered frames.
//   - Each frame after the first stores only the rectangle that changed, with unchanged pixels transparent over the previous frame.
//
// Each frame's delay is round(100/fps) hundredths of a second. Alpha is ignored: the GIF is opaque. Every frame must have the size of the first.
func EncodeGIF(w io.Writer, frames []*image.RGBA, fps int, loop bool, keep ...color.RGBA) error {
	if len(frames) == 0 {
		return errors.New("media: gif needs at least one frame")
	}
	if fps <= 0 {
		return fmt.Errorf("media: gif fps %d must be positive", fps)
	}
	return EncodeGIFDelays(w, frames, GIFDelays(len(frames), fps), loop, keep...)
}

// GIFDelays are the delays of n frames shown fps to the second, a positive number, in hundredths of a second.
func GIFDelays(n, fps int) []int {
	delays := make([]int, n)
	for i := range delays {
		delays[i] = (100 + fps/2) / fps
	}
	return delays
}

// EncodeGIFDelays is EncodeGIF with a delay of its own for each frame, in hundredths of a second, such as an animatic that holds each panel for its shot.
func EncodeGIFDelays(w io.Writer, frames []*image.RGBA, delays []int, loop bool, keep ...color.RGBA) error {
	return writeGIF(w, frames, delays, loop, false, keep)
}

// EncodeDitheredGIF is EncodeGIFDelays for rendered frames and photographs, whose soft gradients 256 flat colours would cut into bands: a pixel between two palette colours takes one or the other by a blue-noise pattern. The pattern is fixed to the picture and each pixel depends on its own colour alone, so what stands still in the frames stands still in the GIF.
func EncodeDitheredGIF(w io.Writer, frames []*image.RGBA, delays []int, loop bool, keep ...color.RGBA) error {
	return writeGIF(w, frames, delays, loop, true, keep)
}

func writeGIF(w io.Writer, frames []*image.RGBA, delays []int, loop, dither bool, keep []color.RGBA) error {
	if len(frames) == 0 {
		return errors.New("media: gif needs at least one frame")
	}
	if len(delays) != len(frames) {
		return fmt.Errorf("media: gif has %d frames but %d delays", len(frames), len(delays))
	}
	for i, d := range delays {
		if d < 0 {
			return fmt.Errorf("media: gif frame %d delay %d is negative", i+1, d)
		}
	}
	b := frames[0].Bounds()
	if b.Empty() {
		return errors.New("media: gif frames are empty")
	}
	for i, f := range frames {
		if f == nil {
			return fmt.Errorf("media: gif frame %d is nil", i+1)
		}
		if f.Bounds().Size() != b.Size() {
			return fmt.Errorf("media: gif frame %d is %v, want %v like frame 1", i+1, f.Bounds().Size(), b.Size())
		}
	}
	keep = uniqueOpaque(keep)
	// The last entry is reserved for transparency when later frames are stored as deltas.
	room := gifColors
	if len(frames) > 1 {
		room--
	}
	if len(keep) > room-1 {
		return fmt.Errorf("media: gif keeps %d exact colours, at most %d fit", len(keep), room-1)
	}
	pal := gifPalette(frames, keep, room)
	indices := newPaletteMapper(pal).indices
	if dither {
		indices = newDitherer(pal).indices
	}
	transparent := -1
	if len(frames) > 1 {
		transparent = len(pal)
		pal = append(pal, color.RGBA{})
	}

	w0, h0 := b.Dx(), b.Dy()
	g := &gif.GIF{
		Image:     make([]*image.Paletted, 0, len(frames)),
		Delay:     make([]int, 0, len(frames)),
		Disposal:  make([]byte, 0, len(frames)),
		LoopCount: -1,
		Config:    image.Config{ColorModel: pal, Width: w0, Height: h0},
	}
	if loop {
		g.LoopCount = 0
	}
	var prev []uint8
	for i, f := range frames {
		cur := indices(f)
		g.Image = append(g.Image, deltaFrame(cur, prev, w0, h0, pal, transparent))
		g.Delay = append(g.Delay, delays[i])
		g.Disposal = append(g.Disposal, gif.DisposalNone)
		prev = cur
	}
	return gif.EncodeAll(w, g)
}

// WriteGIF writes frames to path with EncodeGIF, replacing path only once the whole file is written.
func WriteGIF(path string, frames []*image.RGBA, fps int, loop bool, keep ...color.RGBA) error {
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return EncodeGIF(w, frames, fps, loop, keep...) })
}

// WriteGIFDelays writes frames to path with EncodeGIFDelays, replacing path only once the whole file is written.
func WriteGIFDelays(path string, frames []*image.RGBA, delays []int, loop bool, keep ...color.RGBA) error {
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return EncodeGIFDelays(w, frames, delays, loop, keep...) })
}

// WriteDitheredGIF writes frames to path with EncodeDitheredGIF, replacing path only once the whole file is written.
func WriteDitheredGIF(path string, frames []*image.RGBA, delays []int, loop bool, keep ...color.RGBA) error {
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return EncodeDitheredGIF(w, frames, delays, loop, keep...) })
}

// deltaFrame returns the GIF frame that turns the displayed image prev into cur: the bounding rectangle of changed pixels, with pixels that did not change set to the transparent index. With no previous frame it is all of cur; with no change it is one transparent pixel, since a GIF frame cannot be empty.
func deltaFrame(cur, prev []uint8, w, h int, pal color.Palette, transparent int) *image.Paletted {
	if prev == nil {
		return &image.Paletted{Pix: cur, Stride: w, Rect: image.Rect(0, 0, w, h), Palette: pal}
	}
	r := image.Rectangle{}
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			if cur[row+x] != prev[row+x] {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if r.Empty() {
		p := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
		p.Pix[0] = uint8(transparent)
		return p
	}
	p := image.NewPaletted(r, pal)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := y*w + x
			o := p.PixOffset(x, y)
			if cur[i] == prev[i] {
				p.Pix[o] = uint8(transparent)
			} else {
				p.Pix[o] = cur[i]
			}
		}
	}
	return p
}

// uniqueOpaque returns cs made opaque, without repeats, in first-seen order.
func uniqueOpaque(cs []color.RGBA) []color.RGBA {
	var out []color.RGBA
	for _, c := range cs {
		c.A = 0xff
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// bin is the 5-5-5 histogram cell of an RGB colour: r<<10 | g<<5 | b.
func bin(r, g, b uint8) int { return int(r>>3)<<10 | int(g>>3)<<5 | int(b>>3) }

// binAxis is the 5-bit value of bin i on axis 0 (red), 1 (green) or 2 (blue).
func binAxis(i, axis int) int { return i >> (10 - 5*axis) & 31 }

// histBin accumulates the sampled pixels that fall in one 5-5-5 bin.
type histBin struct {
	n       int64
	r, g, b int64
}

// gifPalette returns keep followed by up to room-len(keep) median-cut colours of the sampled frames, leaving out pixels that already equal a kept colour.
func gifPalette(frames []*image.RGBA, keep []color.RGBA, room int) color.Palette {
	hist := make([]histBin, 1<<15)
	w, h := frames[0].Bounds().Dx(), frames[0].Bounds().Dy()
	total := float64(w) * float64(h) * float64(len(frames))
	step := max(1, int(math.Ceil(math.Sqrt(total/histSamples))))
	for _, f := range frames {
		for y := 0; y < h; y += step {
			for x := 0; x < w; x += step {
				o := f.PixOffset(f.Rect.Min.X+x, f.Rect.Min.Y+y)
				c := color.RGBA{f.Pix[o], f.Pix[o+1], f.Pix[o+2], 0xff}
				if slices.Contains(keep, c) {
					continue
				}
				hb := &hist[bin(c.R, c.G, c.B)]
				hb.n++
				hb.r += int64(c.R)
				hb.g += int64(c.G)
				hb.b += int64(c.B)
			}
		}
	}
	pal := make(color.Palette, 0, room)
	for _, c := range keep {
		pal = append(pal, c)
	}
	for _, box := range medianCut(hist, room-len(keep)) {
		var n, r, g, b int64
		for _, i := range box {
			hb := hist[i]
			n, r, g, b = n+hb.n, r+hb.r, g+hb.g, b+hb.b
		}
		pal = append(pal, color.RGBA{uint8((r + n/2) / n), uint8((g + n/2) / n), uint8((b + n/2) / n), 0xff})
	}
	if len(pal) == 0 {
		// Only possible with no kept colours and no pixels, which the frame checks rule out; a palette must not be empty.
		pal = append(pal, color.RGBA{A: 0xff})
	}
	return pal
}

// medianCut splits the non-empty bins of hist into at most n boxes and returns each box's bin indices in ascending order. It repeatedly splits the box whose pixel count times longest side is largest (the earlier box on a tie), along its longest axis (red, then green, then blue on a tie), at the pixel-weighted median, ordering bins by their value on that axis and then by bin index. Every choice is a function of the histogram alone, so the result is deterministic.
func medianCut(hist []histBin, n int) [][]int {
	var all []int
	for i, hb := range hist {
		if hb.n > 0 {
			all = append(all, i)
		}
	}
	if len(all) == 0 || n <= 0 {
		return nil
	}
	boxes := [][]int{all}
	for len(boxes) < n {
		best, bestAxis, bestScore := -1, 0, int64(0)
		for bi, box := range boxes {
			if len(box) < 2 {
				continue
			}
			axis, side := longestAxis(box)
			if side == 0 {
				continue
			}
			var cnt int64
			for _, i := range box {
				cnt += hist[i].n
			}
			if score := cnt * int64(side); score > bestScore {
				best, bestAxis, bestScore = bi, axis, score
			}
		}
		if best < 0 {
			break
		}
		box := slices.Clone(boxes[best])
		slices.SortFunc(box, func(a, b int) int {
			if d := binAxis(a, bestAxis) - binAxis(b, bestAxis); d != 0 {
				return d
			}
			return a - b
		})
		var cnt int64
		for _, i := range box {
			cnt += hist[i].n
		}
		// Split after the first bin where the running count reaches half, keeping at least one bin on each side.
		cut, run := 1, int64(0)
		for k, i := range box[:len(box)-1] {
			run += hist[i].n
			cut = k + 1
			if 2*run >= cnt {
				break
			}
		}
		lo, hi := box[:cut], box[cut:]
		slices.Sort(lo)
		slices.Sort(hi)
		boxes[best] = lo
		boxes = slices.Insert(boxes, best+1, hi)
	}
	return boxes
}

// longestAxis returns the axis along which the bins of box spread furthest and that spread, in 5-bit bin units, preferring red, then green, then blue on a tie.
func longestAxis(box []int) (axis, side int) {
	for a := range 3 {
		lo, hi := 31, 0
		for _, i := range box {
			v := binAxis(i, a)
			lo, hi = min(lo, v), max(hi, v)
		}
		if hi-lo > side {
			axis, side = a, hi-lo
		}
	}
	return axis, side
}

// paletteMapper maps RGB colours to the index of the nearest palette colour, remembering each answer.
type paletteMapper struct {
	pal   []color.RGBA
	cache map[uint32]uint8
}

func newPaletteMapper(pal color.Palette) *paletteMapper {
	m := &paletteMapper{pal: make([]color.RGBA, len(pal)), cache: map[uint32]uint8{}}
	for i, c := range pal {
		m.pal[i] = c.(color.RGBA)
	}
	return m
}

// nearest returns the index of the palette colour closest to (r,g,b) in squared RGB distance, the lowest index on a tie.
func (m *paletteMapper) nearest(r, g, b uint8) uint8 {
	key := uint32(r)<<16 | uint32(g)<<8 | uint32(b)
	if i, ok := m.cache[key]; ok {
		return i
	}
	best, bestD := 0, math.MaxInt
	for i, c := range m.pal {
		dr, dg, db := int(r)-int(c.R), int(g)-int(c.G), int(b)-int(c.B)
		if d := dr*dr + dg*dg + db*db; d < bestD {
			best, bestD = i, d
			if d == 0 {
				break
			}
		}
	}
	m.cache[key] = uint8(best)
	return uint8(best)
}

// indices returns the palette index of every pixel of f in row order.
func (m *paletteMapper) indices(f *image.RGBA) []uint8 {
	w, h := f.Bounds().Dx(), f.Bounds().Dy()
	out := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		o := f.PixOffset(f.Rect.Min.X, f.Rect.Min.Y+y)
		for x := 0; x < w; x++ {
			p := f.Pix[o+4*x : o+4*x+3 : o+4*x+3]
			out[y*w+x] = m.nearest(p[0], p[1], p[2])
		}
	}
	return out
}
