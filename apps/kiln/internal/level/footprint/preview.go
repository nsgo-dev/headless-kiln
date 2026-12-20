package footprint

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/placement"
)

var (
	previewBackground = color.RGBA{0x1c, 0x1f, 0x26, 0xff}
	previewCovered    = color.RGBA{0x2f, 0x7d, 0x52, 0xff}
	previewGridLine   = color.RGBA{0x3c, 0x42, 0x4e, 0xff}
	previewMaskLine   = color.RGBA{0x7f, 0xd6, 0xa0, 0xff}
	previewDoor       = color.RGBA{0xf0, 0x96, 0x3c, 0xff}
	previewPivot      = color.RGBA{0xe8, 0x4c, 0xe8, 0xff}
)

// Preview draws each footprint that is OK, left to right, at px pixels per cell: covered cells in green over the silhouette seen from above (ground contact light, overhangs that cover no cell faint), the cell grid, each door's cell outlined and the cell in front of it filled in orange, and the pivot as a magenta dot. It returns nil when no footprint is OK.
func Preview(results []*Result, px int) *image.RGBA {
	px = max(px, 2)
	var panels []*image.RGBA
	for _, r := range results {
		if r != nil && r.OK {
			panels = append(panels, r.panel(px))
		}
	}
	if len(panels) == 0 {
		return nil
	}
	gap := max(px/2, 1)
	w, h := gap*(len(panels)-1), 0
	for _, p := range panels {
		w += p.Bounds().Dx()
		h = max(h, p.Bounds().Dy())
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0x12
		if i%4 == 3 {
			img.Pix[i] = 0xff
		}
	}
	x := 0
	for _, p := range panels {
		b := p.Bounds()
		for y := range b.Dy() {
			copy(img.Pix[y*img.Stride+x*4:], p.Pix[y*p.Stride:y*p.Stride+b.Dx()*4])
		}
		x += b.Dx() + gap
	}
	return img
}

// panel draws one footprint over the ground it and its silhouette cover, with half a cell of margin.
func (r *Result) panel(px int) *image.RGBA {
	g := r.grid
	minX, minZ, maxX, maxZ := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	grow := func(c placement.Cell) {
		for _, p := range g.Corners(c) {
			minX, maxX = min(minX, p[0]), max(maxX, p[0])
			minZ, maxZ = min(minZ, p[1]), max(maxZ, p[1])
		}
	}
	for c := range r.covered {
		grow(c)
	}
	grow(r.pivot)
	for _, d := range r.doors {
		grow(d[1])
	}
	if r.sprite[0] != nil {
		s := r.sprite[0]
		if r.sprite[1] != nil {
			s = r.sprite[1]
		}
		minX, minZ = min(minX, s.x0), min(minZ, s.z0)
		maxX, maxZ = max(maxX, s.x0+float64(s.w)*s.step), max(maxZ, s.z0+float64(s.h)*s.step)
	} else {
		polys := r.ground
		if r.full != nil {
			polys = r.full
		}
		if x0, z0, x1, z1, ok := polygonBounds(polys); ok {
			minX, minZ, maxX, maxZ = min(minX, x0), min(minZ, z0), max(maxX, x1), max(maxZ, z1)
		}
	}
	margin := g.Cell / 2
	minX, minZ, maxX, maxZ = minX-margin, minZ-margin, maxX+margin, maxZ+margin
	step := g.Cell / float64(px)
	w, h := int(math.Ceil((maxX-minX)/step)), int(math.Ceil((maxZ-minZ)/step))
	ground, full := r.sprite[0], r.sprite[1]
	if ground == nil {
		ground = newRaster(minX, minZ, step, w, h)
		ground.draw(r.ground)
		if r.fill {
			ground.fillHoles()
		}
		if r.full != nil {
			full = newRaster(minX, minZ, step, w, h)
			full.draw(r.full)
			if r.fill {
				full.fillHoles()
			}
		}
	}
	fronts, doorCells := map[placement.Cell]bool{}, map[placement.Cell]bool{}
	for _, d := range r.doors {
		doorCells[d[0]] = true
		if d[1] != d[0] {
			fronts[d[1]] = true
		}
	}
	px0, pz0 := g.Center(r.pivot)
	dot := g.Cell * 0.18
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for j := range h {
		for i := range w {
			x, z := minX+(float64(i)+0.5)*step, minZ+(float64(j)+0.5)*step
			c := g.CellAt(x, z)
			col := previewBackground
			if r.covered[c] {
				col = previewCovered
			}
			if fronts[c] {
				col = mix(col, previewDoor, 0.75)
			}
			switch {
			case ground.at(x, z):
				col = mix(col, color.RGBA{0xf2, 0xf2, 0xf2, 0xff}, 0.5)
			case full != nil && full.at(x, z):
				col = mix(col, color.RGBA{0xf2, 0xf2, 0xf2, 0xff}, 0.18)
			}
			right, down := g.CellAt(x+step, z), g.CellAt(x, z+step)
			if edge := right != c || down != c; edge {
				switch {
				case doorCells[c] || doorCells[right] && right != c || doorCells[down] && down != c:
					col = previewDoor
				case r.covered[c] != r.covered[right] || r.covered[c] != r.covered[down]:
					col = previewMaskLine
				default:
					col = mix(col, previewGridLine, 0.8)
				}
			}
			if math.Hypot(x-px0, z-pz0) <= dot {
				col = previewPivot
			}
			img.SetRGBA(i, j, col)
		}
	}
	return img
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*(1-t) + float64(y)*t)) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
}
