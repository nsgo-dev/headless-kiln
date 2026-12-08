package render

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// DefaultWireframeColor is the default colour of -wireframe edges (crisp dark slate).
var DefaultWireframeColor = color.RGBA{R: 20, G: 24, B: 32, A: 255}

// ApplyClayOverride temporarily replaces every drawable part's material in b with a uniform neutral matte grey PBR material while preserving lights, shadows, normals, the normal map (NormalTexture and NormalScale, so baked surface detail still shades), DoubleSided and CullFront.
// Call the returned restore function when done (Session.Close calls it automatically).
func ApplyClayOverride(b *scenemodel.Built) (restore func()) {
	if b == nil {
		return func() {}
	}
	type savedPart struct {
		d   *scenemodel.Drawable
		idx int
		mat scenemodel.Material
		mid uint32
		vc  []math3d.Vec4
	}
	var saved []savedPart
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			saved = append(saved, savedPart{
				d: d, idx: i, mat: p.Material, mid: p.MaterialID, vc: p.VertexColors,
			})
			var mid uint32
			if p.Material.DoubleSided {
				mid |= 1
			}
			if p.Material.CullFront {
				mid |= 2
			}
			p.Material = scenemodel.Material{
				BaseColor:   math3d.Vec4{X: 0.45, Y: 0.45, Z: 0.45, W: 1},
				Roughness:   0.85,
				Metallic:    0,
				AlphaMode:   render3d.AlphaOpaque,
				DoubleSided: p.Material.DoubleSided,
				CullFront:   p.Material.CullFront,
				// A normal map is surface shape, not colour, so clay keeps it: a sculpt's baked detail shows.
				NormalTexture: p.Material.NormalTexture,
				NormalScale:   p.Material.NormalScale,
			}
			p.MaterialID = mid
			p.VertexColors = nil
		}
	}
	return func() {
		for _, sp := range saved {
			p := &sp.d.Parts[sp.idx]
			p.Material = sp.mat
			p.MaterialID = sp.mid
			p.VertexColors = sp.vc
		}
	}
}

// WireframeOptions configures DrawWireframe.
type WireframeOptions struct {
	Color        color.RGBA
	FullW, FullH int             // full frame dimensions before Region crop (0 uses dst.Bounds)
	Region       image.Rectangle // optional sub-rectangle crop offset
}

// DrawWireframe draws depth-tested 1 px non-anti-aliased triangle edges of every visible drawable in b onto dst (*image.RGBA or *image.RGBA64) in pure deterministic software rasterisation.
func DrawWireframe(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, opts WireframeOptions) {
	if dst == nil || b == nil || cam == nil {
		return
	}
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	fullW, fullH := opts.FullW, opts.FullH
	if fullW <= 0 || fullH <= 0 {
		fullW, fullH = w, h
	}
	offX, offY := float32(opts.Region.Min.X), float32(opts.Region.Min.Y)
	col := opts.Color
	if col.A == 0 {
		col = DefaultWireframeColor
	}

	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)

	// Collect projected screen triangles (clip-space near-plane clipped).
	type screenTri struct {
		p [3]math3d.Vec3 // (screenX, screenY, ndcZ)
	}
	var tris []screenTri
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	toScreen := func(c math3d.Vec4) math3d.Vec3 {
		invW := 1 / c.W
		return math3d.Vec3{
			X: (c.X*invW+1)*0.5*fw - offX,
			Y: (1-c.Y*invW)*0.5*fh - offY,
			Z: c.Z * invW,
		}
	}

	const nearEps = float32(1e-4)
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		mvp := vp.Mul(wm)
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			triCount := len(m.Indices) / 3
			indexed := len(m.Indices) >= 3
			if !indexed {
				triCount = len(m.Positions) / 3
			}
			for ti := range triCount {
				var i0, i1, i2 uint32
				if indexed {
					i0, i1, i2 = m.Indices[ti*3], m.Indices[ti*3+1], m.Indices[ti*3+2]
				} else {
					i0, i1, i2 = uint32(ti*3), uint32(ti*3+1), uint32(ti*3+2)
				}
				if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
					continue
				}
				c0 := mvp.MulVec4(m.Positions[i0].Vec4(1))
				c1 := mvp.MulVec4(m.Positions[i1].Vec4(1))
				c2 := mvp.MulVec4(m.Positions[i2].Vec4(1))
				// Quick reject if all behind near plane.
				if c0.W <= nearEps && c1.W <= nearEps && c2.W <= nearEps {
					continue
				}
				// Clip triangle against w >= nearEps (Sutherland-Hodgman yields 3 or 4 vertices).
				poly := clipNearPlane([3]math3d.Vec4{c0, c1, c2}, nearEps)
				if len(poly) < 3 {
					continue
				}
				doubleSided := d.Parts[pi].Material.DoubleSided
				for k := 1; k+1 < len(poly); k++ {
					p0, p1, p2 := toScreen(poly[0]), toScreen(poly[k]), toScreen(poly[k+1])
					// Back-face cull single-sided triangles in screen space (Y-down: CCW in NDC -> negative signed area).
					area := (p1.X-p0.X)*(p2.Y-p0.Y) - (p1.Y-p0.Y)*(p2.X-p0.X)
					if !doubleSided && area >= 0 {
						continue
					}
					st := screenTri{p: [3]math3d.Vec3{p0, p1, p2}}
					// Rasterize depth into zbuf.
					rasterizeDepth(zbuf, w, h, p0, p1, p2)
					tris = append(tris, st)
				}
			}
		}
	}

	// Draw depth-tested 1 px edges with small depth bias so front-surface edges beat their own face without leaking back faces.
	const zBias = float32(5e-4)
	var rgba *image.RGBA
	var rgba64 *image.RGBA64
	switch im := dst.(type) {
	case *image.RGBA:
		rgba = im
	case *image.RGBA64:
		rgba64 = im
	default:
		return
	}
	setPx := func(x, y int) {
		if rgba != nil {
			off := rgba.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
			rgba.Pix[off+0], rgba.Pix[off+1], rgba.Pix[off+2], rgba.Pix[off+3] = col.R, col.G, col.B, col.A
			return
		}
		off := rgba64.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
		r := uint16(col.R) * 257
		g := uint16(col.G) * 257
		bl := uint16(col.B) * 257
		a := uint16(col.A) * 257
		rgba64.Pix[off+0], rgba64.Pix[off+1] = uint8(r>>8), uint8(r)
		rgba64.Pix[off+2], rgba64.Pix[off+3] = uint8(g>>8), uint8(g)
		rgba64.Pix[off+4], rgba64.Pix[off+5] = uint8(bl>>8), uint8(bl)
		rgba64.Pix[off+6], rgba64.Pix[off+7] = uint8(a>>8), uint8(a)
	}

	drawEdge := func(a, b math3d.Vec3) {
		x0, y0, z0, x1, y1, z1, ok := clipEdge3D(a.X, a.Y, a.Z, b.X, b.Y, b.Z, w, h)
		if !ok {
			return
		}
		ix0, iy0 := int(math.Round(float64(x0))), int(math.Round(float64(y0)))
		ix1, iy1 := int(math.Round(float64(x1))), int(math.Round(float64(y1)))
		dx := ix1 - ix0
		sx := 1
		if dx < 0 {
			dx, sx = -dx, -1
		}
		dy := iy1 - iy0
		sy := 1
		if dy < 0 {
			dy, sy = -dy, -1
		}
		steps := max(dx, dy)
		err := dx - dy
		x, y := ix0, iy0
		for step := 0; ; step++ {
			if x >= 0 && x < w && y >= 0 && y < h {
				var t float32
				if steps > 0 {
					t = float32(step) / float32(steps)
				}
				z := z0 + (z1-z0)*t
				if z >= 0 && z <= 1 && z <= zbuf[y*w+x]+zBias {
					setPx(x, y)
				}
			}
			if x == ix1 && y == iy1 {
				break
			}
			e2 := 2 * err
			if e2 > -dy {
				err -= dy
				x += sx
			}
			if e2 < dx {
				err += dx
				y += sy
			}
		}
	}

	for _, t := range tris {
		drawEdge(t.p[0], t.p[1])
		drawEdge(t.p[1], t.p[2])
		drawEdge(t.p[2], t.p[0])
	}
}

func nodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func clipNearPlane(tri [3]math3d.Vec4, eps float32) []math3d.Vec4 {
	var out [4]math3d.Vec4
	n := 0
	for i := range 3 {
		a := tri[i]
		b := tri[(i+1)%3]
		aIn := a.W >= eps
		bIn := b.W >= eps
		if aIn {
			out[n] = a
			n++
		}
		if aIn != bIn {
			t := (eps - a.W) / (b.W - a.W)
			out[n] = math3d.Vec4{
				X: a.X + (b.X-a.X)*t,
				Y: a.Y + (b.Y-a.Y)*t,
				Z: a.Z + (b.Z-a.Z)*t,
				W: eps,
			}
			n++
		}
	}
	return out[:n]
}

func rasterizeDepth(zbuf []float32, w, h int, a, b, c math3d.Vec3) {
	area := (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
	if math.Abs(float64(area)) < 1e-4 {
		return
	}
	minX := max(0, int(math.Floor(float64(min(a.X, min(b.X, c.X))))))
	maxX := min(w-1, int(math.Ceil(float64(max(a.X, max(b.X, c.X))))))
	minY := max(0, int(math.Floor(float64(min(a.Y, min(b.Y, c.Y))))))
	maxY := min(h-1, int(math.Ceil(float64(max(a.Y, max(b.Y, c.Y))))))
	if minX > maxX || minY > maxY {
		return
	}
	invArea := 1 / area
	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		row := y * w
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := ((b.X-px)*(c.Y-py) - (b.Y-py)*(c.X-px)) * invArea
			if w0 < -1e-4 {
				continue
			}
			w1 := ((c.X-px)*(a.Y-py) - (c.Y-py)*(a.X-px)) * invArea
			if w1 < -1e-4 {
				continue
			}
			w2 := 1 - w0 - w1
			if w2 < -1e-4 {
				continue
			}
			z := w0*a.Z + w1*b.Z + w2*c.Z
			if z >= 0 && z <= 1 && z < zbuf[row+x] {
				zbuf[row+x] = z
			}
		}
	}
}

func clipEdge3D(x0, y0, z0, x1, y1, z1 float32, w, h int) (float32, float32, float32, float32, float32, float32, bool) {
	xmin, ymin := float32(0), float32(0)
	xmax, ymax := float32(w-1), float32(h-1)
	t0, t1 := float32(0), float32(1)
	dx, dy := x1-x0, y1-y0
	clip := func(p, q float32) bool {
		if p == 0 {
			return q >= 0
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return false
			}
			if r < t1 {
				t1 = r
			}
		}
		return true
	}
	if !clip(-dx, x0-xmin) || !clip(dx, xmax-x0) || !clip(-dy, y0-ymin) || !clip(dy, ymax-y0) {
		return 0, 0, 0, 0, 0, 0, false
	}
	nx0, ny0, nz0 := x0+dx*t0, y0+dy*t0, z0+(z1-z0)*t0
	nx1, ny1, nz1 := x0+dx*t1, y0+dy*t1, z0+(z1-z0)*t1
	return nx0, ny0, nz0, nx1, ny1, nz1, true
}
