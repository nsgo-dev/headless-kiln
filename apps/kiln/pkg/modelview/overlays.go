package modelview

import (
	"encoding/binary"
	"image"
	"math"
	"sort"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type lineVertex struct {
	Pos   [3]float32
	Color [4]float32
}

const lineVertexStride = 7 * 4

func encodeLineVertices(verts []lineVertex) []byte {
	if len(verts) == 0 {
		return nil
	}
	out := make([]byte, len(verts)*lineVertexStride)
	off := 0
	for _, v := range verts {
		binary.LittleEndian.PutUint32(out[off+0:], math.Float32bits(v.Pos[0]))
		binary.LittleEndian.PutUint32(out[off+4:], math.Float32bits(v.Pos[1]))
		binary.LittleEndian.PutUint32(out[off+8:], math.Float32bits(v.Pos[2]))
		binary.LittleEndian.PutUint32(out[off+12:], math.Float32bits(v.Color[0]))
		binary.LittleEndian.PutUint32(out[off+16:], math.Float32bits(v.Color[1]))
		binary.LittleEndian.PutUint32(out[off+20:], math.Float32bits(v.Color[2]))
		binary.LittleEndian.PutUint32(out[off+24:], math.Float32bits(v.Color[3]))
		off += lineVertexStride
	}
	return out
}

// applyClayOverride temporarily replaces every drawable part's material with a
// neutral matte clay PBR material while preserving normal maps and culling flags.
func applyClayOverride(b *scenemodel.Built) (restore func()) {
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
				BaseColor:     math3d.Vec4{X: 0.45, Y: 0.45, Z: 0.45, W: 1},
				Roughness:     0.85,
				Metallic:      0,
				AlphaMode:     render3d.AlphaOpaque,
				DoubleSided:   p.Material.DoubleSided,
				CullFront:     p.Material.CullFront,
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

// buildGridVertices generates a ground XZ reference grid at Y=0 sized to bounds.
func buildGridVertices(bounds math3d.AABB, hasBounds bool) []lineVertex {
	radius := 2.0
	cx, cz := 0.0, 0.0
	if hasBounds {
		sz := bounds.Size()
		c := bounds.Center()
		r := 0.5 * math.Sqrt(float64(sz.X*sz.X+sz.Y*sz.Y+sz.Z*sz.Z))
		if r > 0.05 && !math.IsNaN(r) && !math.IsInf(r, 0) {
			radius = r
		}
		if !math.IsNaN(float64(c.X)) && !math.IsInf(float64(c.X), 0) {
			cx = float64(c.X)
		}
		if !math.IsNaN(float64(c.Z)) && !math.IsInf(float64(c.Z), 0) {
			cz = float64(c.Z)
		}
	}

	step := niceGridStep(radius * 0.25)
	halfCells := 10
	halfExtent := float64(halfCells) * step
	for halfExtent < radius*2.0 && halfCells < 20 {
		halfCells += 2
		halfExtent = float64(halfCells) * step
	}

	originX := math.Round(cx/step) * step
	originZ := math.Round(cz/step) * step

	minorCol := [4]float32{0.44, 0.48, 0.56, 0.28}
	majorCol := [4]float32{0.56, 0.62, 0.72, 0.48}
	axisXCol := [4]float32{0.80, 0.34, 0.36, 0.72}
	axisZCol := [4]float32{0.34, 0.54, 0.85, 0.72}

	verts := make([]lineVertex, 0, (halfCells*2+1)*4)
	minX, maxX := float32(originX-halfExtent), float32(originX+halfExtent)
	minZ, maxZ := float32(originZ-halfExtent), float32(originZ+halfExtent)
	const y = float32(0)

	for i := -halfCells; i <= halfCells; i++ {
		z := originZ + float64(i)*step
		col := minorCol
		if math.Abs(z) < step*1e-3 {
			col = axisXCol
		} else if i%5 == 0 {
			col = majorCol
		}
		zf := float32(z)
		verts = append(verts,
			lineVertex{Pos: [3]float32{minX, y, zf}, Color: col},
			lineVertex{Pos: [3]float32{maxX, y, zf}, Color: col},
		)

		x := originX + float64(i)*step
		col = minorCol
		if math.Abs(x) < step*1e-3 {
			col = axisZCol
		} else if i%5 == 0 {
			col = majorCol
		}
		xf := float32(x)
		verts = append(verts,
			lineVertex{Pos: [3]float32{xf, y, minZ}, Color: col},
			lineVertex{Pos: [3]float32{xf, y, maxZ}, Color: col},
		)
	}
	return verts
}

func niceGridStep(raw float64) float64 {
	if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 0.5
	}
	exp := math.Floor(math.Log10(raw))
	base := math.Pow(10, exp)
	frac := raw / base
	switch {
	case frac <= 1.5:
		return base
	case frac <= 3.5:
		return 2 * base
	case frac <= 7.5:
		return 5 * base
	default:
		return 10 * base
	}
}

// buildWireframeVertices collects world-space triangle edges for all visible drawables in b.
func buildWireframeVertices(b *scenemodel.Built) []lineVertex {
	if b == nil {
		return nil
	}
	wireCol := [4]float32{0.10, 0.12, 0.16, 0.85}
	var verts []lineVertex
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !d.Node.EffectiveVisible() {
			continue
		}
		world := d.Node.WorldMatrix()
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			nPos := len(m.Positions)
			if nPos < 3 {
				continue
			}
			worldPos := make([]math3d.Vec3, nPos)
			for i, p := range m.Positions {
				worldPos[i] = world.TransformPoint(p)
			}
			if len(m.Indices) >= 3 {
				for i := 0; i+2 < len(m.Indices); i += 3 {
					i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
					if i0 >= nPos || i1 >= nPos || i2 >= nPos {
						continue
					}
					verts = appendTriEdges(verts, worldPos[i0], worldPos[i1], worldPos[i2], wireCol)
				}
			} else {
				for i := 0; i+2 < nPos; i += 3 {
					verts = appendTriEdges(verts, worldPos[i], worldPos[i+1], worldPos[i+2], wireCol)
				}
			}
		}
	}
	return verts
}

func appendTriEdges(dst []lineVertex, a, b, c math3d.Vec3, col [4]float32) []lineVertex {
	va := lineVertex{Pos: [3]float32{a.X, a.Y, a.Z}, Color: col}
	vb := lineVertex{Pos: [3]float32{b.X, b.Y, b.Z}, Color: col}
	vc := lineVertex{Pos: [3]float32{c.X, c.Y, c.Z}, Color: col}
	return append(dst, va, vb, vb, vc, vc, va)
}

func appendBoxEdges(dst []lineVertex, box math3d.AABB, col [4]float32) []lineVertex {
	lo, hi := box.Min, box.Max
	if lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z {
		return dst
	}
	c := [8]math3d.Vec3{
		{X: lo.X, Y: lo.Y, Z: lo.Z},
		{X: hi.X, Y: lo.Y, Z: lo.Z},
		{X: hi.X, Y: hi.Y, Z: lo.Z},
		{X: lo.X, Y: hi.Y, Z: lo.Z},
		{X: lo.X, Y: lo.Y, Z: hi.Z},
		{X: hi.X, Y: lo.Y, Z: hi.Z},
		{X: hi.X, Y: hi.Y, Z: hi.Z},
		{X: lo.X, Y: hi.Y, Z: hi.Z},
	}
	edges := [12][2]int{
		{0, 1}, {1, 2}, {2, 3}, {3, 0},
		{4, 5}, {5, 6}, {6, 7}, {7, 4},
		{0, 4}, {1, 5}, {2, 6}, {3, 7},
	}
	for _, e := range edges {
		a, b := c[e[0]], c[e[1]]
		dst = append(dst,
			lineVertex{Pos: [3]float32{a.X, a.Y, a.Z}, Color: col},
			lineVertex{Pos: [3]float32{b.X, b.Y, b.Z}, Color: col},
		)
	}
	return dst
}

func appendTransformedBoxEdges(dst []lineVertex, box math3d.AABB, world math3d.Mat4, col [4]float32) []lineVertex {
	lo, hi := box.Min, box.Max
	if lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z {
		return dst
	}
	c := [8]math3d.Vec3{
		world.TransformPoint(math3d.Vec3{X: lo.X, Y: lo.Y, Z: lo.Z}),
		world.TransformPoint(math3d.Vec3{X: hi.X, Y: lo.Y, Z: lo.Z}),
		world.TransformPoint(math3d.Vec3{X: hi.X, Y: hi.Y, Z: lo.Z}),
		world.TransformPoint(math3d.Vec3{X: lo.X, Y: hi.Y, Z: lo.Z}),
		world.TransformPoint(math3d.Vec3{X: lo.X, Y: lo.Y, Z: hi.Z}),
		world.TransformPoint(math3d.Vec3{X: hi.X, Y: lo.Y, Z: hi.Z}),
		world.TransformPoint(math3d.Vec3{X: hi.X, Y: hi.Y, Z: hi.Z}),
		world.TransformPoint(math3d.Vec3{X: lo.X, Y: hi.Y, Z: hi.Z}),
	}
	edges := [12][2]int{
		{0, 1}, {1, 2}, {2, 3}, {3, 0},
		{4, 5}, {5, 6}, {6, 7}, {7, 4},
		{0, 4}, {1, 5}, {2, 6}, {3, 7},
	}
	for _, e := range edges {
		a, b := c[e[0]], c[e[1]]
		dst = append(dst,
			lineVertex{Pos: [3]float32{a.X, a.Y, a.Z}, Color: col},
			lineVertex{Pos: [3]float32{b.X, b.Y, b.Z}, Color: col},
		)
	}
	return dst
}

// buildBoundsVertices collects world-space AABB wireframe edges for b.
func buildBoundsVertices(b *scenemodel.Built) []lineVertex {
	if b == nil {
		return nil
	}
	bounds, ok := b.WorldBounds()
	if !ok {
		return nil
	}
	boxCol := [4]float32{0.96, 0.74, 0.24, 0.92}
	return appendBoxEdges(make([]lineVertex, 0, 24), bounds, boxCol)
}

// buildSkeletonVertices collects world-space bone segments and joint markers for all skins in b.
func buildSkeletonVertices(b *scenemodel.Built) []lineVertex {
	if b == nil {
		return nil
	}
	seenSkins := make(map[*scenemodel.Skin]struct{})
	var skins []*scenemodel.Skin
	addSkin := func(sk *scenemodel.Skin) {
		if sk == nil || len(sk.Joints) == 0 {
			return
		}
		if _, ok := seenSkins[sk]; ok {
			return
		}
		seenSkins[sk] = struct{}{}
		skins = append(skins, sk)
	}
	for _, sk := range b.Skins {
		addSkin(sk)
	}
	for _, d := range b.Drawables {
		if d != nil && d.LODLevel() == 0 && d.Skin != nil {
			addSkin(d.Skin)
		}
	}
	if len(skins) == 0 {
		return nil
	}

	// Scale joint tick markers relative to overall scene bounds.
	markerSize := float32(0.025)
	if bounds, ok := b.WorldBounds(); ok {
		sz := bounds.Size()
		diag := float32(math.Sqrt(float64(sz.X*sz.X + sz.Y*sz.Y + sz.Z*sz.Z)))
		if diag > 1e-4 {
			markerSize = diag * 0.012
		}
	}

	boneCol := [4]float32{0.25, 0.88, 0.96, 0.96}
	jointCol := [4]float32{1.0, 0.64, 0.22, 0.96}
	var verts []lineVertex

	for _, sk := range skins {
		inSkin := make(map[*scene3d.Node]struct{}, len(sk.Joints))
		for _, j := range sk.Joints {
			if j != nil {
				inSkin[j] = struct{}{}
			}
		}
		for _, j := range sk.Joints {
			if j == nil {
				continue
			}
			pos := j.WorldMatrix().TransformPoint(math3d.Vec3{})
			if p := j.Parent(); p != nil {
				if _, ok := inSkin[p]; ok {
					ppos := p.WorldMatrix().TransformPoint(math3d.Vec3{})
					verts = append(verts,
						lineVertex{Pos: [3]float32{ppos.X, ppos.Y, ppos.Z}, Color: boneCol},
						lineVertex{Pos: [3]float32{pos.X, pos.Y, pos.Z}, Color: boneCol},
					)
				}
			}
			// Small 3-axis joint cross at pos.
			verts = append(verts,
				lineVertex{Pos: [3]float32{pos.X - markerSize, pos.Y, pos.Z}, Color: jointCol},
				lineVertex{Pos: [3]float32{pos.X + markerSize, pos.Y, pos.Z}, Color: jointCol},
				lineVertex{Pos: [3]float32{pos.X, pos.Y - markerSize, pos.Z}, Color: jointCol},
				lineVertex{Pos: [3]float32{pos.X, pos.Y + markerSize, pos.Z}, Color: jointCol},
				lineVertex{Pos: [3]float32{pos.X, pos.Y, pos.Z - markerSize}, Color: jointCol},
				lineVertex{Pos: [3]float32{pos.X, pos.Y, pos.Z + markerSize}, Color: jointCol},
			)
		}
	}
	return verts
}

// buildColliderVertices collects world-space wireframe edges for all model, CSG, and node colliders in b.
func buildColliderVertices(b *scenemodel.Built) []lineVertex {
	if b == nil {
		return nil
	}
	collCol := [4]float32{0.28, 0.90, 0.44, 0.92}
	trigCol := [4]float32{0.95, 0.56, 0.22, 0.92}
	var verts []lineVertex

	// 1. glTF model collider nodes (e.g., -colonly, -convcolonly, extras.collider).
	if len(b.Models) > 0 {
		ids := make([]string, 0, len(b.Models))
		for id := range b.Models {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			m := b.Models[id]
			if m == nil || m.Doc == nil {
				continue
			}
			for ni, gn := range m.Doc.Nodes {
				if ni >= len(m.Nodes) || m.Nodes[ni] == nil || gn.Mesh < 0 || gn.Mesh >= len(m.Doc.Meshes) {
					continue
				}
				info, ok, err := gltf.ParseNodeCollider(gn)
				if err != nil || !ok {
					continue
				}
				col := collCol
				if info.IsTrigger {
					col = trigCol
				}
				world := m.Nodes[ni].WorldMatrix()
				mesh := m.Doc.Meshes[gn.Mesh]
				drewTris := false
				for _, prim := range mesh.Primitives {
					if prim.Mode != gltf.ModeTriangles || len(prim.Positions) == 0 {
						continue
					}
					nPos := len(prim.Positions)
					wpos := make([]math3d.Vec3, nPos)
					for i, p := range prim.Positions {
						wpos[i] = world.TransformPoint(p)
					}
					if len(prim.Indices) >= 3 {
						for i := 0; i+2 < len(prim.Indices); i += 3 {
							i0, i1, i2 := int(prim.Indices[i]), int(prim.Indices[i+1]), int(prim.Indices[i+2])
							if i0 >= nPos || i1 >= nPos || i2 >= nPos {
								continue
							}
							verts = appendTriEdges(verts, wpos[i0], wpos[i1], wpos[i2], col)
							drewTris = true
						}
					} else {
						for i := 0; i+2 < nPos; i += 3 {
							verts = appendTriEdges(verts, wpos[i], wpos[i+1], wpos[i+2], col)
							drewTris = true
						}
					}
				}
				if !drewTris {
					lb := m.Nodes[ni].LocalBounds
					verts = appendTransformedBoxEdges(verts, lb, world, col)
				}
			}
		}
	}

	// 2. CSG triangle-mesh colliders.
	if len(b.CSGColliders) > 0 {
		ids := make([]string, 0, len(b.CSGColliders))
		for id := range b.CSGColliders {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			tm := b.CSGColliders[id]
			if tm == nil {
				continue
			}
			for _, tri := range tm.Triangles {
				a := math3d.Vec3{X: tri.A.X, Y: tri.A.Y, Z: tri.A.Z}
				bv := math3d.Vec3{X: tri.B.X, Y: tri.B.Y, Z: tri.B.Z}
				c := math3d.Vec3{X: tri.C.X, Y: tri.C.Y, Z: tri.C.Z}
				verts = appendTriEdges(verts, a, bv, c, collCol)
			}
		}
	}

	// 3. Explicit scene3d.Node.Collider bounds.
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Node.Collider == nil {
			continue
		}
		verts = appendTransformedBoxEdges(verts, d.Node.Collider.LocalBounds(), d.Node.WorldMatrix(), collCol)
	}

	return verts
}

// drawLinesSoftware projects 3D line-list vertices through cam and draws them onto dst.
func drawLinesSoftware(dst *image.RGBA, lines []lineVertex, cam *scene3d.Camera) {
	if dst == nil || cam == nil || len(lines) < 2 {
		return
	}
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	vp := cam.ViewProj()
	fw, fh := float32(w), float32(h)

	for i := 0; i+1 < len(lines); i += 2 {
		a, b := lines[i], lines[i+1]
		ca := vp.MulVec4(math3d.Vec4{X: a.Pos[0], Y: a.Pos[1], Z: a.Pos[2], W: 1})
		cb := vp.MulVec4(math3d.Vec4{X: b.Pos[0], Y: b.Pos[1], Z: b.Pos[2], W: 1})
		ca, cb, ok := clipSegmentNear(ca, cb)
		if !ok {
			continue
		}
		x0 := (ca.X/ca.W + 1) * 0.5 * fw
		y0 := (1 - ca.Y/ca.W) * 0.5 * fh
		x1 := (cb.X/cb.W + 1) * 0.5 * fw
		y1 := (1 - cb.Y/cb.W) * 0.5 * fh
		drawLine2D(dst, x0, y0, x1, y1, a.Color)
	}
}

// drawWireframeSoftware draws depth-tested 1px wireframe edges of b onto dst.
func drawWireframeSoftware(dst *image.RGBA, b *scenemodel.Built, cam *scene3d.Camera) {
	if dst == nil || b == nil || cam == nil {
		return
	}
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	vp := cam.ViewProj()
	fw, fh := float32(w), float32(h)
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	type screenTri struct {
		p [3]math3d.Vec3
	}
	var tris []screenTri
	toScreen := func(c math3d.Vec4) math3d.Vec3 {
		invW := 1 / c.W
		return math3d.Vec3{
			X: (c.X*invW + 1) * 0.5 * fw,
			Y: (1 - c.Y*invW) * 0.5 * fh,
			Z: c.Z * invW,
		}
	}

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !d.Node.EffectiveVisible() {
			continue
		}
		mvp := vp.Mul(d.Node.WorldMatrix())
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			nPos := len(m.Positions)
			if nPos < 3 {
				continue
			}
			clip := make([]math3d.Vec4, nPos)
			for i, p := range m.Positions {
				clip[i] = mvp.MulVec4(math3d.Vec4{X: p.X, Y: p.Y, Z: p.Z, W: 1})
			}
			emitTri := func(c0, c1, c2 math3d.Vec4) {
				if c0.W <= 1e-5 || c1.W <= 1e-5 || c2.W <= 1e-5 {
					return
				}
				p0, p1, p2 := toScreen(c0), toScreen(c1), toScreen(c2)
				tris = append(tris, screenTri{p: [3]math3d.Vec3{p0, p1, p2}})
				rasterDepthTri(zbuf, w, h, p0, p1, p2)
			}
			if len(m.Indices) >= 3 {
				for i := 0; i+2 < len(m.Indices); i += 3 {
					i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
					if i0 >= nPos || i1 >= nPos || i2 >= nPos {
						continue
					}
					emitTri(clip[i0], clip[i1], clip[i2])
				}
			} else {
				for i := 0; i+2 < nPos; i += 3 {
					emitTri(clip[i], clip[i+1], clip[i+2])
				}
			}
		}
	}

	col := [4]float32{0.10, 0.12, 0.16, 0.85}
	for _, t := range tris {
		drawDepthLine2D(dst, zbuf, w, h, t.p[0], t.p[1], col)
		drawDepthLine2D(dst, zbuf, w, h, t.p[1], t.p[2], col)
		drawDepthLine2D(dst, zbuf, w, h, t.p[2], t.p[0], col)
	}
}

func clipSegmentNear(a, b math3d.Vec4) (math3d.Vec4, math3d.Vec4, bool) {
	const eps = float32(1e-5)
	planes := [2][2]float32{
		{a.W - eps, b.W - eps},
		{a.Z, b.Z},
	}
	for _, d := range planes {
		da, db := d[0], d[1]
		if da < 0 && db < 0 {
			return math3d.Vec4{}, math3d.Vec4{}, false
		}
		if da < 0 {
			t := da / (da - db)
			a = lerpVec4(a, b, t)
		} else if db < 0 {
			t := da / (da - db)
			b = lerpVec4(a, b, t)
		}
	}
	if a.W <= eps || b.W <= eps {
		return math3d.Vec4{}, math3d.Vec4{}, false
	}
	return a, b, true
}

func lerpVec4(a, b math3d.Vec4, t float32) math3d.Vec4 {
	return math3d.Vec4{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
		W: a.W + (b.W-a.W)*t,
	}
}

func rasterDepthTri(zbuf []float32, w, h int, p0, p1, p2 math3d.Vec3) {
	area := (p1.X-p0.X)*(p2.Y-p0.Y) - (p2.X-p0.X)*(p1.Y-p0.Y)
	if math.Abs(float64(area)) < 1e-6 {
		return
	}
	invArea := 1 / area
	minX := max(0, int(math.Floor(float64(min(p0.X, min(p1.X, p2.X))))))
	maxX := min(w-1, int(math.Ceil(float64(max(p0.X, max(p1.X, p2.X))))))
	minY := max(0, int(math.Floor(float64(min(p0.Y, min(p1.Y, p2.Y))))))
	maxY := min(h-1, int(math.Ceil(float64(max(p0.Y, max(p1.Y, p2.Y))))))

	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		row := y * w
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := ((p1.X-px)*(p2.Y-py) - (p2.X-px)*(p1.Y-py)) * invArea
			w1 := ((p2.X-px)*(p0.Y-py) - (p0.X-px)*(p2.Y-py)) * invArea
			w2 := 1 - w0 - w1
			if w0 < 0 || w1 < 0 || w2 < 0 {
				continue
			}
			z := w0*p0.Z + w1*p1.Z + w2*p2.Z
			if z >= 0 && z <= 1 && z < zbuf[row+x] {
				zbuf[row+x] = z
			}
		}
	}
}

func drawLine2D(dst *image.RGBA, x0, y0, x1, y1 float32, col [4]float32) {
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	dx, dy := x1-x0, y1-y0
	steps := int(math.Ceil(math.Max(math.Abs(float64(dx)), math.Abs(float64(dy)))))
	if steps == 0 {
		blendPixel(dst, bounds.Min.X+int(x0), bounds.Min.Y+int(y0), w, h, col)
		return
	}
	if steps > (w+h)*2 {
		return
	}
	inv := 1 / float32(steps)
	for i := 0; i <= steps; i++ {
		t := float32(i) * inv
		px := int(math.Round(float64(x0 + dx*t)))
		py := int(math.Round(float64(y0 + dy*t)))
		if px >= 0 && px < w && py >= 0 && py < h {
			blendPixel(dst, bounds.Min.X+px, bounds.Min.Y+py, w, h, col)
		}
	}
}

func drawDepthLine2D(dst *image.RGBA, zbuf []float32, w, h int, a, b math3d.Vec3, col [4]float32) {
	bounds := dst.Bounds()
	dx, dy := b.X-a.X, b.Y-a.Y
	steps := int(math.Ceil(math.Max(math.Abs(float64(dx)), math.Abs(float64(dy)))))
	if steps == 0 || steps > (w+h)*2 {
		return
	}
	inv := 1 / float32(steps)
	const zBias = float32(2e-3)
	for i := 0; i <= steps; i++ {
		t := float32(i) * inv
		px := int(math.Round(float64(a.X + dx*t)))
		py := int(math.Round(float64(a.Y + dy*t)))
		if px < 0 || px >= w || py < 0 || py >= h {
			continue
		}
		z := a.Z + (b.Z-a.Z)*t
		if z < 0 || z > 1 {
			continue
		}
		if z <= zbuf[py*w+px]+zBias {
			blendPixel(dst, bounds.Min.X+px, bounds.Min.Y+py, w, h, col)
		}
	}
}

// blendPixel composites straight-alpha col over premultiplied RGBA dst using Porter-Duff source-over.
func blendPixel(dst *image.RGBA, x, y, w, h int, col [4]float32) {
	if x < dst.Rect.Min.X || x >= dst.Rect.Min.X+w || y < dst.Rect.Min.Y || y >= dst.Rect.Min.Y+h {
		return
	}
	off := dst.PixOffset(x, y)
	sa := col[3]
	if sa <= 0 {
		return
	}
	sr := col[0] * 255
	sg := col[1] * 255
	sb := col[2] * 255
	if sa >= 0.999 {
		dst.Pix[off+0] = uint8(clamp255(sr))
		dst.Pix[off+1] = uint8(clamp255(sg))
		dst.Pix[off+2] = uint8(clamp255(sb))
		dst.Pix[off+3] = 255
		return
	}
	inv := 1 - sa
	da := float32(dst.Pix[off+3]) / 255.0
	outA := sa + da*inv
	dst.Pix[off+0] = uint8(clamp255(sr*sa + float32(dst.Pix[off+0])*inv))
	dst.Pix[off+1] = uint8(clamp255(sg*sa + float32(dst.Pix[off+1])*inv))
	dst.Pix[off+2] = uint8(clamp255(sb*sa + float32(dst.Pix[off+2])*inv))
	dst.Pix[off+3] = uint8(clamp255(outA * 255))
}

func clamp255(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}
