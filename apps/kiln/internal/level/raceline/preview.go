package raceline

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// Preview colours: the background, the track's edges and centreline, the gates and the start/finish line.
var (
	previewBG     = color.NRGBA{0x15, 0x17, 0x1d, 0xff}
	previewRoad   = color.NRGBA{0x2c, 0x30, 0x3a, 0xff}
	previewEdge   = color.NRGBA{0x8e, 0x97, 0xa8, 0xff}
	previewCentre = color.NRGBA{0x4a, 0x50, 0x5e, 0xff}
	previewGate   = color.NRGBA{0xe6, 0xe8, 0xec, 0xff}
	previewStart  = color.NRGBA{0x3d, 0xdc, 0x84, 0xff}
)

// Preview draws the line from above, X to the right and Z down: the road between its edges, the centreline, the gates, the start/finish line in green, and the racing line coloured by speed from blue at the slowest through yellow to red at the fastest. size is the image's width and height in pixels. The same line and size draw the same pixels.
func (l *Line) Preview(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Rect, image.NewUniform(previewBG), image.Point{}, draw.Src)
	n := len(l.Stations)
	if n == 0 {
		return img
	}
	// The road's edges at each station, across from it on the centreline.
	left, right := make([][2]float64, n), make([][2]float64, n)
	centre := make([][2]float64, n)
	minX, minZ, maxX, maxZ := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, st := range l.Stations {
		p, t, u := vec(st.Position), vec(st.Tangent), vec(st.Up)
		r := t.cross(u).norm()
		c := p.sub(r.scale(st.Offset))
		lp, rp := c.sub(r.scale(st.HalfWidth)), c.add(r.scale(st.HalfWidth))
		left[i], right[i], centre[i] = [2]float64{lp[0], lp[2]}, [2]float64{rp[0], rp[2]}, [2]float64{c[0], c[2]}
		for _, q := range [][2]float64{left[i], right[i]} {
			minX, maxX = min(minX, q[0]), max(maxX, q[0])
			minZ, maxZ = min(minZ, q[1]), max(maxZ, q[1])
		}
	}
	pad := float64(size) / 16
	scale := (float64(size) - 2*pad) / max(maxX-minX, maxZ-minZ, 1e-9)
	ox := (float64(size) - (maxX-minX)*scale) / 2
	oz := (float64(size) - (maxZ-minZ)*scale) / 2
	px := func(q [2]float64) [2]float64 {
		return [2]float64{ox + (q[0]-minX)*scale, oz + (q[1]-minZ)*scale}
	}
	thick := max(1, float64(size)/320)
	roadW := 0.0
	for _, st := range l.Stations {
		roadW = max(roadW, 2*st.HalfWidth)
	}
	for i := range n {
		j := (i + 1) % n
		stroke(img, px(centre[i]), px(centre[j]), roadW*scale/2, previewRoad)
	}
	for i := range n {
		j := (i + 1) % n
		stroke(img, px(left[i]), px(left[j]), thick/2, previewEdge)
		stroke(img, px(right[i]), px(right[j]), thick/2, previewEdge)
		if i%2 == 0 {
			stroke(img, px(centre[i]), px(centre[j]), thick/2, previewCentre)
		}
	}
	for _, cp := range l.Checkpoints {
		c, r := vec(cp.Position).sub(vec(cp.Up).scale(cp.HalfExtents[1])), vec(cp.Right)
		a, b := c.sub(r.scale(cp.HalfExtents[0])), c.add(r.scale(cp.HalfExtents[0]))
		col := previewGate
		if cp.Index == 0 {
			col = previewStart
		}
		stroke(img, px([2]float64{a[0], a[2]}), px([2]float64{b[0], b[2]}), thick, col)
	}
	lo, hi := l.MinSpeed, l.TopSpeed
	for i := range n {
		j := (i + 1) % n
		a, b := l.Stations[i].Position, l.Stations[j].Position
		f := 0.0
		if hi > lo {
			f = ((l.Stations[i].Speed+l.Stations[j].Speed)/2 - lo) / (hi - lo)
		}
		stroke(img, px([2]float64{a[0], a[2]}), px([2]float64{b[0], b[2]}), thick*1.5, speedColor(f))
	}
	return img
}

// speedColor runs from blue at 0 through yellow at 0.5 to red at 1.
func speedColor(f float64) color.NRGBA {
	f = min(max(f, 0), 1)
	mix := func(a, b color.NRGBA, t float64) color.NRGBA {
		m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
		return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 0xff}
	}
	blue, yellow, red := color.NRGBA{0x3b, 0x82, 0xf6, 0xff}, color.NRGBA{0xfa, 0xcc, 0x15, 0xff}, color.NRGBA{0xef, 0x44, 0x44, 0xff}
	if f < 0.5 {
		return mix(blue, yellow, f*2)
	}
	return mix(yellow, red, f*2-1)
}

// stroke draws a segment from a to b of half width hw in pixels, as discs stamped every half pixel along it.
func stroke(img *image.NRGBA, a, b [2]float64, hw float64, col color.NRGBA) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	steps := max(1, int(math.Ceil(math.Hypot(dx, dy)*2)))
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		disc(img, a[0]+dx*t, a[1]+dy*t, hw, col)
	}
}

func disc(img *image.NRGBA, cx, cy, r float64, col color.NRGBA) {
	r = max(r, 0.5)
	b := img.Rect
	for y := max(b.Min.Y, int(math.Floor(cy-r))); y <= min(b.Max.Y-1, int(math.Ceil(cy+r))); y++ {
		for x := max(b.Min.X, int(math.Floor(cx-r))); x <= min(b.Max.X-1, int(math.Ceil(cx+r))); x++ {
			if dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy; dx*dx+dy*dy <= r*r {
				img.SetNRGBA(x, y, col)
			}
		}
	}
}
