package bedrock

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// color is the linear colour of t at barycentric weights w: the corners' colours times the texture.
func (t *Tri) color(tex []*image.NRGBA, w [3]float64) [4]float64 {
	var c [4]float64
	for k := range 3 {
		for ch := range 4 {
			c[ch] += w[k] * t.Color[k][ch]
		}
	}
	if t.Tex >= 0 && t.Tex < len(tex) && tex[t.Tex] != nil {
		img := tex[t.Tex]
		u := w[0]*t.UV[0][0] + w[1]*t.UV[1][0] + w[2]*t.UV[2][0]
		v := w[0]*t.UV[0][1] + w[1]*t.UV[1][1] + w[2]*t.UV[2][1]
		b := img.Bounds()
		px := min(int(math.Floor((u-math.Floor(u))*float64(b.Dx()))), b.Dx()-1)
		py := min(int(math.Floor((v-math.Floor(v))*float64(b.Dy()))), b.Dy()-1)
		s := img.NRGBAAt(b.Min.X+px, b.Min.Y+py)
		c[0] *= srgbToLinear(float64(s.R) / 255)
		c[1] *= srgbToLinear(float64(s.G) / 255)
		c[2] *= srgbToLinear(float64(s.B) / 255)
		c[3] *= float64(s.A) / 255
	}
	return c
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB8(c float64) uint8 {
	c = math.Max(0, math.Min(1, c))
	if c <= 0.0031308 {
		c *= 12.92
	} else {
		c = 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return uint8(math.Round(c * 255))
}

func toNRGBA(c [4]float64) color.NRGBA {
	return color.NRGBA{R: linearToSRGB8(c[0]), G: linearToSRGB8(c[1]), B: linearToSRGB8(c[2]), A: uint8(math.Round(math.Max(0, math.Min(1, c[3])) * 255))}
}

// faceSize is the width and height of face f of a box of the given size, as its texture lies on it.
func faceSize(f int, size Vec3) (float64, float64) {
	switch f {
	case north, south:
		return size[0], size[1]
	case east, west:
		return size[2], size[1]
	}
	return size[0], size[2]
}

// facePoint is the point of face f at (s, r), across and down its texture from the top-left corner in [0, 1]. Side faces read as seen from outside with +Y up, so that unfolded around north they make the skin layout; up continues north upwards and down sits with its top edge at north, as a skin's head and body read.
func facePoint(f int, lo, hi Vec3, s, r float64) Vec3 {
	d := sub(hi, lo)
	switch f {
	case north:
		return Vec3{hi[0] - s*d[0], hi[1] - r*d[1], lo[2]}
	case south:
		return Vec3{lo[0] + s*d[0], hi[1] - r*d[1], hi[2]}
	case east:
		return Vec3{hi[0], hi[1] - r*d[1], hi[2] - s*d[2]}
	case west:
		return Vec3{lo[0], hi[1] - r*d[1], lo[2] + s*d[2]}
	case up:
		return Vec3{hi[0] - s*d[0], hi[1], hi[2] - r*d[2]}
	}
	return Vec3{hi[0] - s*d[0], lo[1], lo[2] + r*d[2]}
}

// boxRegion is where face f of a box of size lies in its box UV layout: x, y, width and height in texels from the layout's corner.
func boxRegion(f int, size Vec3) (x, y, w, h float64) {
	dx, dy, dz := size[0], size[1], size[2]
	switch f {
	case up:
		return dz, 0, dx, dz
	case down:
		return dz + dx, 0, dx, dz
	case east:
		return 0, dz, dz, dy
	case north:
		return dz, dz, dx, dy
	case west:
		return dz + dx, dz, dz, dy
	}
	return 2*dz + dx, dz, dx, dy
}

func texels(v float64) int { return max(1, int(math.Ceil(v-1e-6))) }

// sampler colours a point of face f of a cube.
func (g *geo) sampler(m *Model, b *geoBone, c *geoCube) func(p Vec3, f int) [4]float64 {
	if c.voxe {
		return func(p Vec3, f int) [4]float64 { return b.grid.colorAt(p, f) }
	}
	return func(p Vec3, _ int) [4]float64 {
		best, bd := [4]float64{1, 1, 1, 1}, math.Inf(1)
		for i := range c.src {
			t := &c.src[i]
			w := closestOnTri(p, t.P[0], t.P[1], t.P[2])
			d := sub(baryPoint(&t.P, w), p)
			if dd := dot(d, d); dd < bd {
				best, bd = t.color(m.Textures, w), dd
			}
		}
		return best
	}
}

// texture paints a sprite for every visible face (or, with box UV, every cube, and every poly mesh triangle), packs them into the atlas and points the UVs at them.
func (g *geo) texture(m *Model, o Options) error {
	var sprites []*image.NRGBA
	type slot struct {
		bone, cube, face, tri int
	}
	var slots []slot
	for bi := range g.bones {
		b := &g.bones[bi]
		for ci := range b.cubes {
			c := &b.cubes[ci]
			sample := g.sampler(m, b, c)
			size := sub(c.to, c.from)
			if o.BoxUV {
				img := image.NewNRGBA(image.Rect(0, 0, texels(2*size[2]+2*size[0]), texels(size[2]+size[1])))
				for f := range 6 {
					rx, ry, rw, rh := boxRegion(f, size)
					if rw <= 0 || rh <= 0 {
						continue
					}
					for py := int(math.Floor(ry)); float64(py) < ry+rh && py < img.Rect.Dy(); py++ {
						for px := int(math.Floor(rx)); float64(px) < rx+rw && px < img.Rect.Dx(); px++ {
							s := min(max((float64(px)+0.5-rx)/rw, 0), 1)
							r := min(max((float64(py)+0.5-ry)/rh, 0), 1)
							img.SetNRGBA(px, py, toNRGBA(sample(facePoint(f, c.from, c.to, s, r), f)))
						}
					}
				}
				sprites = append(sprites, img)
				slots = append(slots, slot{bi, ci, -1, -1})
				continue
			}
			for f := range 6 {
				if c.faces[f] == nil {
					continue
				}
				fw, fh := faceSize(f, size)
				var w, h int
				if c.voxe {
					w, h = max(1, int(math.Round(fw/b.grid.cell))), max(1, int(math.Round(fh/b.grid.cell)))
				} else {
					w, h = texels(fw), texels(fh)
				}
				img := image.NewNRGBA(image.Rect(0, 0, w, h))
				for py := range h {
					for px := range w {
						img.SetNRGBA(px, py, toNRGBA(sample(facePoint(f, c.from, c.to, (float64(px)+0.5)/float64(w), (float64(py)+0.5)/float64(h)), f)))
					}
				}
				sprites = append(sprites, img)
				slots = append(slots, slot{bi, ci, f, -1})
			}
		}
		if b.poly != nil {
			for ti := range b.poly.src {
				t := &b.poly.src[ti]
				edge := max(length(sub(t.P[1], t.P[0])), length(sub(t.P[2], t.P[0])), length(sub(t.P[2], t.P[1])))
				n := min(texels(edge), 32)
				img := image.NewNRGBA(image.Rect(0, 0, n, n))
				for py := range n {
					for px := range n {
						u, v := (float64(px)+0.5)/float64(n), (float64(py)+0.5)/float64(n)
						if u+v > 1 {
							u, v = u/(u+v), v/(u+v)
						}
						img.SetNRGBA(px, py, toNRGBA(t.color(m.Textures, [3]float64{1 - u - v, u, v})))
					}
				}
				sprites = append(sprites, img)
				slots = append(slots, slot{bi, -1, -1, ti})
			}
		}
	}
	if len(sprites) == 0 {
		g.atlas = image.NewNRGBA(image.Rect(0, 0, 16, 16))
		g.report.Texture = [2]int{16, 16}
		return nil
	}
	atlas, pos, err := o.Pack(sprites)
	if err != nil {
		return fmt.Errorf("bedrock: texture atlas: %w", err)
	}
	if len(pos) != len(sprites) {
		return fmt.Errorf("bedrock: texture atlas placed %d of %d sprites", len(pos), len(sprites))
	}
	g.atlas = atlas
	g.report.Texture = [2]int{atlas.Rect.Dx(), atlas.Rect.Dy()}
	for i, s := range slots {
		b := &g.bones[s.bone]
		p, sz := pos[i], sprites[i].Rect.Size()
		switch {
		case s.tri >= 0:
			x, y, n := float64(p.X), float64(p.Y), float64(sz.X)
			b.poly.uv[3*s.tri] = [2]float64{x, y}
			b.poly.uv[3*s.tri+1] = [2]float64{x + n, y}
			b.poly.uv[3*s.tri+2] = [2]float64{x, y + n}
		case s.face < 0:
			b.cubes[s.cube].boxUV = [2]float64{float64(p.X), float64(p.Y)}
		default:
			*b.cubes[s.cube].faces[s.face] = uvRect{x: float64(p.X), y: float64(p.Y), w: float64(sz.X), h: float64(sz.Y)}
		}
	}
	return nil
}
