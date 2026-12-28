package renderlookdev

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// RenderFaceOrientation software-rasterises b through cam with front faces shaded blue and back faces shaded red.
func RenderFaceOrientation(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) (*image.RGBA, bool) {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := rendercore.Rgba8(rendercore.ClearColor)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return out, true
	}
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	toScreen := func(c math3d.Vec4) math3d.Vec3 {
		invW := 1 / c.W
		return math3d.Vec3{
			X: (c.X*invW+1)*0.5*fw - offX,
			Y: (1-c.Y*invW)*0.5*fh - offY,
			Z: c.Z * invW,
		}
	}

	const nearEps = float32(1e-4)
	drewAny := false
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m, wm := d.PosedMesh(pi)
			mvp := vp.Mul(wm)
			// Joints that mirror a skinned part reverse its posed winding, which the rasterizer undoes by drawing it with clockwise front faces; the overlay undoes it too, so that only faces whose normals point inward show as back faces.
			skinMirrored := d.PartMirrored(pi) != (wm.Mat3().Det() < 0)
			if len(m.Positions) < 3 {
				continue
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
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
				wp0 := wm.TransformPoint(m.Positions[i0])
				wp1 := wm.TransformPoint(m.Positions[i1])
				wp2 := wm.TransformPoint(m.Positions[i2])
				faceN, ok := TriNormal(wp0, wp1, wp2)
				if !ok {
					continue
				}
				faceN = faceN.Norm()
				viewDir := cam.Pos.Sub(wp0).Norm()
				shade := float32(0.42 + 0.58*math.Abs(float64(faceN.Dot(viewDir))))

				c0 := mvp.MulVec4(m.Positions[i0].Vec4(1))
				c1 := mvp.MulVec4(m.Positions[i1].Vec4(1))
				c2 := mvp.MulVec4(m.Positions[i2].Vec4(1))
				if c0.W <= nearEps && c1.W <= nearEps && c2.W <= nearEps {
					continue
				}
				poly := clipNearPlane([3]math3d.Vec4{c0, c1, c2}, nearEps)
				if len(poly) < 3 {
					continue
				}
				for k := 1; k+1 < len(poly); k++ {
					p0, p1, p2 := toScreen(poly[0]), toScreen(poly[k]), toScreen(poly[k+1])
					area := (p1.X-p0.X)*(p2.Y-p0.Y) - (p1.Y-p0.Y)*(p2.X-p0.X)
					if math.Abs(float64(area)) < 1e-4 {
						continue
					}
					// In screen space (Y-down), CCW front-facing triangles in NDC have negative signed area.
					front := (area < 0) != skinMirrored
					var base [3]float32
					if front {
						base = [3]float32{45, 115, 240} // front-facing blue
					} else {
						base = [3]float32{240, 48, 48} // back-facing red
					}
					col := color.RGBA{
						R: uint8(min(255, int(math.Round(float64(base[0]*shade))))),
						G: uint8(min(255, int(math.Round(float64(base[1]*shade))))),
						B: uint8(min(255, int(math.Round(float64(base[2]*shade))))),
						A: 255,
					}
					if rasterizeColor(out, zbuf, w, h, p0, p1, p2, col) {
						drewAny = true
					}
				}
			}
		}
	}
	return out, !drewAny
}

func rasterizeColor(dst *image.RGBA, zbuf []float32, w, h int, a, b, c math3d.Vec3, col color.RGBA) bool {
	area := (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
	if math.Abs(float64(area)) < 1e-4 {
		return false
	}
	minX := max(0, int(math.Floor(float64(min(a.X, min(b.X, c.X))))))
	maxX := min(w-1, int(math.Ceil(float64(max(a.X, max(b.X, c.X))))))
	minY := max(0, int(math.Floor(float64(min(a.Y, min(b.Y, c.Y))))))
	maxY := min(h-1, int(math.Ceil(float64(max(a.Y, max(b.Y, c.Y))))))
	if minX > maxX || minY > maxY {
		return false
	}
	invArea := 1 / area
	drew := false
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
				off := dst.PixOffset(x, y)
				dst.Pix[off+0], dst.Pix[off+1], dst.Pix[off+2], dst.Pix[off+3] = col.R, col.G, col.B, col.A
				drew = true
			}
		}
	}
	return drew
}

// DrawDebugOverlays draws optional depth-tested floor grid + world axes (grid) and per-object world AABB boxes (bounds) onto dst (*image.RGBA or *image.RGBA64).
func DrawDebugOverlays(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, grid, boundsOverlay bool) {
	if dst == nil || b == nil || cam == nil || (!grid && !boundsOverlay) {
		return
	}
	imB := dst.Bounds()
	w, h := imB.Dx(), imB.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	if fullW <= 0 || fullH <= 0 {
		fullW, fullH = w, h
	}
	zbuf := buildSceneDepthBuffer(b, cam, fullW, fullH, region, w, h)
	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)

	drawWorldSeg := func(a, end math3d.Vec3, col color.RGBA, depthTest bool) {
		ca := vp.MulVec4(a.Vec4(1))
		cb := vp.MulVec4(end.Vec4(1))
		const nearEps = float32(1e-4)
		if ca.W <= nearEps && cb.W <= nearEps {
			return
		}
		if ca.W < nearEps {
			t := (nearEps - ca.W) / (cb.W - ca.W)
			ca = math3d.Vec4{X: ca.X + (cb.X-ca.X)*t, Y: ca.Y + (cb.Y-ca.Y)*t, Z: ca.Z + (cb.Z-ca.Z)*t, W: nearEps}
		} else if cb.W < nearEps {
			t := (nearEps - cb.W) / (ca.W - cb.W)
			cb = math3d.Vec4{X: cb.X + (ca.X-cb.X)*t, Y: cb.Y + (ca.Y-cb.Y)*t, Z: cb.Z + (ca.Z-cb.Z)*t, W: nearEps}
		}
		sa := math3d.Vec3{X: (ca.X/ca.W+1)*0.5*fw - offX, Y: (1-ca.Y/ca.W)*0.5*fh - offY, Z: ca.Z / ca.W}
		sb := math3d.Vec3{X: (cb.X/cb.W+1)*0.5*fw - offX, Y: (1-cb.Y/cb.W)*0.5*fh - offY, Z: cb.Z / cb.W}
		drawDepthEdge(dst, zbuf, w, h, sa, sb, col, depthTest)
	}

	if grid {
		ext := 5
		if wb, ok := b.WorldBounds(); ok {
			maxH := int(math.Ceil(float64(max(
				max(math.Abs(float64(wb.Min.X)), math.Abs(float64(wb.Max.X))),
				max(math.Abs(float64(wb.Min.Z)), math.Abs(float64(wb.Max.Z))),
			)))) + 1
			ext = max(3, min(10, maxH))
		}
		gridCol := color.RGBA{R: 110, G: 118, B: 132, A: 255}
		for i := -ext; i <= ext; i++ {
			if i == 0 {
				continue
			}
			fi, fe := float32(i), float32(ext)
			drawWorldSeg(math3d.Vec3{X: fi, Z: -fe}, math3d.Vec3{X: fi, Z: fe}, gridCol, true)
			drawWorldSeg(math3d.Vec3{X: -fe, Z: fi}, math3d.Vec3{X: fe, Z: fi}, gridCol, true)
		}
		// World axes through origin: X red, Y green, Z blue.
		fe := float32(ext)
		drawWorldSeg(math3d.Vec3{X: -fe}, math3d.Vec3{X: fe}, color.RGBA{R: 230, G: 65, B: 65, A: 255}, true)
		drawWorldSeg(math3d.Vec3{Y: 0}, math3d.Vec3{Y: min(fe, 4)}, color.RGBA{R: 65, G: 220, B: 85, A: 255}, true)
		drawWorldSeg(math3d.Vec3{Z: -fe}, math3d.Vec3{Z: fe}, color.RGBA{R: 65, G: 130, B: 245, A: 255}, true)
	}

	if boundsOverlay {
		boxCol := color.RGBA{R: 255, G: 185, B: 45, A: 255}
		edges := [12][2]int{
			{0, 1}, {1, 3}, {3, 2}, {2, 0},
			{4, 5}, {5, 7}, {7, 6}, {6, 4},
			{0, 4}, {1, 5}, {2, 6}, {3, 7},
		}
		for _, d := range b.Drawables {
			if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeVisible(d.Node) {
				continue
			}
			var box math3d.AABB
			have := false
			for pi := range d.Parts {
				m, wm := d.PosedMesh(pi)
				if pb := m.Bounds(); !pb.Empty() {
					tb := pb.Transform(wm)
					if !have {
						box, have = tb, true
					} else {
						box = box.Union(tb)
					}
				}
			}
			if !have {
				continue
			}
			corners := [8]math3d.Vec3{
				{X: box.Min.X, Y: box.Min.Y, Z: box.Min.Z},
				{X: box.Max.X, Y: box.Min.Y, Z: box.Min.Z},
				{X: box.Min.X, Y: box.Max.Y, Z: box.Min.Z},
				{X: box.Max.X, Y: box.Max.Y, Z: box.Min.Z},
				{X: box.Min.X, Y: box.Min.Y, Z: box.Max.Z},
				{X: box.Max.X, Y: box.Min.Y, Z: box.Max.Z},
				{X: box.Min.X, Y: box.Max.Y, Z: box.Max.Z},
				{X: box.Max.X, Y: box.Max.Y, Z: box.Max.Z},
			}
			for _, e := range edges {
				drawWorldSeg(corners[e[0]], corners[e[1]], boxCol, false)
			}
		}
	}
}

func buildSceneDepthBuffer(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, w, h int) []float32 {
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}
	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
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
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m, wm := d.PosedMesh(pi)
			mvp := vp.Mul(wm)
			if len(m.Positions) < 3 {
				continue
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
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
				if c0.W <= nearEps && c1.W <= nearEps && c2.W <= nearEps {
					continue
				}
				poly := clipNearPlane([3]math3d.Vec4{c0, c1, c2}, nearEps)
				for k := 1; k+1 < len(poly); k++ {
					rasterizeDepth(zbuf, w, h, toScreen(poly[0]), toScreen(poly[k]), toScreen(poly[k+1]))
				}
			}
		}
	}
	return zbuf
}

func drawDepthEdge(dst image.Image, zbuf []float32, w, h int, a, b math3d.Vec3, col color.RGBA, depthTest bool) {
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
	bounds := dst.Bounds()
	const zBias = float32(1e-3)
	for step := 0; ; step++ {
		if x >= 0 && x < w && y >= 0 && y < h {
			var t float32
			if steps > 0 {
				t = float32(step) / float32(steps)
			}
			z := z0 + (z1-z0)*t
			if !depthTest || (z >= 0 && z <= 1 && z <= zbuf[y*w+x]+zBias) {
				switch im := dst.(type) {
				case *image.RGBA:
					off := im.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
					im.Pix[off+0], im.Pix[off+1], im.Pix[off+2], im.Pix[off+3] = col.R, col.G, col.B, col.A
				case *image.RGBA64:
					off := im.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
					r, g, bl := uint16(col.R)*257, uint16(col.G)*257, uint16(col.B)*257
					im.Pix[off+0], im.Pix[off+1] = uint8(r>>8), uint8(r)
					im.Pix[off+2], im.Pix[off+3] = uint8(g>>8), uint8(g)
					im.Pix[off+4], im.Pix[off+5] = uint8(bl>>8), uint8(bl)
					im.Pix[off+6], im.Pix[off+7] = 0xff, 0xff
				}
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
