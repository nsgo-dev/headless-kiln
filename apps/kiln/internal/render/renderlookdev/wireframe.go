package renderlookdev

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

// DefaultWireframeQuadAngleDeg is the default maximum dihedral angle in degrees for hiding paired quad diagonals when WireframeOptions.Quads is enabled.
const DefaultWireframeQuadAngleDeg = 40.0

// WireframeOptions configures DrawWireframe.
type WireframeOptions struct {
	Color           color.RGBA
	FullW, FullH    int             // full frame dimensions before Region crop (0 uses dst.Bounds)
	Region          image.Rectangle // optional sub-rectangle crop offset
	Quads           bool            // hide paired interior diagonals of coplanar/low-dihedral quads
	QuadMaxAngleDeg float64         // max dihedral angle in degrees when Quads is true (<= 0 uses DefaultWireframeQuadAngleDeg)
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
		p        [3]math3d.Vec3 // (screenX, screenY, ndcZ)
		hideMask uint8          // bit 0: p0-p1, bit 1: p1-p2, bit 2: p2-p0
	}
	var tris []screenTri
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	quadAngleDeg := opts.QuadMaxAngleDeg
	if quadAngleDeg <= 0 {
		quadAngleDeg = DefaultWireframeQuadAngleDeg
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
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m, wm := d.PosedMesh(pi)
			mvp := vp.Mul(wm)
			if len(m.Positions) < 3 {
				continue
			}
			triCount := len(m.Indices) / 3
			indexed := len(m.Indices) >= 3
			if !indexed {
				triCount = len(m.Positions) / 3
			}
			var hiddenEdges []uint8
			switch {
			case !opts.Quads:
			case len(m.Faces) > 0:
				hiddenEdges = meshfaces.Inside(&m)
			default:
				hiddenEdges = pairWireframeQuadDiagonals(m, quadAngleDeg)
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
				doubleSided := d.Parts[pi].Material.DoubleSided
				if !opts.Quads {
					// Clip triangle against w >= nearEps (Sutherland-Hodgman yields 3 or 4 vertices).
					poly := clipNearPlane([3]math3d.Vec4{c0, c1, c2}, nearEps)
					if len(poly) < 3 {
						continue
					}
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
					continue
				}

				var triHide uint8
				if ti < len(hiddenEdges) {
					triHide = hiddenEdges[ti]
				}
				poly, edgeHide := clipNearPlaneQuads([3]math3d.Vec4{c0, c1, c2}, triHide, nearEps)
				if len(poly) < 3 {
					continue
				}
				for k := 1; k+1 < len(poly); k++ {
					p0, p1, p2 := toScreen(poly[0]), toScreen(poly[k]), toScreen(poly[k+1])
					area := (p1.X-p0.X)*(p2.Y-p0.Y) - (p1.Y-p0.Y)*(p2.X-p0.X)
					if !doubleSided && area >= 0 {
						continue
					}
					var mask uint8
					if k == 1 {
						if edgeHide[0] {
							mask |= 1
						}
					} else {
						mask |= 1 // internal fan diagonal
					}
					if edgeHide[k] {
						mask |= 2
					}
					if k+2 == len(poly) {
						if edgeHide[k+1] {
							mask |= 4
						}
					} else {
						mask |= 4 // internal fan diagonal
					}
					st := screenTri{p: [3]math3d.Vec3{p0, p1, p2}, hideMask: mask}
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
		if t.hideMask&1 == 0 {
			drawEdge(t.p[0], t.p[1])
		}
		if t.hideMask&2 == 0 {
			drawEdge(t.p[1], t.p[2])
		}
		if t.hideMask&4 == 0 {
			drawEdge(t.p[2], t.p[0])
		}
	}
}

func NodeVisible(n *scene3d.Node) bool {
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

func clipNearPlaneQuads(tri [3]math3d.Vec4, hideMask uint8, eps float32) ([]math3d.Vec4, []bool) {
	if tri[0].W >= eps && tri[1].W >= eps && tri[2].W >= eps {
		return tri[:], []bool{hideMask&1 != 0, hideMask&2 != 0, hideMask&4 != 0}
	}
	var out [4]math3d.Vec4
	var outEdgeHide [4]bool
	n := 0
	for i := range 3 {
		a := tri[i]
		b := tri[(i+1)%3]
		aIn := a.W >= eps
		bIn := b.W >= eps
		origHidden := (hideMask & (1 << i)) != 0
		if aIn {
			out[n] = a
			outEdgeHide[n] = origHidden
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
			if aIn {
				outEdgeHide[n] = false
			} else {
				outEdgeHide[n] = origHidden
			}
			n++
		}
	}
	return out[:n], outEdgeHide[:n]
}

// pairWireframeQuadDiagonals runs Blender-style greedy Tris-to-Quads pairing on m and returns a per-triangle edge bitmask (bit 0 = edge 0-1, bit 1 = edge 1-2, bit 2 = edge 2-0) of interior quad diagonals to hide in -wireframe-quads mode.
func pairWireframeQuadDiagonals(m render3d.Mesh, maxAngleDeg float64) []uint8 {
	if len(m.Positions) < 3 {
		return nil
	}
	indexed := len(m.Indices) >= 3
	triCount := len(m.Positions) / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	hidden := make([]uint8, triCount)
	if maxAngleDeg < 0 {
		maxAngleDeg = 0
	}
	maxAngleRad := (maxAngleDeg + 1e-3) * math.Pi / 180.0
	cosMaxNormal := math.Cos(maxAngleRad)

	type qVert struct{ x, y, z int64 }
	type qEdge struct{ a, b int }
	type triRec struct {
		origIdx int
		raw     [3]int
		weld    [3]int
		normal  [3]float64
	}
	type edgeUse struct {
		tri       int
		localEdge int
		directed  bool
	}

	verts := make(map[qVert]int)
	var pos [][3]float64
	intern := func(p math3d.Vec3) int {
		k := qVert{
			x: int64(math.Round(float64(p.X) * 1e5)),
			y: int64(math.Round(float64(p.Y) * 1e5)),
			z: int64(math.Round(float64(p.Z) * 1e5)),
		}
		if idx, ok := verts[k]; ok {
			return idx
		}
		idx := len(verts)
		verts[k] = idx
		pos = append(pos, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		return idx
	}

	sub := func(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	cross := func(a, b [3]float64) [3]float64 {
		return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	vlen := func(a [3]float64) float64 { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }

	var tris []triRec
	edgeMap := make(map[qEdge][]edgeUse)

	for ti := range triCount {
		var r0, r1, r2 int
		if indexed {
			r0, r1, r2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
		} else {
			r0, r1, r2 = ti*3, ti*3+1, ti*3+2
		}
		if r0 >= len(m.Positions) || r1 >= len(m.Positions) || r2 >= len(m.Positions) {
			continue
		}
		v0, v1, v2 := intern(m.Positions[r0]), intern(m.Positions[r1]), intern(m.Positions[r2])
		if v0 == v1 || v1 == v2 || v2 == v0 {
			continue
		}
		cr := cross(sub(pos[v1], pos[v0]), sub(pos[v2], pos[v0]))
		nl := vlen(cr)
		if nl <= 1e-12 {
			continue
		}
		tIdx := len(tris)
		tris = append(tris, triRec{
			origIdx: ti,
			raw:     [3]int{r0, r1, r2},
			weld:    [3]int{v0, v1, v2},
			normal:  [3]float64{cr[0] / nl, cr[1] / nl, cr[2] / nl},
		})
		wv := [3]int{v0, v1, v2}
		for e := range 3 {
			a, b := wv[e], wv[(e+1)%3]
			ek := qEdge{a, b}
			if b < a {
				ek = qEdge{b, a}
			}
			edgeMap[ek] = append(edgeMap[ek], edgeUse{tri: tIdx, localEdge: e, directed: a < b})
		}
	}

	hasUV := len(m.UVs) == len(m.Positions)
	hasNorm := len(m.Normals) == len(m.Positions)

	type candidate struct {
		triA, triB   int
		edgeA, edgeB int
		dihedral     float64
		shapeErr     float64
	}
	var cands []candidate

	for _, uses := range edgeMap {
		if len(uses) != 2 {
			continue
		}
		u0, u1 := uses[0], uses[1]
		if u0.directed == u1.directed {
			continue
		}
		tA, tB := tris[u0.tri], tris[u1.tri]
		d := dot(tA.normal, tB.normal)
		if d < -1 {
			d = -1
		} else if d > 1 {
			d = 1
		}
		dihedral := math.Acos(d)
		if dihedral > maxAngleRad {
			continue
		}

		eA, eB := u0.localEdge, u1.localEdge
		su, sv := tA.weld[eA], tA.weld[(eA+1)%3]
		oppA, oppB := tA.weld[(eA+2)%3], tB.weld[(eB+2)%3]
		if oppA == oppB {
			continue
		}

		rawAu, rawAv := tA.raw[eA], tA.raw[(eA+1)%3]
		rawBv, rawBu := tB.raw[eB], tB.raw[(eB+1)%3]
		if hasUV {
			du1, dv1 := float64(m.UVs[rawAu].X-m.UVs[rawBu].X), float64(m.UVs[rawAu].Y-m.UVs[rawBu].Y)
			du2, dv2 := float64(m.UVs[rawAv].X-m.UVs[rawBv].X), float64(m.UVs[rawAv].Y-m.UVs[rawBv].Y)
			if du1*du1+dv1*dv1 > 1e-8 || du2*du2+dv2*dv2 > 1e-8 {
				continue
			}
		}
		if hasNorm {
			nd := func(a, b math3d.Vec3) float64 {
				ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
				bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
				la, lb := math.Sqrt(ax*ax+ay*ay+az*az), math.Sqrt(bx*bx+by*by+bz*bz)
				if la <= 1e-12 || lb <= 1e-12 {
					return 1
				}
				return (ax*bx + ay*by + az*bz) / (la * lb)
			}
			if nd(m.Normals[rawAu], m.Normals[rawBu]) < cosMaxNormal || nd(m.Normals[rawAv], m.Normals[rawBv]) < cosMaxNormal {
				continue
			}
		}

		nSum := [3]float64{tA.normal[0] + tB.normal[0], tA.normal[1] + tB.normal[1], tA.normal[2] + tB.normal[2]}
		nSumL := vlen(nSum)
		if nSumL <= 1e-12 {
			continue
		}
		nQuad := [3]float64{nSum[0] / nSumL, nSum[1] / nSumL, nSum[2] / nSumL}
		q := [4][3]float64{pos[su], pos[oppB], pos[sv], pos[oppA]}
		convex := true
		shapeErr := 0.0
		for i := range 4 {
			prev := sub(q[i], q[(i+3)%4])
			next := sub(q[(i+1)%4], q[i])
			lp, ln := vlen(prev), vlen(next)
			if lp <= 1e-12 || ln <= 1e-12 {
				convex = false
				break
			}
			if dot(cross(prev, next), nQuad)/(lp*ln) <= 1e-4 {
				convex = false
				break
			}
			eIn := [3]float64{-prev[0], -prev[1], -prev[2]}
			angle := math.Atan2(vlen(cross(eIn, next)), dot(eIn, next))
			shapeErr += math.Abs(angle - math.Pi/2)
		}
		if !convex {
			continue
		}

		t0, t1, le0, le1 := u0.tri, u1.tri, eA, eB
		if t1 < t0 {
			t0, t1, le0, le1 = t1, t0, le1, le0
		}
		cands = append(cands, candidate{triA: t0, triB: t1, edgeA: le0, edgeB: le1, dihedral: dihedral, shapeErr: shapeErr})
	}

	slices.SortFunc(cands, func(a, b candidate) int {
		if math.Abs(a.dihedral-b.dihedral) > 1e-6 {
			return cmp.Compare(a.dihedral, b.dihedral)
		}
		if math.Abs(a.shapeErr-b.shapeErr) > 1e-6 {
			return cmp.Compare(a.shapeErr, b.shapeErr)
		}
		if a.triA != b.triA {
			return cmp.Compare(a.triA, b.triA)
		}
		return cmp.Compare(a.triB, b.triB)
	})

	used := make([]bool, len(tris))
	for _, c := range cands {
		if used[c.triA] || used[c.triB] {
			continue
		}
		used[c.triA] = true
		used[c.triB] = true
		hidden[tris[c.triA].origIdx] |= 1 << c.edgeA
		hidden[tris[c.triB].origIdx] |= 1 << c.edgeB
	}
	return hidden
}
