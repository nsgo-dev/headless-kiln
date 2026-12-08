package scene

import (
	"image"
	"math"
	"sort"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// bakeTex holds a pre-extracted 8-bit image for fast, allocation-free bilinear sampling during baking.
type bakeTex struct {
	w, h int
	pix  []uint8 // 4 bytes per pixel (NRGBA)
}

func newBakeTex(tex *scenemodel.Texture) *bakeTex {
	if tex == nil || tex.Image == nil {
		return nil
	}
	b := tex.Image.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	if nrgba, ok := tex.Image.(*image.NRGBA); ok && b.Min.X == 0 && b.Min.Y == 0 && nrgba.Stride == w*4 {
		return &bakeTex{w: w, h: h, pix: nrgba.Pix}
	}
	pix := make([]uint8, w*h*4)
	for y := range h {
		for x := range w {
			r, g, bl, a := tex.Image.At(b.Min.X+x, b.Min.Y+y).RGBA()
			o := (y*w + x) * 4
			if a == 0 {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = 0, 0, 0, 0
			} else if a == 0xffff {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), 255
			} else {
				// Un-premultiply to straight alpha for NRGBA consistency.
				pix[o] = uint8(min((r*0xffff/a)>>8, 255))
				pix[o+1] = uint8(min((g*0xffff/a)>>8, 255))
				pix[o+2] = uint8(min((bl*0xffff/a)>>8, 255))
				pix[o+3] = uint8(a >> 8)
			}
		}
	}
	return &bakeTex{w: w, h: h, pix: pix}
}

// sampleBilinear samples the texture at glTF UV (u, v) with repeat wrapping.
// If srgb is true, RGB channels are decoded from sRGB to linear.
func (t *bakeTex) sampleBilinear(u, v float64, srgb bool) [4]float64 {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	fx := u*float64(t.w) - 0.5
	fy := v*float64(t.h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	wrap := func(i, n int) int {
		i %= n
		if i < 0 {
			i += n
		}
		return i
	}
	ix0, ix1 := wrap(x0, t.w), wrap(x0+1, t.w)
	iy0, iy1 := wrap(y0, t.h), wrap(y0+1, t.h)

	read := func(x, y int) [4]float64 {
		o := (y*t.w + x) * 4
		r, g, b, a := t.pix[o], t.pix[o+1], t.pix[o+2], t.pix[o+3]
		if srgb {
			return [4]float64{
				float64(srgbByteToLinear(r)),
				float64(srgbByteToLinear(g)),
				float64(srgbByteToLinear(b)),
				float64(a) / 255.0,
			}
		}
		return [4]float64{
			float64(r) / 255.0,
			float64(g) / 255.0,
			float64(b) / 255.0,
			float64(a) / 255.0,
		}
	}

	c00 := read(ix0, iy0)
	c10 := read(ix1, iy0)
	c01 := read(ix0, iy1)
	c11 := read(ix1, iy1)
	var out [4]float64
	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty
	for k := range 4 {
		out[k] = w00*c00[k] + w10*c10[k] + w01*c01[k] + w11*c11[k]
	}
	return out
}

// bakeMaterial stores high-poly material properties needed for per-hit PBR transfer.
type bakeMaterial struct {
	baseColor            [3]float64
	roughness            float64
	metallic             float64
	baseColorTex         *bakeTex
	metallicRoughnessTex *bakeTex
	roughnessTex         *bakeTex
	uvScale              [2]float64
	uvOffset             [2]float64
}

func (m *bakeMaterial) transformUV(u, v float64) (float64, float64) {
	return u*m.uvScale[0] + m.uvOffset[0], v*m.uvScale[1] + m.uvOffset[1]
}

// bakeTri is one high-poly triangle in world space.
type bakeTri struct {
	v0, v1, v2    [3]float64
	e1, e2        [3]float64
	fn            [3]float64 // unit geometric face normal
	n0, n1, n2    [3]float64 // unit interpolated shading normals
	c0, c1, c2    [3]float64 // linear vertex colors (when hasColor)
	uv0, uv1, uv2 [2]float64
	curv          [3]float64 // precomputed signed curvature per corner in [-1, 1]
	matIdx        int
	hasColor      bool
	hasUV         bool
	minB, maxB    [3]float64
	centroid      [3]float64
}

// bakeBVHNode is a node in the binary triangle BVH.
// When count > 0, the node is a leaf indexing triIndices[start : start+count].
// Otherwise, left = start and right = start + 1 (or rightIdx).
type bakeBVHNode struct {
	minB, maxB [3]float64
	left       int // left child index (internal) or start in triIndices (leaf)
	right      int // right child index (internal)
	count      int // >0 for leaf, 0 for internal
}

// bakeBVH accelerates ray intersection, occlusion queries, and closest-point fallback over high-poly triangles.
type bakeBVH struct {
	tris       []bakeTri
	mats       []bakeMaterial
	nodes      []bakeBVHNode
	triIndices []int
	minB, maxB [3]float64
	diag       float64
}

// bakeHit is a ray or closest-point hit on a high-poly triangle.
type bakeHit struct {
	triIdx int
	t      float64    // ray distance (or Euclidean distance for closestPoint)
	u, v   float64    // barycentric coords: p = (1-u-v)*v0 + u*v1 + v*v2
	pos    [3]float64 // hit point in world space
}

// buildHighPolyBVH extracts all visible triangles from high in world space, precomputes
// vertex dihedral curvature, and constructs a deterministic binary BVH.
func buildHighPolyBVH(high *scenemodel.Built) *bakeBVH {
	bvh := &bakeBVH{
		minB: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		maxB: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	if high == nil {
		return bvh
	}
	texCache := map[*scenemodel.Texture]*bakeTex{}
	getTex := func(t *scenemodel.Texture) *bakeTex {
		if t == nil {
			return nil
		}
		if bt, ok := texCache[t]; ok {
			return bt
		}
		bt := newBakeTex(t)
		texCache[t] = bt
		return bt
	}

	for _, d := range high.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		world := d.Node.WorldMatrix()
		nMat, hasNMat := worldNormalMatrix(world)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 {
				continue
			}
			uvScale := [2]float64{1, 1}
			if p.Material.UVTransform.Scale[0] != 0 || p.Material.UVTransform.Scale[1] != 0 {
				uvScale = [2]float64{float64(p.Material.UVTransform.Scale[0]), float64(p.Material.UVTransform.Scale[1])}
			}
			uvOff := [2]float64{float64(p.Material.UVTransform.Offset[0]), float64(p.Material.UVTransform.Offset[1])}
			matIdx := len(bvh.mats)
			bvh.mats = append(bvh.mats, bakeMaterial{
				baseColor:            [3]float64{float64(p.Material.BaseColor.X), float64(p.Material.BaseColor.Y), float64(p.Material.BaseColor.Z)},
				roughness:            clampF64(float64(p.Material.Roughness), 0, 1),
				metallic:             clampF64(float64(p.Material.Metallic), 0, 1),
				baseColorTex:         getTex(p.Material.BaseColorTexture),
				metallicRoughnessTex: getTex(p.Material.MetallicRoughnessTexture),
				roughnessTex:         getTex(p.Material.RoughnessTexture),
				uvScale:              uvScale,
				uvOffset:             uvOff,
			})

			hasNorm := len(m.Normals) == nVerts
			hasUV := len(m.UVs) == nVerts
			hasVCol := len(p.VertexColors) == nVerts
			hasMCol := !hasVCol && len(m.Colors) == nVerts

			// Pre-transform positions and normals to world space.
			wPos := make([][3]float64, nVerts)
			var wNrm [][3]float64
			if hasNorm {
				wNrm = make([][3]float64, nVerts)
			}
			for i, vp := range m.Positions {
				wp := world.TransformPoint(vp)
				wPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				if hasNorm {
					n := m.Normals[i]
					if hasNMat {
						wNrm[i] = unit3(mulMat3Vec(nMat, [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}))
					} else {
						wNrm[i] = unit3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)})
					}
				}
			}

			nTris := nVerts / 3
			indexed := len(m.Indices) >= 3
			if indexed {
				nTris = len(m.Indices) / 3
			}
			for t := range nTris {
				var idx [3]int
				if indexed {
					idx = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
				} else {
					idx = [3]int{3 * t, 3*t + 1, 3*t + 2}
				}
				if idx[0] >= nVerts || idx[1] >= nVerts || idx[2] >= nVerts {
					continue
				}
				v0, v1, v2 := wPos[idx[0]], wPos[idx[1]], wPos[idx[2]]
				e1 := sub3(v1, v0)
				e2 := sub3(v2, v0)
				cr := cross3(e1, e2)
				area2 := math.Sqrt(dot3(cr, cr))
				if area2 < 1e-18 {
					continue
				}
				fn := scale3(cr, 1.0/area2)

				var n0, n1, n2 [3]float64
				if hasNorm {
					n0, n1, n2 = wNrm[idx[0]], wNrm[idx[1]], wNrm[idx[2]]
					if dot3(n0, n0) < 1e-12 {
						n0 = fn
					}
					if dot3(n1, n1) < 1e-12 {
						n1 = fn
					}
					if dot3(n2, n2) < 1e-12 {
						n2 = fn
					}
				} else {
					n0, n1, n2 = fn, fn, fn
				}

				tri := bakeTri{
					v0: v0, v1: v1, v2: v2,
					e1: e1, e2: e2,
					fn: fn,
					n0: n0, n1: n1, n2: n2,
					matIdx: matIdx,
					hasUV:  hasUV,
					minB: [3]float64{
						min(v0[0], v1[0], v2[0]),
						min(v0[1], v1[1], v2[1]),
						min(v0[2], v1[2], v2[2]),
					},
					maxB: [3]float64{
						max(v0[0], v1[0], v2[0]),
						max(v0[1], v1[1], v2[1]),
						max(v0[2], v1[2], v2[2]),
					},
					centroid: [3]float64{
						(v0[0] + v1[0] + v2[0]) / 3.0,
						(v0[1] + v1[1] + v2[1]) / 3.0,
						(v0[2] + v1[2] + v2[2]) / 3.0,
					},
				}
				if hasUV {
					tri.uv0 = [2]float64{float64(m.UVs[idx[0]].X), float64(m.UVs[idx[0]].Y)}
					tri.uv1 = [2]float64{float64(m.UVs[idx[1]].X), float64(m.UVs[idx[1]].Y)}
					tri.uv2 = [2]float64{float64(m.UVs[idx[2]].X), float64(m.UVs[idx[2]].Y)}
				}
				if hasVCol {
					tri.hasColor = true
					c0, c1, c2 := p.VertexColors[idx[0]], p.VertexColors[idx[1]], p.VertexColors[idx[2]]
					tri.c0 = [3]float64{float64(c0.X), float64(c0.Y), float64(c0.Z)}
					tri.c1 = [3]float64{float64(c1.X), float64(c1.Y), float64(c1.Z)}
					tri.c2 = [3]float64{float64(c2.X), float64(c2.Y), float64(c2.Z)}
				} else if hasMCol {
					tri.hasColor = true
					dec := func(c uint32) [3]float64 {
						return [3]float64{
							float64(srgbByteToLinear(uint8((c >> 24) & 0xFF))),
							float64(srgbByteToLinear(uint8((c >> 16) & 0xFF))),
							float64(srgbByteToLinear(uint8((c >> 8) & 0xFF))),
						}
					}
					tri.c0 = dec(uint32(m.Colors[idx[0]]))
					tri.c1 = dec(uint32(m.Colors[idx[1]]))
					tri.c2 = dec(uint32(m.Colors[idx[2]]))
				}

				for k := range 3 {
					if tri.minB[k] < bvh.minB[k] {
						bvh.minB[k] = tri.minB[k]
					}
					if tri.maxB[k] > bvh.maxB[k] {
						bvh.maxB[k] = tri.maxB[k]
					}
				}
				bvh.tris = append(bvh.tris, tri)
			}
		}
	}

	if len(bvh.tris) == 0 {
		bvh.minB = [3]float64{}
		bvh.maxB = [3]float64{}
		return bvh
	}
	ext := sub3(bvh.maxB, bvh.minB)
	bvh.diag = math.Sqrt(dot3(ext, ext))

	computeHighPolyCurvature(bvh.tris, bvh.diag)

	bvh.triIndices = make([]int, len(bvh.tris))
	for i := range bvh.triIndices {
		bvh.triIndices[i] = i
	}
	bvh.nodes = make([]bakeBVHNode, 0, len(bvh.tris)*2)
	bvh.buildNode(0, len(bvh.triIndices))
	return bvh
}

// computeHighPolyCurvature computes per-welded-vertex signed curvature in [-1, 1] from edge dihedral angles.
// Positive values correspond to convex ridges/bevels, 0 to flat surfaces, and negative values to concave crevices.
func computeHighPolyCurvature(tris []bakeTri, diag float64) {
	if len(tris) == 0 {
		return
	}
	scale := 1e5 / max(diag, 1e-6)
	type vKey [3]int64
	keyOf := func(p [3]float64) vKey {
		return vKey{
			int64(math.Round(p[0] * scale)),
			int64(math.Round(p[1] * scale)),
			int64(math.Round(p[2] * scale)),
		}
	}

	weldMap := make(map[vKey]int, len(tris))
	triVerts := make([][3]int, len(tris))
	for ti := range tris {
		vs := [3][3]float64{tris[ti].v0, tris[ti].v1, tris[ti].v2}
		for k := range 3 {
			key := keyOf(vs[k])
			id, ok := weldMap[key]
			if !ok {
				id = len(weldMap)
				weldMap[key] = id
			}
			triVerts[ti][k] = id
		}
	}

	nWelded := len(weldMap)
	type edgeKey struct{ a, b int }
	type halfEdge struct {
		tri int
		u   int // start welded vertex in tri's winding
		v   int // end welded vertex in tri's winding
		pU  [3]float64
		pV  [3]float64
	}
	edges := make(map[edgeKey][]halfEdge, len(tris)*2)
	for ti := range tris {
		vs := [3][3]float64{tris[ti].v0, tris[ti].v1, tris[ti].v2}
		ids := triVerts[ti]
		for k := range 3 {
			u, v := ids[k], ids[(k+1)%3]
			if u == v {
				continue
			}
			ek := edgeKey{min(u, v), max(u, v)}
			edges[ek] = append(edges[ek], halfEdge{tri: ti, u: u, v: v, pU: vs[k], pV: vs[(k+1)%3]})
		}
	}

	curvSum := make([]float64, nWelded)
	weightSum := make([]float64, nWelded)

	for _, hes := range edges {
		if len(hes) != 2 {
			continue
		}
		h0, h1 := hes[0], hes[1]
		eVec := sub3(h0.pV, h0.pU)
		eLen := math.Sqrt(dot3(eVec, eVec))
		if eLen < 1e-12 {
			continue
		}
		eDir := scale3(eVec, 1.0/eLen)
		n0 := tris[h0.tri].fn
		n1 := tris[h1.tri].fn
		sinA := dot3(cross3(n0, n1), eDir)
		cosA := dot3(n0, n1)
		theta := math.Atan2(sinA, cosA)

		curvSum[h0.u] += theta * eLen
		weightSum[h0.u] += eLen
		curvSum[h0.v] += theta * eLen
		weightSum[h0.v] += eLen
	}

	vCurv := make([]float64, nWelded)
	for i := range nWelded {
		if weightSum[i] > 1e-12 {
			avgAngle := curvSum[i] / weightSum[i]
			vCurv[i] = math.Tanh(avgAngle * 2.0)
		}
	}
	for ti := range tris {
		ids := triVerts[ti]
		tris[ti].curv = [3]float64{vCurv[ids[0]], vCurv[ids[1]], vCurv[ids[2]]}
	}
}

const bvhLeafSize = 4

func (b *bakeBVH) buildNode(start, end int) int {
	nodeIdx := len(b.nodes)
	b.nodes = append(b.nodes, bakeBVHNode{})

	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		tr := &b.tris[b.triIndices[i]]
		for k := range 3 {
			if tr.minB[k] < minB[k] {
				minB[k] = tr.minB[k]
			}
			if tr.maxB[k] > maxB[k] {
				maxB[k] = tr.maxB[k]
			}
			if tr.centroid[k] < cMin[k] {
				cMin[k] = tr.centroid[k]
			}
			if tr.centroid[k] > cMax[k] {
				cMax[k] = tr.centroid[k]
			}
		}
	}

	count := end - start
	if count <= bvhLeafSize {
		b.nodes[nodeIdx] = bakeBVHNode{minB: minB, maxB: maxB, left: start, count: count}
		return nodeIdx
	}

	// Pick longest centroid extent axis.
	axis := 0
	ext := cMax[0] - cMin[0]
	if e := cMax[1] - cMin[1]; e > ext {
		axis, ext = 1, e
	}
	if e := cMax[2] - cMin[2]; e > ext {
		axis, ext = 2, e
	}

	mid := start + count/2
	if ext > 1e-12 {
		pivot := 0.5 * (cMin[axis] + cMax[axis])
		i, j := start, end-1
		for i <= j {
			for i <= j && b.tris[b.triIndices[i]].centroid[axis] < pivot {
				i++
			}
			for i <= j && b.tris[b.triIndices[j]].centroid[axis] >= pivot {
				j--
			}
			if i < j {
				b.triIndices[i], b.triIndices[j] = b.triIndices[j], b.triIndices[i]
				i++
				j--
			}
		}
		if i > start && i < end {
			mid = i
		} else {
			sub := b.triIndices[start:end]
			sort.Slice(sub, func(a, c int) bool {
				ca, cc := b.tris[sub[a]].centroid[axis], b.tris[sub[c]].centroid[axis]
				if ca != cc {
					return ca < cc
				}
				return sub[a] < sub[c]
			})
		}
	}

	leftIdx := b.buildNode(start, mid)
	rightIdx := b.buildNode(mid, end)
	b.nodes[nodeIdx] = bakeBVHNode{minB: minB, maxB: maxB, left: leftIdx, right: rightIdx}
	return nodeIdx
}

func rayAABB(orig, invDir [3]float64, minB, maxB [3]float64, tMin, tMax float64) (float64, bool) {
	for k := range 3 {
		t0 := (minB[k] - orig[k]) * invDir[k]
		t1 := (maxB[k] - orig[k]) * invDir[k]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > tMin {
			tMin = t0
		}
		if t1 < tMax {
			tMax = t1
		}
		if tMax < tMin {
			return 0, false
		}
	}
	return tMin, true
}

func rayTriIntersect(orig, dir [3]float64, tri *bakeTri, tMin, tMax float64) (t, u, v float64, ok bool) {
	const eps = 1e-12
	pvec := cross3(dir, tri.e2)
	det := dot3(tri.e1, pvec)
	if math.Abs(det) < eps {
		return 0, 0, 0, false
	}
	invDet := 1.0 / det
	tvec := sub3(orig, tri.v0)
	u = dot3(tvec, pvec) * invDet
	if u < -1e-7 || u > 1.0+1e-7 {
		return 0, 0, 0, false
	}
	qvec := cross3(tvec, tri.e1)
	v = dot3(dir, qvec) * invDet
	if v < -1e-7 || u+v > 1.0+1e-7 {
		return 0, 0, 0, false
	}
	t = dot3(tri.e2, qvec) * invDet
	if t < tMin || t > tMax {
		return 0, 0, 0, false
	}
	// Clamp tiny barycentric slop into [0, 1].
	u = clampF64(u, 0, 1)
	v = clampF64(v, 0, 1-u)
	return t, u, v, true
}

func safeInvDir(dir [3]float64) [3]float64 {
	var inv [3]float64
	for k := range 3 {
		if math.Abs(dir[k]) < 1e-30 {
			inv[k] = math.Copysign(1e30, dir[k])
		} else {
			inv[k] = 1.0 / dir[k]
		}
	}
	return inv
}

// intersectRay finds the closest hit along ray orig + t*dir in [tMin, tMax].
// When frontOnly is true, only triangles with dot(tri.fn, refDir) >= -0.05 are accepted.
func (b *bakeBVH) intersectRay(orig, dir [3]float64, tMin, tMax float64, frontOnly bool, refDir [3]float64) (bakeHit, bool) {
	if len(b.nodes) == 0 {
		return bakeHit{}, false
	}
	invDir := safeInvDir(dir)
	var best bakeHit
	best.t = tMax
	found := false

	var stack [64]int
	sp := 0
	if _, ok := rayAABB(orig, invDir, b.nodes[0].minB, b.nodes[0].maxB, tMin, best.t); ok {
		stack[sp] = 0
		sp++
	}
	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if node.count > 0 {
			for i := node.left; i < node.left+node.count; i++ {
				ti := b.triIndices[i]
				tri := &b.tris[ti]
				if frontOnly && dot3(tri.fn, refDir) < -0.05 {
					continue
				}
				t, u, v, ok := rayTriIntersect(orig, dir, tri, tMin, best.t)
				if !ok {
					continue
				}
				if !found || t < best.t || (t == best.t && ti < best.triIdx) {
					found = true
					best = bakeHit{
						triIdx: ti,
						t:      t,
						u:      u,
						v:      v,
						pos:    [3]float64{orig[0] + t*dir[0], orig[1] + t*dir[1], orig[2] + t*dir[2]},
					}
				}
			}
			continue
		}
		tl, okL := rayAABB(orig, invDir, b.nodes[node.left].minB, b.nodes[node.left].maxB, tMin, best.t)
		tr, okR := rayAABB(orig, invDir, b.nodes[node.right].minB, b.nodes[node.right].maxB, tMin, best.t)
		if okL && okR {
			if tl < tr {
				stack[sp] = node.right
				sp++
				stack[sp] = node.left
				sp++
			} else {
				stack[sp] = node.left
				sp++
				stack[sp] = node.right
				sp++
			}
		} else if okL {
			stack[sp] = node.left
			sp++
		} else if okR {
			stack[sp] = node.right
			sp++
		}
	}
	return best, found
}

// anyHit reports whether any triangle intersects ray orig + t*dir in [tMin, tMax].
func (b *bakeBVH) anyHit(orig, dir [3]float64, tMin, tMax float64) bool {
	if len(b.nodes) == 0 {
		return false
	}
	invDir := safeInvDir(dir)
	var stack [64]int
	sp := 0
	if _, ok := rayAABB(orig, invDir, b.nodes[0].minB, b.nodes[0].maxB, tMin, tMax); ok {
		stack[sp] = 0
		sp++
	}
	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if node.count > 0 {
			for i := node.left; i < node.left+node.count; i++ {
				tri := &b.tris[b.triIndices[i]]
				if _, _, _, ok := rayTriIntersect(orig, dir, tri, tMin, tMax); ok {
					return true
				}
			}
			continue
		}
		if _, ok := rayAABB(orig, invDir, b.nodes[node.left].minB, b.nodes[node.left].maxB, tMin, tMax); ok {
			stack[sp] = node.left
			sp++
		}
		if _, ok := rayAABB(orig, invDir, b.nodes[node.right].minB, b.nodes[node.right].maxB, tMin, tMax); ok {
			stack[sp] = node.right
			sp++
		}
	}
	return false
}

func pointAABBDistSq(p, minB, maxB [3]float64) float64 {
	var d2 float64
	for k := range 3 {
		if p[k] < minB[k] {
			d := minB[k] - p[k]
			d2 += d * d
		} else if p[k] > maxB[k] {
			d := p[k] - maxB[k]
			d2 += d * d
		}
	}
	return d2
}

// closestPointOnTri returns the closest point on triangle (a, b, c) to p and its barycentric (u, v) where q = (1-u-v)*a + u*b + v*c.
func closestPointOnTri(p, a, b, c [3]float64) (q [3]float64, u, v float64) {
	ab := sub3(b, a)
	ac := sub3(c, a)
	ap := sub3(p, a)
	d1 := dot3(ab, ap)
	d2 := dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, 0, 0
	}
	bp := sub3(p, b)
	d3 := dot3(ab, bp)
	d4 := dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, 1, 0
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		w := d1 / (d1 - d3)
		return [3]float64{a[0] + w*ab[0], a[1] + w*ab[1], a[2] + w*ab[2]}, w, 0
	}
	cp := sub3(p, c)
	d5 := dot3(ab, cp)
	d6 := dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, 0, 1
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}, 0, w
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		bc := sub3(c, b)
		return [3]float64{b[0] + w*bc[0], b[1] + w*bc[1], b[2] + w*bc[2]}, 1 - w, w
	}
	denom := 1.0 / (va + vb + vc)
	u = vb * denom
	v = vc * denom
	q = [3]float64{
		a[0] + u*ab[0] + v*ac[0],
		a[1] + u*ab[1] + v*ac[1],
		a[2] + u*ab[2] + v*ac[2],
	}
	return q, u, v
}

// closestPoint returns the closest point on any high-poly triangle to p.
func (b *bakeBVH) closestPoint(p [3]float64) (bakeHit, bool) {
	if len(b.nodes) == 0 {
		return bakeHit{}, false
	}
	bestD2 := math.Inf(1)
	var best bakeHit
	found := false

	type stackItem struct {
		idx int
		d2  float64
	}
	var stack [64]stackItem
	sp := 0
	stack[sp] = stackItem{idx: 0, d2: pointAABBDistSq(p, b.nodes[0].minB, b.nodes[0].maxB)}
	sp++

	for sp > 0 {
		sp--
		item := stack[sp]
		if item.d2 > bestD2 {
			continue
		}
		node := &b.nodes[item.idx]
		if node.count > 0 {
			for i := node.left; i < node.left+node.count; i++ {
				ti := b.triIndices[i]
				tri := &b.tris[ti]
				q, u, v := closestPointOnTri(p, tri.v0, tri.v1, tri.v2)
				d := sub3(q, p)
				d2 := dot3(d, d)
				if !found || d2 < bestD2 || (d2 == bestD2 && ti < best.triIdx) {
					found = true
					bestD2 = d2
					best = bakeHit{triIdx: ti, t: math.Sqrt(d2), u: u, v: v, pos: q}
				}
			}
			continue
		}
		dl := pointAABBDistSq(p, b.nodes[node.left].minB, b.nodes[node.left].maxB)
		dr := pointAABBDistSq(p, b.nodes[node.right].minB, b.nodes[node.right].maxB)
		if dl < dr {
			if dr <= bestD2 {
				stack[sp] = stackItem{idx: node.right, d2: dr}
				sp++
			}
			if dl <= bestD2 {
				stack[sp] = stackItem{idx: node.left, d2: dl}
				sp++
			}
		} else {
			if dl <= bestD2 {
				stack[sp] = stackItem{idx: node.left, d2: dl}
				sp++
			}
			if dr <= bestD2 {
				stack[sp] = stackItem{idx: node.right, d2: dr}
				sp++
			}
		}
	}
	return best, found
}

// worldNormalMatrix returns the 3x3 inverse-transpose of m's upper-left linear block.
func worldNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
	// Column-major Mat4: col0 = (m[0],m[1],m[2]), col1 = (m[4],m[5],m[6]), col2 = (m[8],m[9],m[10])
	a00, a10, a20 := float64(m[0]), float64(m[1]), float64(m[2])
	a01, a11, a21 := float64(m[4]), float64(m[5]), float64(m[6])
	a02, a12, a22 := float64(m[8]), float64(m[9]), float64(m[10])

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20
	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) < 1e-18 {
		return [9]float64{}, false
	}
	invDet := 1.0 / det
	// Cofactor matrix divided by det is directly the inverse-transpose!
	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)
	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10
	// Store row-major for mulMat3Vec.
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}, true
}

func mulMat3Vec(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func mulLinearMat4Vec(m math3d.Mat4, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0])*v[0] + float64(m[4])*v[1] + float64(m[8])*v[2],
		float64(m[1])*v[0] + float64(m[5])*v[1] + float64(m[9])*v[2],
		float64(m[2])*v[0] + float64(m[6])*v[1] + float64(m[10])*v[2],
	}
}

func mat4LinearDet(m math3d.Mat4) float64 {
	a00, a10, a20 := float64(m[0]), float64(m[1]), float64(m[2])
	a01, a11, a21 := float64(m[4]), float64(m[5]), float64(m[6])
	a02, a12, a22 := float64(m[8]), float64(m[9]), float64(m[10])
	return a00*(a11*a22-a12*a21) - a01*(a10*a22-a12*a20) + a02*(a10*a21-a11*a20)
}

// computeSmoothedCageNormals computes area-weighted averaged outward normals per welded world-space position
// across all low-poly meshes so cage rays never split open along hard edges or UV seams.
func computeSmoothedCageNormals(meshes []render3d.Mesh, worlds []math3d.Mat4, diag float64) [][][3]float64 {
	scale := 1e5 / max(diag, 1e-6)
	type vKey [3]int64
	keyOf := func(p [3]float64) vKey {
		return vKey{
			int64(math.Round(p[0] * scale)),
			int64(math.Round(p[1] * scale)),
			int64(math.Round(p[2] * scale)),
		}
	}

	accum := make(map[vKey][3]float64)
	wPositions := make([][][3]float64, len(meshes))

	for mi, m := range meshes {
		nVerts := len(m.Positions)
		wp := make([][3]float64, nVerts)
		world := worlds[mi]
		for i, vp := range m.Positions {
			p := world.TransformPoint(vp)
			wp[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		}
		wPositions[mi] = wp

		nTris := nVerts / 3
		indexed := len(m.Indices) >= 3
		if indexed {
			nTris = len(m.Indices) / 3
		}
		for t := range nTris {
			var idx [3]int
			if indexed {
				idx = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
			} else {
				idx = [3]int{3 * t, 3*t + 1, 3*t + 2}
			}
			if idx[0] >= nVerts || idx[1] >= nVerts || idx[2] >= nVerts {
				continue
			}
			p0, p1, p2 := wp[idx[0]], wp[idx[1]], wp[idx[2]]
			// Cross product magnitude is 2*area, providing natural area weighting.
			fn := cross3(sub3(p1, p0), sub3(p2, p0))
			if dot3(fn, fn) < 1e-24 {
				continue
			}
			for _, vi := range idx {
				k := keyOf(wp[vi])
				cur := accum[k]
				accum[k] = [3]float64{cur[0] + fn[0], cur[1] + fn[1], cur[2] + fn[2]}
			}
		}
	}

	out := make([][][3]float64, len(meshes))
	for mi, m := range meshes {
		nVerts := len(m.Positions)
		cn := make([][3]float64, nVerts)
		wp := wPositions[mi]
		nMat, hasNMat := worldNormalMatrix(worlds[mi])
		for i := range nVerts {
			v := accum[keyOf(wp[i])]
			if dot3(v, v) > 1e-24 {
				cn[i] = unit3(v)
			} else if i < len(m.Normals) {
				n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
				if hasNMat {
					n = mulMat3Vec(nMat, n)
				}
				cn[i] = unit3(n)
			} else {
				cn[i] = [3]float64{0, 1, 0}
			}
		}
		out[mi] = cn
	}
	return out
}
