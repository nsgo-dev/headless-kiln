package sceneface

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TransferSkinWeights transfers the skeleton and vertex skin weights from the rigged source scene src onto the target scene dst, matching each target vertex to the source by opts.Mapping (nearest-surface barycentric interpolation via surfaceBVH by default), with optional distance falloff, cutoff, blending with the target's own weights, smoothing and k-nearest vertex fallback.
// It returns a new built scene carrying src's skeleton hierarchy and dst's meshes bound to it, each vertex baked into the skin's bind space so the rest pose keeps it where dst placed it.
func TransferSkinWeights(src, dst *scenemodel.Built, opts scenelod.TransferWeightsOptions) (*scenemodel.Built, scenelod.SkinWeightReport, error) {
	var rep scenelod.SkinWeightReport
	if src == nil || dst == nil {
		return nil, rep, errors.New("transfer weights: both source and target scenes are required")
	}
	if opts.MaxDistance < 0 || math.IsNaN(opts.MaxDistance) || math.IsInf(opts.MaxDistance, 0) {
		return nil, rep, fmt.Errorf("transfer weights: max distance must be >= 0, got %g", opts.MaxDistance)
	}
	if opts.Cutoff < 0 || math.IsNaN(opts.Cutoff) || math.IsInf(opts.Cutoff, 0) {
		return nil, rep, fmt.Errorf("transfer weights: cutoff must be >= 0, got %g", opts.Cutoff)
	}
	if opts.Keep < 0 || opts.Keep > 1 || math.IsNaN(opts.Keep) {
		return nil, rep, fmt.Errorf("transfer weights: keep must be in [0, 1], got %g", opts.Keep)
	}
	if opts.Smooth < 0 {
		return nil, rep, fmt.Errorf("transfer weights: smooth must be >= 0, got %d", opts.Smooth)
	}
	mapping, err := scenelod.ParseSkinMapping(string(opts.Mapping))
	if err != nil {
		return nil, rep, fmt.Errorf("transfer weights: %w", err)
	}
	kNearest := opts.KNearest
	if kNearest <= 0 {
		kNearest = 4
	}

	// Locate the single skin on src.
	var srcSkins []*scenemodel.Skin
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range src.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p) && len(d.Skin.Joints) > 0 && !seenSkin[d.Skin] {
				seenSkin[d.Skin] = true
				srcSkins = append(srcSkins, d.Skin)
			}
		}
	}
	if len(srcSkins) == 0 {
		return nil, rep, errors.New("transfer weights: source model has no skin")
	}
	if len(srcSkins) > 1 {
		return nil, rep, fmt.Errorf("transfer weights: source model has %d skins, want 1", len(srcSkins))
	}
	srcSkin := srcSkins[0]
	restJM := scenecore2.SkinRestJointMatrices(srcSkin)

	// Gather source vertices and triangles in rest world space.
	type srcVertex struct {
		pos     [3]float64
		joints  [4]uint16
		weights math3d.Vec4
	}
	type srcTri struct {
		v0, v1, v2 int
	}
	var srcVerts []srcVertex
	var srcTris []srcTri
	var triCoords [][3][3]float64

	for _, d := range src.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.Skin != srcSkin {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
				continue
			}
			base := len(srcVerts)
			nVerts := len(p.Mesh.Positions)
			for v, pos := range p.Mesh.Positions {
				wp := pos
				if !srcSkin.WorldSpace {
					wp = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], restJM).TransformPoint(pos)
				}
				w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				srcVerts = append(srcVerts, srcVertex{
					pos:     [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)},
					joints:  p.Skin.Joints[v],
					weights: w,
				})
			}
			addTri := func(i0, i1, i2 int) {
				if i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				a, b, c := srcVerts[base+i0].pos, srcVerts[base+i1].pos, srcVerts[base+i2].pos
				if scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))) <= 1e-18 {
					return
				}
				srcTris = append(srcTris, srcTri{base + i0, base + i1, base + i2})
				triCoords = append(triCoords, [3][3]float64{a, b, c})
			}
			idx := p.Mesh.Indices
			if len(idx) >= 3 {
				for t := 0; t+2 < len(idx); t += 3 {
					addTri(int(idx[t]), int(idx[t+1]), int(idx[t+2]))
				}
			} else {
				for t := 0; t+2 < nVerts; t += 3 {
					addTri(t, t+1, t+2)
				}
			}
		}
	}
	if len(srcVerts) == 0 {
		return nil, rep, errors.New("transfer weights: source skin has no vertices")
	}

	bvh := scenecore8.NewSurfaceBVH(triCoords)

	// Find root node in src's hierarchy where dst drawables will attach.
	root := srcSkin.Joints[0]
	if root == nil {
		return nil, rep, fmt.Errorf("transfer weights: source skin %q joint 0 has no node", srcSkin.Name)
	}
	layers := map[*scene3d.Node]bool{}
	for _, ln := range src.Layers {
		layers[ln] = true
	}
	for !layers[root] && root.Parent() != nil {
		root = root.Parent()
	}

	// Collect existing node names under root to avoid collisions.
	usedNames := map[string]bool{}
	var collectNames func(n *scene3d.Node)
	collectNames = func(n *scene3d.Node) {
		usedNames[n.Name] = true
		for _, c := range n.Children() {
			collectNames(c)
		}
	}
	collectNames(root)

	// Gather visible target drawables.
	var dstDraws []*scenemodel.Drawable
	for _, d := range dst.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		dstDraws = append(dstDraws, d)
	}
	if len(dstDraws) == 0 {
		return nil, rep, errors.New("transfer weights: target model has no visible mesh")
	}

	// kNearestWeights computes inverse-distance weighted influences from the k nearest source vertices.
	type cand struct {
		idx  int
		dist float64
	}
	kNearestWeights := func(pt [3]float64) []scenecore3.JointWeight {
		k := min(kNearest, len(srcVerts))
		best := make([]cand, 0, k+1)
		for i := range srcVerts {
			d := scenecore3.Sub3(pt, srcVerts[i].pos)
			dist := math.Sqrt(scenecore3.Dot3(d, d))
			if len(best) < k || dist < best[len(best)-1].dist {
				pos := len(best)
				for pos > 0 && (dist < best[pos-1].dist || (dist == best[pos-1].dist && i < best[pos-1].idx)) {
					pos--
				}
				if len(best) < k {
					best = append(best, cand{})
				}
				copy(best[pos+1:], best[pos:])
				best[pos] = cand{idx: i, dist: dist}
			}
		}
		var out []scenecore3.JointWeight
		for _, c := range best {
			invD := 1.0 / (c.dist + 1e-6)
			sv := &srcVerts[c.idx]
			for _, e := range scenecore6.UnpackInfluences(sv.joints, sv.weights) {
				out = append(out, scenecore3.JointWeight{Joint: e.Joint, Weight: e.Weight * invD})
			}
		}
		return scenecore6.MergeJointWeights(out)
	}

	// Cache existing dst rest matrices if dst was already skinned, and map its joints onto src's by name for the weights it keeps.
	dstJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	dstRemap := map[*scenemodel.Skin][]int{}
	srcJointByName := map[string]int{}
	for i, j := range srcSkin.Joints {
		if j != nil {
			if _, dup := srcJointByName[j.Name]; !dup {
				srcJointByName[j.Name] = i
			}
		}
	}
	for _, d := range dstDraws {
		if d.Skin == nil {
			continue
		}
		if _, ok := dstRemap[d.Skin]; !ok {
			remap := make([]int, len(d.Skin.Joints))
			for i, j := range d.Skin.Joints {
				remap[i] = -1
				if j == nil {
					continue
				}
				if si, ok := srcJointByName[j.Name]; ok {
					remap[i] = si
				}
			}
			dstRemap[d.Skin] = remap
		}
		if !d.Skin.WorldSpace {
			if _, ok := dstJMs[d.Skin]; !ok {
				dstJMs[d.Skin] = scenecore2.SkinRestJointMatrices(d.Skin)
			}
		}
	}

	// cornerWeights blends the influences of source triangle ti's corners at the point of it closest to pt.
	cornerWeights := func(ti int32, pt [3]float64) []scenecore3.JointWeight {
		tr := srcTris[ti]
		tc := triCoords[ti]
		_, u, vv := scenecore4.ClosestPointOnTri(pt, tc[0], tc[1], tc[2])
		bw := [3]float64{1 - u - vv, u, vv}
		vs := [3]int{tr.v0, tr.v1, tr.v2}
		var entries []scenecore3.JointWeight
		for ci := range 3 {
			if bw[ci] <= 1e-9 {
				continue
			}
			sv := &srcVerts[vs[ci]]
			for _, e := range scenecore6.UnpackInfluences(sv.joints, sv.weights) {
				entries = append(entries, scenecore3.JointWeight{Joint: e.Joint, Weight: e.Weight * bw[ci]})
			}
		}
		return scenecore6.MergeJointWeights(entries)
	}
	var grid *pointGrid
	if mapping == scenelod.SkinMapNearest {
		pos := make([][3]float64, len(srcVerts))
		for i := range srcVerts {
			pos[i] = srcVerts[i].pos
		}
		grid = newPointGrid(pos, nil)
	}
	// match finds the source influences of the target vertex at pt with unit world normal n (zero when it has none) by the chosen mapping, and how far away it found them; ok is false when the mapping finds nothing.
	match := func(pt, n [3]float64) (entries []scenecore3.JointWeight, dist float64, ok bool) {
		switch mapping {
		case scenelod.SkinMapNearest:
			i, d := grid.Nearest(pt, [3]float64{}, false)
			if i < 0 {
				return nil, 0, false
			}
			return scenecore6.UnpackInfluences(srcVerts[i].joints, srcVerts[i].weights), d, true
		case scenelod.SkinMapProjected:
			if scenecore3.Dot3(n, n) == 0 {
				return nil, 0, false
			}
			reach := math.Inf(1)
			if opts.Cutoff > 0 {
				reach = opts.Cutoff
			}
			best, bestTri := math.Inf(1), int32(-1)
			bvh.Walk(pt, n, -reach, reach, func(ti int32) bool {
				if t, hit := scenecore5.RayTriSlack(pt, n, &bvh.Tris[ti], 1e-6); hit && (math.Abs(t) < best || (math.Abs(t) == best && ti < bestTri)) {
					best, bestTri = math.Abs(t), ti
				}
				return true
			})
			if bestTri < 0 {
				return nil, 0, false
			}
			return cornerWeights(bestTri, pt), best, true
		}
		ti, d := bvh.Closest(pt, nil)
		if ti < 0 {
			return nil, 0, false
		}
		return cornerWeights(ti, pt), d, true
	}
	// normalized scales entries to sum to share.
	normalized := func(entries []scenecore3.JointWeight, share float64) []scenecore3.JointWeight {
		sum := 0.0
		for _, e := range entries {
			sum += e.Weight
		}
		if sum <= 0 || share <= 0 {
			return nil
		}
		out := make([]scenecore3.JointWeight, len(entries))
		for i, e := range entries {
			out[i] = scenecore3.JointWeight{Joint: e.Joint, Weight: e.Weight / sum * share}
		}
		return out
	}

	// Transfer weights onto every visible target drawable and bake into srcSkin's bind space.
	for _, d := range dstDraws {
		world := d.Node.WorldMatrix()
		nMat, hasNMat := scenecore1.WorldNormalMatrix(world)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				continue
			}
			wasSkinned := scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p)
			hasNorm := len(p.Mesh.Normals) == nVerts

			joints := make([][4]uint16, nVerts)
			weights := make([]math3d.Vec4, nVerts)
			worldPos := make([]math3d.Vec3, nVerts)
			var worldNorm []math3d.Vec3
			if hasNorm {
				worldNorm = make([]math3d.Vec3, nVerts)
			}

			for v, vp := range p.Mesh.Positions {
				var wp math3d.Vec3
				var wn math3d.Vec3
				if wasSkinned {
					if d.Skin.WorldSpace {
						wp = vp
						if hasNorm {
							wn = p.Mesh.Normals[v]
						}
					} else {
						bm := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], dstJMs[d.Skin])
						wp = bm.TransformPoint(vp)
						if hasNorm {
							if nm, ok := math3d.NormalMatrix(bm); ok {
								wn = nm.MulVec3(p.Mesh.Normals[v])
							} else {
								wn = p.Mesh.Normals[v]
							}
						}
					}
				} else {
					wp = world.TransformPoint(vp)
					if hasNorm {
						wn = p.Mesh.Normals[v]
						if hasNMat {
							nv := scenesculpt.Unit3(scenecore1.MulMat3Vec(nMat, [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}))
							wn = math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
						}
					}
				}
				worldPos[v] = wp
				if hasNorm {
					worldNorm[v] = wn
				}

				// The target's own influences, on the joints src shares by name.
				var own []scenecore3.JointWeight
				if wasSkinned {
					remap := dstRemap[d.Skin]
					for _, e := range scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v]) {
						if int(e.Joint) < len(remap) && remap[e.Joint] >= 0 {
							own = append(own, scenecore3.JointWeight{Joint: uint16(remap[e.Joint]), Weight: e.Weight})
						}
					}
					own = scenecore6.MergeJointWeights(own)
				}

				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				var nrm [3]float64
				if hasNorm && wn.LenSq() > 1e-12 {
					nrm = scenesculpt.Unit3([3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)})
				}
				entries, dist, ok := match(pt, nrm)
				switch {
				case !ok || (opts.Cutoff > 0 && dist > opts.Cutoff):
					rep.Unmatched++
					if len(own) > 0 {
						entries = own
					} else {
						entries = kNearestWeights(pt)
						rep.FallbackVertices++
					}
				default:
					rep.MaxDistance = max(rep.MaxDistance, dist)
					if opts.MaxDistance > 0 && dist > opts.MaxDistance {
						// Smooth distance falloff toward k-nearest vertex fallback.
						t := math.Min(1.0, (dist-opts.MaxDistance)/opts.MaxDistance)
						entries = scenecore6.MergeJointWeights(append(normalized(entries, 1-t), normalized(kNearestWeights(pt), t)...))
						rep.FallbackVertices++
					}
					if opts.Keep > 0 && len(own) > 0 {
						entries = scenecore6.MergeJointWeights(append(normalized(entries, 1-opts.Keep), normalized(own, opts.Keep)...))
					}
				}

				j4, w4, _ := scenecore7.PackInfluences(entries, 4, 0)
				joints[v] = j4
				weights[v] = w4
				rep.Transferred++
				rep.Vertices++
			}

			ps := &scenemodel.PartSkin{Joints: joints, Weights: weights}
			if opts.Smooth > 0 {
				var srep scenelod.SkinWeightReport
				scenelod.SmoothPartSkin(p.Mesh, ps, len(srcSkin.Joints), opts.Smooth, 0.5, nil, &srep)
				rep.Smoothed += srep.Smoothed
				rep.SmoothIterations = opts.Smooth
			}

			newPos := make([]math3d.Vec3, nVerts)
			var newNorm []math3d.Vec3
			if hasNorm {
				newNorm = make([]math3d.Vec3, nVerts)
			}
			for v := range nVerts {
				j4, w4 := joints[v], weights[v]
				nz := 0
				for _, w := range [4]float32{w4.X, w4.Y, w4.Z, w4.W} {
					if w > 0 {
						nz++
					}
				}
				rep.MaxInfluences = max(rep.MaxInfluences, nz)
				wp := worldPos[v]
				var wn math3d.Vec3
				if hasNorm {
					wn = worldNorm[v]
				}
				if srcSkin.WorldSpace {
					newPos[v] = wp
					if hasNorm {
						newNorm[v] = wn
					}
				} else {
					bm := scenecore2.BlendRestMatrix(j4, w4, restJM)
					if invBM, ok := bm.Inverse(); ok {
						newPos[v] = invBM.TransformPoint(wp)
						if hasNorm {
							if nm, ok := math3d.NormalMatrix(invBM); ok {
								bn := nm.MulVec3(wn)
								if bn.LenSq() > 1e-12 {
									bn = bn.Norm()
								}
								newNorm[v] = bn
							} else {
								newNorm[v] = wn
							}
						}
					} else {
						newPos[v] = wp
						if hasNorm {
							newNorm[v] = wn
						}
					}
				}
			}

			m := scenecore2.CloneMesh(p.Mesh)
			m.Positions = newPos
			if hasNorm {
				m.Normals = newNorm
			}
			if p.Material.NormalTexture != nil && len(m.UVs) == len(m.Positions) {
				if err := scenemesh.GltfTangents(&m); err != nil {
					return nil, rep, fmt.Errorf("transfer weights: tangents: %w", err)
				}
			}
			p.Mesh = m
			p.Skin = ps
			p.LODs = nil
		}

		// Attach mesh node under src's skeleton root at identity per glTF 2.0 skinning rules.
		if usedNames[d.Node.Name] {
			baseName := d.Node.Name + "_transferred"
			candName := baseName
			for suffix := 2; usedNames[candName]; suffix++ {
				candName = fmt.Sprintf("%s_%d", baseName, suffix)
			}
			d.Node.Name = candName
		}
		usedNames[d.Node.Name] = true
		if par := d.Node.Parent(); par != nil {
			par.RemoveChild(d.Node)
		}
		d.Node.SetLocal(math3d.TransformIdentity())
		if err := root.AddChild(d.Node); err != nil {
			return nil, rep, fmt.Errorf("transfer weights: attach %s: %w", d.Node.Name, err)
		}
		d.Skin = srcSkin
	}

	out := &scenemodel.Built{
		Nodes3D:   src.Nodes3D,
		Drawables: dstDraws,
		Models:    src.Models,
		Meshes:    dst.Meshes,
		Materials: dst.Materials,
	}
	if srcSkin.WorldSpace {
		out.Skins = []*scenemodel.Skin{srcSkin}
	}
	return out, rep, nil
}
