package rig2d

import (
	"image"
	"image/draw"
	"math"
)

// Render draws the parts back to front with the bones posed at world, on a transparent image of the canvas rectangle box enlarged scale times. Each mesh's triangles are skinned as Skin does and textured from the part's pixels, sampled bilinearly with premultiplied alpha; a mesh covers each pixel once, so where its triangles fold over one another the first drawn shows.
func (r *Rig) Render(world []Affine, box image.Rectangle, scale int) *image.NRGBA {
	k := float64(scale)
	out := image.NewNRGBA(image.Rect(0, 0, box.Dx()*scale, box.Dy()*scale))
	covered := make([]bool, out.Rect.Dx()*out.Rect.Dy())
	for mi, pos := range r.Skin(world) {
		m := r.Meshes[mi]
		clear(covered)
		to := func(v Vec) Vec { return Vec{(v[0] - float64(box.Min.X)) * k, (v[1] - float64(box.Min.Y)) * k} }
		for _, t := range m.Triangles {
			a, b, c := to(pos[t[0]]), to(pos[t[1]]), to(pos[t[2]])
			ua, ub, uc := m.Vertices[t[0]], m.Vertices[t[1]], m.Vertices[t[2]]
			area := cross(a, b, c)
			if math.Abs(area) < 1e-12 {
				continue
			}
			rect := image.Rect(int(math.Floor(min(a[0], b[0], c[0]))), int(math.Floor(min(a[1], b[1], c[1]))), int(math.Ceil(max(a[0], b[0], c[0]))), int(math.Ceil(max(a[1], b[1], c[1])))).Intersect(out.Rect)
			for y := rect.Min.Y; y < rect.Max.Y; y++ {
				for x := rect.Min.X; x < rect.Max.X; x++ {
					i := y*out.Rect.Dx() + x
					if covered[i] {
						continue
					}
					p := Vec{float64(x) + 0.5, float64(y) + 0.5}
					wa, wb, wc := cross(b, c, p)/area, cross(c, a, p)/area, cross(a, b, p)/area
					if wa < -1e-9 || wb < -1e-9 || wc < -1e-9 {
						continue
					}
					covered[i] = true
					u := wa*ua[0] + wb*ub[0] + wc*uc[0] - float64(m.Rect[0])
					v := wa*ua[1] + wb*ub[1] + wc*uc[1] - float64(m.Rect[1])
					over(out, x, y, bilinear(m.Image, u, v))
				}
			}
		}
	}
	return out
}

// bilinear samples img at (u, v) pixels from its top left, premultiplied, transparent outside it.
func bilinear(img *image.NRGBA, u, v float64) [4]float64 {
	u, v = u-0.5, v-0.5
	x0, y0 := int(math.Floor(u)), int(math.Floor(v))
	fx, fy := u-float64(x0), v-float64(y0)
	var s [4]float64
	for _, c := range [4]struct {
		x, y int
		w    float64
	}{{x0, y0, (1 - fx) * (1 - fy)}, {x0 + 1, y0, fx * (1 - fy)}, {x0, y0 + 1, (1 - fx) * fy}, {x0 + 1, y0 + 1, fx * fy}} {
		if c.w == 0 || !image.Pt(c.x, c.y).In(img.Rect) {
			continue
		}
		p := img.Pix[img.PixOffset(c.x, c.y):]
		a := float64(p[3]) / 255 * c.w
		s[0] += float64(p[0]) * a
		s[1] += float64(p[1]) * a
		s[2] += float64(p[2]) * a
		s[3] += a
	}
	return s
}

// over composites a premultiplied colour (channels 0-255 times alpha, alpha 0-1) over the pixel.
func over(img *image.NRGBA, x, y int, c [4]float64) {
	if c[3] <= 0 {
		return
	}
	p := img.Pix[img.PixOffset(x, y):]
	da := float64(p[3]) / 255
	a := c[3] + da*(1-c[3])
	for ch := range 3 {
		p[ch] = uint8(math.Round(min(255, (c[ch]+float64(p[ch])*da*(1-c[3]))/a)))
	}
	p[3] = uint8(math.Round(a * 255))
}

// Bounds is the canvas rectangle, in whole pixels with a pixel to spare, that holds every mesh vertex at every pose of world.
func (r *Rig) Bounds(world [][]Affine) image.Rectangle {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, w := range world {
		for _, pos := range r.Skin(w) {
			for _, v := range pos {
				x0, y0, x1, y1 = min(x0, v[0]), min(y0, v[1]), max(x1, v[0]), max(y1, v[1])
			}
		}
	}
	return image.Rect(int(math.Floor(x0))-1, int(math.Floor(y0))-1, int(math.Ceil(x1))+1, int(math.Ceil(y1))+1)
}

// Sheet renders every key of a, enlarged scale times, side by side in one row of equal cells, each the canvas rectangle Bounds finds for the whole clip, and returns it with that rectangle: the skeleton's origin, the root's setup head, sits at the same place in every cell.
func (r *Rig) Sheet(a *Animation, scale int) (*image.NRGBA, image.Rectangle) {
	world := r.World(a)
	box := r.Bounds(world)
	cw, ch := box.Dx()*scale, box.Dy()*scale
	sheet := image.NewNRGBA(image.Rect(0, 0, cw*len(world), ch))
	for k, w := range world {
		draw.Draw(sheet, image.Rect(k*cw, 0, (k+1)*cw, ch), r.Render(w, box, scale), image.Point{}, draw.Src)
	}
	return sheet, box
}
