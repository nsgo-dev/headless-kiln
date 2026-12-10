package scene

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// DefaultConformOffset is the default outward surface clearance (metres) when
// conformTo is set on an AssemblyPart without an explicit conformOffset.
const DefaultConformOffset = 0.008

// FilterModelMaterials drops primitives from a loaded glTF/GLB model scene
// whose source glTF material name matches any entry in hidePatterns (case-insensitive
// substring match). Node hierarchies and skeleton joints are preserved intact.
func FilterModelMaterials(sc *Scene, modelPath string, hidePatterns []string) (int, error) {
	if sc == nil || sc.Built == nil || len(hidePatterns) == 0 {
		return 0, nil
	}
	raw, err := os.ReadFile(modelPath)
	if err != nil {
		return 0, fmt.Errorf("hideMaterials read %s: %w", modelPath, err)
	}
	return FilterModelMaterialsBytes(sc, modelPath, raw, hidePatterns)
}

// FilterModelMaterialsBytes is FilterModelMaterials reading the glTF/GLB bytes from raw.
func FilterModelMaterialsBytes(sc *Scene, modelPath string, raw []byte, hidePatterns []string) (int, error) {
	if sc == nil || sc.Built == nil || len(hidePatterns) == 0 {
		return 0, nil
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		return 0, fmt.Errorf("hideMaterials parse %s: %w", modelPath, err)
	}
	lowerPats := make([]string, 0, len(hidePatterns))
	for _, pat := range hidePatterns {
		if t := strings.ToLower(strings.TrimSpace(pat)); t != "" {
			lowerPats = append(lowerPats, t)
		}
	}
	if len(lowerPats) == 0 {
		return 0, nil
	}
	matchesHide := func(matName string) bool {
		lm := strings.ToLower(matName)
		for _, pat := range lowerPats {
			if strings.Contains(lm, pat) {
				return true
			}
		}
		return false
	}

	// Map glTF node name -> material name per triangle primitive (matching scenemodel.Build's primitive order).
	nodePrimMats := make(map[string][]string, len(doc.Nodes))
	for ni := range doc.Nodes {
		gn := &doc.Nodes[ni]
		if gn.Mesh < 0 || gn.Mesh >= len(doc.Meshes) {
			continue
		}
		mesh := &doc.Meshes[gn.Mesh]
		var mats []string
		for pi := range mesh.Primitives {
			pr := &mesh.Primitives[pi]
			switch pr.Mode {
			case gltf.ModePoints, gltf.ModeLines, gltf.ModeLineLoop, gltf.ModeLineStrip:
				continue
			}
			mName := ""
			if pr.Material >= 0 && pr.Material < len(doc.Materials) {
				mName = doc.Materials[pr.Material].Name
			}
			mats = append(mats, mName)
		}
		if gn.Name != "" {
			nodePrimMats[gn.Name] = mats
		}
		if mesh.Name != "" {
			if _, exists := nodePrimMats[mesh.Name]; !exists {
				nodePrimMats[mesh.Name] = mats
			}
		}
	}

	hidden := 0
	keptDrawables := make([]*scenemodel.Drawable, 0, len(sc.Built.Drawables))
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		var matNames []string
		if d.Node != nil {
			matNames = nodePrimMats[d.Node.Name]
		}
		if len(matNames) != len(d.Parts) {
			keptDrawables = append(keptDrawables, d)
			continue
		}
		keptParts := make([]scenemodel.Part, 0, len(d.Parts))
		for pi := range d.Parts {
			if matchesHide(matNames[pi]) {
				hidden++
				continue
			}
			keptParts = append(keptParts, d.Parts[pi])
		}
		if len(keptParts) > 0 {
			d.Parts = keptParts
			keptDrawables = append(keptDrawables, d)
		}
	}
	sc.Built.Drawables = keptDrawables
	return hidden, nil
}

// garmentTri stores one rest-pose world-space triangle from a reference part
// for fast BVH surface conforming and barycentric skin weight transfer.
type garmentTri struct {
	v0, v1, v2 [3]float64
	n0, n1, n2 [3]float64
	fn         [3]float64
	j0, j1, j2 [4]uint16
	w0, w1, w2 [4]float32
	skinned    bool
	minB, maxB [3]float64
	centroid   [3]float64
}

type garmentSurfaceBVH struct {
	tris       []garmentTri
	nodes      []bakeBVHNode
	triIndices []int
	hasSkin    bool
	skin       *scenemodel.Skin
}

func vec3Len(v [3]float64) float64 {
	return math.Sqrt(dot3(v, v))
}

func buildGarmentSurfaceBVH(drawables []*scenemodel.Drawable) *garmentSurfaceBVH {
	bvh := &garmentSurfaceBVH{}
	skinJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	getJM := func(sk *scenemodel.Skin) []math3d.Mat4 {
		if jm, ok := skinJMs[sk]; ok {
			return jm
		}
		jm := skinRestJointMatrices(sk)
		skinJMs[sk] = jm
		return jm
	}

	for _, d := range drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		nMat, hasNMat := worldNormalMatrix(world)
		var jm []math3d.Mat4
		if d.Skin != nil {
			if bvh.skin == nil {
				bvh.skin = d.Skin
			}
			jm = getJM(d.Skin)
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			nVerts := len(m.Positions)
			if nVerts < 3 {
				continue
			}
			skinned := d.Skin != nil && p.Skin != nil && skinLengthsMatch(p)
			if skinned {
				bvh.hasSkin = true
			}
			hasNorm := len(m.Normals) == nVerts
			wPos := make([][3]float64, nVerts)
			wNrm := make([][3]float64, nVerts)
			for i, vp := range m.Positions {
				var wp math3d.Vec3
				if skinned {
					if d.Skin.WorldSpace {
						wp = vp
					} else {
						bm := blendRestMatrix(p.Skin.Joints[i], p.Skin.Weights[i], jm)
						wp = bm.TransformPoint(vp)
					}
				} else {
					wp = world.TransformPoint(vp)
				}
				wPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				if hasNorm {
					n := m.Normals[i]
					if skinned {
						if d.Skin.WorldSpace {
							wNrm[i] = unit3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)})
						} else {
							bm := blendRestMatrix(p.Skin.Joints[i], p.Skin.Weights[i], jm)
							if bnm, ok := worldNormalMatrix(bm); ok {
								wNrm[i] = unit3(mulMat3Vec(bnm, [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}))
							} else {
								wNrm[i] = unit3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)})
							}
						}
					} else if hasNMat {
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
				fn := cross3(sub3(v1, v0), sub3(v2, v0))
				if vec3Len(fn) < 1e-12 {
					continue
				}
				fn = unit3(fn)
				n0, n1, n2 := fn, fn, fn
				if hasNorm {
					if vec3Len(wNrm[idx[0]]) > 1e-6 {
						n0 = wNrm[idx[0]]
					}
					if vec3Len(wNrm[idx[1]]) > 1e-6 {
						n1 = wNrm[idx[1]]
					}
					if vec3Len(wNrm[idx[2]]) > 1e-6 {
						n2 = wNrm[idx[2]]
					}
				}
				gt := garmentTri{
					v0: v0, v1: v1, v2: v2,
					n0: n0, n1: n1, n2: n2,
					fn:      fn,
					skinned: skinned,
					minB: [3]float64{
						math.Min(v0[0], math.Min(v1[0], v2[0])),
						math.Min(v0[1], math.Min(v1[1], v2[1])),
						math.Min(v0[2], math.Min(v1[2], v2[2])),
					},
					maxB: [3]float64{
						math.Max(v0[0], math.Max(v1[0], v2[0])),
						math.Max(v0[1], math.Max(v1[1], v2[1])),
						math.Max(v0[2], math.Max(v1[2], v2[2])),
					},
					centroid: [3]float64{
						(v0[0] + v1[0] + v2[0]) / 3,
						(v0[1] + v1[1] + v2[1]) / 3,
						(v0[2] + v1[2] + v2[2]) / 3,
					},
				}
				if skinned {
					gt.j0 = p.Skin.Joints[idx[0]]
					gt.j1 = p.Skin.Joints[idx[1]]
					gt.j2 = p.Skin.Joints[idx[2]]
					nw0 := render3d.NormalizeSkinWeights(p.Skin.Weights[idx[0]])
					nw1 := render3d.NormalizeSkinWeights(p.Skin.Weights[idx[1]])
					nw2 := render3d.NormalizeSkinWeights(p.Skin.Weights[idx[2]])
					gt.w0 = [4]float32{nw0.X, nw0.Y, nw0.Z, nw0.W}
					gt.w1 = [4]float32{nw1.X, nw1.Y, nw1.Z, nw1.W}
					gt.w2 = [4]float32{nw2.X, nw2.Y, nw2.Z, nw2.W}
				}
				bvh.tris = append(bvh.tris, gt)
			}
		}
	}

	bvh.triIndices = make([]int, len(bvh.tris))
	for i := range bvh.triIndices {
		bvh.triIndices[i] = i
	}
	if len(bvh.tris) > 0 {
		bvh.nodes = make([]bakeBVHNode, 0, len(bvh.tris)*2)
		bvh.buildNode(0, len(bvh.tris))
	}
	return bvh
}

func (b *garmentSurfaceBVH) buildNode(start, end int) int {
	nodeIdx := len(b.nodes)
	b.nodes = append(b.nodes, bakeBVHNode{})

	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := minB
	cMax := maxB
	for i := start; i < end; i++ {
		tr := &b.tris[b.triIndices[i]]
		for a := range 3 {
			if tr.minB[a] < minB[a] {
				minB[a] = tr.minB[a]
			}
			if tr.maxB[a] > maxB[a] {
				maxB[a] = tr.maxB[a]
			}
			if tr.centroid[a] < cMin[a] {
				cMin[a] = tr.centroid[a]
			}
			if tr.centroid[a] > cMax[a] {
				cMax[a] = tr.centroid[a]
			}
		}
	}

	count := end - start
	if count <= 4 {
		b.nodes[nodeIdx] = bakeBVHNode{minB: minB, maxB: maxB, left: start, count: count}
		return nodeIdx
	}
	axis := 0
	span := cMax[0] - cMin[0]
	for a := 1; a < 3; a++ {
		if s := cMax[a] - cMin[a]; s > span {
			span = s
			axis = a
		}
	}
	if span < 1e-9 {
		b.nodes[nodeIdx] = bakeBVHNode{minB: minB, maxB: maxB, left: start, count: count}
		return nodeIdx
	}

	mid := (start + end) / 2
	sub := b.triIndices[start:end]
	slices.SortFunc(sub, func(a, c int) int {
		ca, cc := b.tris[a].centroid[axis], b.tris[c].centroid[axis]
		if ca < cc {
			return -1
		}
		if ca > cc {
			return 1
		}
		if a < c {
			return -1
		}
		if a > c {
			return 1
		}
		return 0
	})
	leftIdx := b.buildNode(start, mid)
	rightIdx := b.buildNode(mid, end)
	b.nodes[nodeIdx] = bakeBVHNode{minB: minB, maxB: maxB, left: leftIdx, right: rightIdx}
	return nodeIdx
}

func (b *garmentSurfaceBVH) closestPoint(p [3]float64, requireSkinned bool) (bakeHit, bool) {
	if len(b.nodes) == 0 {
		return bakeHit{}, false
	}
	bestDistSq := math.Inf(1)
	var best bakeHit
	found := false

	var stack [64]int
	sp := 1
	stack[0] = 0
	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if pointAABBDistSq(p, node.minB, node.maxB) >= bestDistSq {
			continue
		}
		if node.count > 0 {
			for i := node.left; i < node.left+node.count; i++ {
				ti := b.triIndices[i]
				tr := &b.tris[ti]
				if requireSkinned && !tr.skinned {
					continue
				}
				q, u, v := closestPointOnTri(p, tr.v0, tr.v1, tr.v2)
				d := sub3(p, q)
				d2 := dot3(d, d)
				if !found || d2 < bestDistSq || (d2 == bestDistSq && ti < best.triIdx) {
					bestDistSq = d2
					best = bakeHit{triIdx: ti, t: math.Sqrt(d2), u: u, v: v, pos: q}
					found = true
				}
			}
			continue
		}
		dl := pointAABBDistSq(p, b.nodes[node.left].minB, b.nodes[node.left].maxB)
		dr := pointAABBDistSq(p, b.nodes[node.right].minB, b.nodes[node.right].maxB)
		if dl < dr {
			if dr < bestDistSq {
				stack[sp] = node.right
				sp++
			}
			if dl < bestDistSq {
				stack[sp] = node.left
				sp++
			}
		} else {
			if dl < bestDistSq {
				stack[sp] = node.left
				sp++
			}
			if dr < bestDistSq {
				stack[sp] = node.right
				sp++
			}
		}
	}
	return best, found
}

// conformDrawablesToSurface pushes any garment vertices that lie inside or closer
// than offset to the target surface outward along the target surface normal, then
// runs one smoothing pass on the displacement field so cloth remains crease-free.
func conformDrawablesToSurface(drawables []*scenemodel.Drawable, surf *garmentSurfaceBVH, offset float64) int {
	if surf == nil || len(surf.tris) == 0 {
		return 0
	}
	if offset <= 0 {
		offset = DefaultConformOffset
	}
	capture := math.Max(offset*6.0, 0.045)
	pushedTotal := 0

	for _, d := range drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		invWorld, ok := world.Inverse()
		if !ok {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				continue
			}
			wPos := make([][3]float64, nVerts)
			delta := make([][3]float64, nVerts)
			moved := make([]bool, nVerts)
			anyMoved := false
			for i, vp := range p.Mesh.Positions {
				wp := world.TransformPoint(vp)
				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wPos[i] = pt
				hit, ok := surf.closestPoint(pt, false)
				if !ok || hit.t > capture {
					continue
				}
				tr := &surf.tris[hit.triIdx]
				w0 := 1 - hit.u - hit.v
				n := unit3([3]float64{
					w0*tr.n0[0] + hit.u*tr.n1[0] + hit.v*tr.n2[0],
					w0*tr.n0[1] + hit.u*tr.n1[1] + hit.v*tr.n2[1],
					w0*tr.n0[2] + hit.u*tr.n1[2] + hit.v*tr.n2[2],
				})
				if vec3Len(n) < 1e-6 {
					n = tr.fn
				}
				signed := dot3(sub3(pt, hit.pos), n)
				if signed < offset {
					push := offset - signed
					delta[i] = [3]float64{n[0] * push, n[1] * push, n[2] * push}
					moved[i] = true
					anyMoved = true
					pushedTotal++
				}
			}
			if !anyMoved {
				continue
			}

			// One-pass Laplacian smoothing on displacement vectors over triangle adjacency
			// preserves cloth smoothness where conformed and un-conformed regions meet.
			if len(p.Mesh.Indices) >= 3 {
				adj := make([][]int, nVerts)
				for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
					i0, i1, i2 := int(p.Mesh.Indices[t]), int(p.Mesh.Indices[t+1]), int(p.Mesh.Indices[t+2])
					if i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
						continue
					}
					adj[i0] = append(adj[i0], i1, i2)
					adj[i1] = append(adj[i1], i0, i2)
					adj[i2] = append(adj[i2], i0, i1)
				}
				smoothDelta := make([][3]float64, nVerts)
				for i := range nVerts {
					if len(adj[i]) == 0 {
						smoothDelta[i] = delta[i]
						continue
					}
					var sum [3]float64
					for _, nb := range adj[i] {
						sum[0] += delta[nb][0]
						sum[1] += delta[nb][1]
						sum[2] += delta[nb][2]
					}
					invN := 1.0 / float64(len(adj[i]))
					avg := [3]float64{sum[0] * invN, sum[1] * invN, sum[2] * invN}
					if moved[i] {
						// Never reduce clearance below the minimum push; blend only outward.
						smoothDelta[i] = [3]float64{
							0.70*delta[i][0] + 0.30*avg[0],
							0.70*delta[i][1] + 0.30*avg[1],
							0.70*delta[i][2] + 0.30*avg[2],
						}
					} else if vec3Len(avg) > 1e-6 {
						smoothDelta[i] = [3]float64{0.35 * avg[0], 0.35 * avg[1], 0.35 * avg[2]}
					}
				}
				delta = smoothDelta
			}

			for i := range nVerts {
				wp := math3d.Vec3{
					X: float32(wPos[i][0] + delta[i][0]),
					Y: float32(wPos[i][1] + delta[i][1]),
					Z: float32(wPos[i][2] + delta[i][2]),
				}
				p.Mesh.Positions[i] = invWorld.TransformPoint(wp)
			}
			recomputeSmoothMeshNormals(&p.Mesh)
		}
	}
	return pushedTotal
}

// transferSkinToDrawables binds every drawable in drawables to targetSkin by
// sampling nearest-triangle barycentric joint weights from surf at rest pose,
// baking vertices into targetSkin's bind space, and parenting mesh nodes at
// identity under root per glTF 2.0 skinning rules.
func transferSkinToDrawables(root *scene3d.Node, drawables []*scenemodel.Drawable, targetSkin *scenemodel.Skin, surf *garmentSurfaceBVH) error {
	if targetSkin == nil || surf == nil || !surf.hasSkin {
		return errors.New("transferSkinFrom target has no skinned geometry")
	}
	restJM := skinRestJointMatrices(targetSkin)

	type jwPair struct {
		j uint16
		w float32
	}

	for _, d := range drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		nMat, hasNMat := worldNormalMatrix(world)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				continue
			}
			hasNorm := len(p.Mesh.Normals) == nVerts
			joints := make([][4]uint16, nVerts)
			weights := make([]math3d.Vec4, nVerts)
			newPos := make([]math3d.Vec3, nVerts)
			var newNorm []math3d.Vec3
			if hasNorm {
				newNorm = make([]math3d.Vec3, nVerts)
			}

			accum := make([]jwPair, 0, 12)
			for i, vp := range p.Mesh.Positions {
				wp := world.TransformPoint(vp)
				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				hit, ok := surf.closestPoint(pt, true)
				if !ok {
					joints[i] = [4]uint16{0, 0, 0, 0}
					weights[i] = math3d.Vec4{X: 1}
					newPos[i] = wp
					if hasNorm {
						newNorm[i] = p.Mesh.Normals[i]
					}
					continue
				}
				tr := &surf.tris[hit.triIdx]
				bw := [3]float32{float32(1 - hit.u - hit.v), float32(hit.u), float32(hit.v)}
				cj := [3][4]uint16{tr.j0, tr.j1, tr.j2}
				cw := [3][4]float32{tr.w0, tr.w1, tr.w2}

				accum = accum[:0]
				for ci := range 3 {
					if bw[ci] <= 1e-6 {
						continue
					}
					for k := range 4 {
						w := cw[ci][k] * bw[ci]
						if w <= 1e-6 {
							continue
						}
						j := cj[ci][k]
						merged := false
						for ai := range accum {
							if accum[ai].j == j {
								accum[ai].w += w
								merged = true
								break
							}
						}
						if !merged {
							accum = append(accum, jwPair{j: j, w: w})
						}
					}
				}
				slices.SortFunc(accum, func(a, b jwPair) int {
					if a.w > b.w {
						return -1
					}
					if a.w < b.w {
						return 1
					}
					if a.j < b.j {
						return -1
					}
					if a.j > b.j {
						return 1
					}
					return 0
				})
				var j4 [4]uint16
				var w4 [4]float32
				sumW := float32(0)
				lim := min(4, len(accum))
				for k := range lim {
					j4[k] = accum[k].j
					w4[k] = accum[k].w
					sumW += accum[k].w
				}
				if sumW <= 1e-6 {
					j4 = [4]uint16{0, 0, 0, 0}
					w4 = [4]float32{1, 0, 0, 0}
				} else {
					invS := 1 / sumW
					for k := range 4 {
						w4[k] *= invS
					}
				}
				joints[i] = j4
				weights[i] = math3d.Vec4{X: w4[0], Y: w4[1], Z: w4[2], W: w4[3]}

				if targetSkin.WorldSpace {
					newPos[i] = wp
				} else {
					bm := blendRestMatrix(j4, weights[i], restJM)
					if invBM, invOK := bm.Inverse(); invOK {
						newPos[i] = invBM.TransformPoint(wp)
					} else {
						newPos[i] = wp
					}
				}
				if hasNorm {
					n := p.Mesh.Normals[i]
					wn := math3d.Vec3{X: n.X, Y: n.Y, Z: n.Z}
					if hasNMat {
						v := unit3(mulMat3Vec(nMat, [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}))
						wn = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
					}
					if !targetSkin.WorldSpace {
						bm := blendRestMatrix(j4, weights[i], restJM)
						if invBM, invOK := bm.Inverse(); invOK {
							if inm, nmOK := worldNormalMatrix(invBM); nmOK {
								v := unit3(mulMat3Vec(inm, [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}))
								wn = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
							}
						}
					}
					newNorm[i] = wn.Norm()
				}
			}

			p.Mesh.Positions = newPos
			if hasNorm {
				p.Mesh.Normals = newNorm
			}
			p.LODs = nil
			p.Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
		}

		// Reparent skinned drawable node at identity under root so glTF skinning
		// evaluates directly from the shared skeleton without double transforms.
		if err := d.Node.SetParent(root, false); err != nil {
			return fmt.Errorf("reparent skinned drawable %q: %w", d.Node.Name, err)
		}
		d.Node.SetLocal(math3d.TransformIdentity())
		d.Skin = targetSkin
	}
	return nil
}

func recomputeSmoothMeshNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 || len(m.Indices) < 3 {
		return
	}
	acc := make([]math3d.Vec3, n)
	for t := 0; t+2 < len(m.Indices); t += 3 {
		i0, i1, i2 := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		e1 := m.Positions[i1].Sub(m.Positions[i0])
		e2 := m.Positions[i2].Sub(m.Positions[i0])
		fn := e1.Cross(e2)
		acc[i0] = acc[i0].Add(fn)
		acc[i1] = acc[i1].Add(fn)
		acc[i2] = acc[i2].Add(fn)
	}
	if len(m.Normals) != n {
		m.Normals = make([]math3d.Vec3, n)
	}
	for i := range n {
		if acc[i].LenSq() > 1e-12 {
			m.Normals[i] = acc[i].Norm()
		}
	}
}
