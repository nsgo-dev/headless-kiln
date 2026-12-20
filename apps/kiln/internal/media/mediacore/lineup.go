package mediacore

import (
	"math"
)

// FeetRows is the share of a silhouette's rows, from the bottom, whose foreground gives its feet column.
const FeetRows = 0.1

// NormalizeSilhouette crops m to its foreground and scales it, nearest neighbour, to h pixels tall, keeping its aspect; it also returns the column of its feet in the result: the mean of the foreground pixel centres in its lowest FeetRows of rows. An empty mask gives an empty 1 x h mask with its feet at 0.5.
func NormalizeSilhouette(m Mask, h int) (Mask, float64) {
	box, ok := foregroundBox(m)
	if !ok || h <= 0 {
		return NewMask(1, max(h, 1)), 0.5
	}
	bw, bh := box.MaxX-box.MinX, box.MaxY-box.MinY
	s := float64(bh) / float64(h)
	w := max(1, int(math.Round(float64(bw)/s)))
	out := NewMask(w, h)
	for y := range h {
		sy := box.MinY + min(bh-1, int((float64(y)+0.5)*s))
		for x := range w {
			sx := box.MinX + min(bw-1, int((float64(x)+0.5)*s))
			out.Bits[y*w+x] = m.Bits[sy*m.W+sx]
		}
	}
	rows := max(1, int(math.Ceil(FeetRows*float64(h))))
	var sum float64
	n := 0
	for y := h - rows; y < h; y++ {
		for x := range w {
			if out.Bits[y*w+x] {
				sum += float64(x) + 0.5
				n++
			}
		}
	}
	feet := float64(w) / 2
	if n > 0 {
		feet = sum / float64(n)
	}
	return out, feet
}

// AlignOnFeet places normalised silhouettes of the same height on canvases of one size: as tall as they are, wide enough for all, each with its feet column (from NormalizeSilhouette) on the canvas's centre column. The feet are already on the bottom row, since a normalised silhouette fills its height.
func AlignOnFeet(masks []Mask, feet []float64) []Mask {
	half := 1.0
	h := 1
	for i, m := range masks {
		half = max(half, feet[i], float64(m.W)-feet[i])
		h = max(h, m.H)
	}
	half = math.Ceil(half)
	w := int(2 * half)
	out := make([]Mask, len(masks))
	for i, m := range masks {
		c := NewMask(w, h)
		dx := int(math.Round(half - feet[i]))
		dy := h - m.H
		for y := range m.H {
			for x := range m.W {
				if m.Bits[y*m.W+x] {
					c.Bits[(y+dy)*w+x+dx] = true
				}
			}
		}
		out[i] = c
	}
	return out
}

// RadialBins is how many directions RadialProfile samples.
const RadialBins = 64

// RadialProfile is m's outline as seen from its centroid: for each of n directions, starting straight up and turning clockwise on screen in equal steps, the distance from the centroid of the foreground pixel centres to the farthest foreground pixel along that direction, in units of the foreground's height, so the profile does not depend on the silhouette's size or position. Rays march in half-pixel steps. An empty mask gives zeros.
func RadialProfile(m Mask, n int) []float64 {
	out := make([]float64, n)
	box, ok := foregroundBox(m)
	if !ok || n <= 0 {
		return out
	}
	var sx, sy float64
	count := 0
	for y := range m.H {
		for x := range m.W {
			if m.Bits[y*m.W+x] {
				sx += float64(x) + 0.5
				sy += float64(y) + 0.5
				count++
			}
		}
	}
	cx, cy := sx/float64(count), sy/float64(count)
	height := float64(box.MaxY - box.MinY)
	reach := math.Hypot(float64(m.W), float64(m.H))
	for k := range n {
		a := 2 * math.Pi * float64(k) / float64(n)
		dx, dy := math.Sin(a), -math.Cos(a)
		far := 0.0
		for t := 0.0; t <= reach; t += 0.5 {
			px, py := int(math.Floor(cx+t*dx)), int(math.Floor(cy+t*dy))
			if px < 0 || py < 0 || px >= m.W || py >= m.H {
				break
			}
			if m.Bits[py*m.W+px] {
				far = t
			}
		}
		out[k] = far / height
	}
	return out
}

// ProfileDistance is the mean absolute difference of two radial profiles of the same length, in units of silhouette height: 0 for the same outline.
func ProfileDistance(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var d float64
	for i := range a {
		d += math.Abs(a[i] - b[i])
	}
	return d / float64(len(a))
}

// foregroundBox is the pixel-edge bounding box of m's foreground; ok is false when m is empty.
func foregroundBox(m Mask) (MaskBox, bool) {
	var b *MaskBox
	for y := range m.H {
		for x := range m.W {
			if m.Bits[y*m.W+x] {
				b = growBox(b, x, y)
			}
		}
	}
	if b == nil {
		return MaskBox{}, false
	}
	return *b, true
}
