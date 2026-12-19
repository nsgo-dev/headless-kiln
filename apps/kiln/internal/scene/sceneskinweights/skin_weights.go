package sceneskinweights

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SkinBonesSummary returns the bones of the primary skin in b (whether glTF or envelope),
// with each bone's rest head, tail, parent name, and weighted vertex count.
func SkinBonesSummary(b *scenemodel.Built) []sceneautorig.AutoRigBone {
	if b == nil {
		return nil
	}
	var sk *scenemodel.Skin
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.Skin == nil {
			continue
		}
		sk = d.Skin
		break
	}
	if sk == nil && len(b.Skins) > 0 {
		sk = b.Skins[0]
	}
	if sk == nil || len(sk.Joints) == 0 {
		return nil
	}
	in := make(map[*scene3d.Node]bool, len(sk.Joints))
	for _, j := range sk.Joints {
		if j != nil {
			in[j] = true
		}
	}
	vertCounts := make([]int, len(sk.Joints))
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.Skin != sk {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
				continue
			}
			for v := range p.Mesh.Positions {
				for _, e := range scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v]) {
					if int(e.Joint) < len(vertCounts) {
						vertCounts[e.Joint]++
					}
				}
			}
		}
	}
	out := make([]sceneautorig.AutoRigBone, 0, len(sk.Joints))
	for i, j := range sk.Joints {
		if j == nil {
			continue
		}
		head := j.WorldMatrix().TransformPoint(math3d.Vec3{})
		tail := head
		found := false
		for _, c := range j.Children() {
			if in[c] {
				tail, found = c.WorldMatrix().TransformPoint(math3d.Vec3{}), true
				break
			}
		}
		if !found {
			tail = head.Add(math3d.Vec3{Y: 0.05})
		}
		bn := sceneautorig.AutoRigBone{
			Name:     j.Name,
			Head:     scenescatter.InternalVec(head),
			Tail:     scenescatter.InternalVec(tail),
			Vertices: vertCounts[i],
		}
		if p := j.Parent(); p != nil && in[p] {
			bn.Parent = p.Name
		}
		out = append(out, bn)
	}
	return out
}

// MirrorSkinWeights symmetrizes skin weights across opts.Axis from the source side to the target side, as Blender's vertex group Symmetrize with X-Mirror: a target vertex copies the source vertex within opts.Tolerance of its mirrored rest position, else interpolates barycentrically at the nearest point of its mesh's source-side surface, with L/R bone pairs swapped.
// Source vertices keep their weights; centre-line vertices that are not symmetric average each joint's weight with its partner's.
func MirrorSkinWeights(b *scenemodel.Built, opts scenelod.MirrorWeightsOptions) (scenelod.SkinWeightReport, error) {
	var rep scenelod.SkinWeightReport
	axis := opts.Axis
	if axis == "" {
		axis = "x"
	}
	var axisIdx int
	switch strings.ToLower(strings.TrimSpace(axis)) {
	case "x":
		axisIdx = 0
	case "y":
		axisIdx = 1
	case "z":
		axisIdx = 2
	default:
		return rep, fmt.Errorf("mirror weights: axis must be x, y or z, got %q", axis)
	}
	dir := opts.Dir
	if dir == "" {
		dir = "+to-"
	}
	var srcSign float64
	switch dir {
	case "+to-":
		srcSign = 1
	case "-to+":
		srcSign = -1
	default:
		return rep, fmt.Errorf("mirror weights: dir must be +to- or -to+, got %q", dir)
	}
	tol := opts.Tolerance
	if tol == 0 {
		tol = scenelod.DefaultMirrorTolerance
	}
	if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
		return rep, fmt.Errorf("mirror weights: tolerance must be finite and > 0, got %g", tol)
	}

	ds, ps, err := scenelod.CollectSkinnedParts(b)
	if err != nil {
		return rep, err
	}

	boneMaps := map[*scenemodel.Skin][]uint16{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	// Each drawable mirrors as one mesh, so a part may copy from another part of it, as when a material splits the body down the middle.
	var groups [][]int
	groupOf := map[*scenemodel.Drawable]int{}
	for i, d := range ds {
		if _, ok := boneMaps[d.Skin]; !ok {
			bm, pairs := scenelod.BuildMirrorBoneMap(d.Skin, opts.Partners)
			boneMaps[d.Skin] = bm
			rep.MirroredBones += pairs
			if !d.Skin.WorldSpace {
				jms[d.Skin] = scenecore2.SkinRestJointMatrices(d.Skin)
			}
		}
		g, ok := groupOf[d]
		if !ok {
			g = len(groups)
			groupOf[d] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], i)
	}

	cell := func(p [3]float64) [3]int64 {
		return [3]int64{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
	}
	for _, group := range groups {
		d := ds[group[0]]
		sk := d.Skin
		bm := boneMaps[sk]
		jm := jms[sk]
		jointCount := len(sk.Joints)
		remap := func(j uint16) uint16 {
			if int(j) < len(bm) {
				return bm[j]
			}
			return j
		}
		parts := make([]*scenemodel.Part, len(group))
		partIdx := make([]int, len(group))
		for gi, i := range group {
			parts[gi] = ps[i]
			for k := range d.Parts {
				if &d.Parts[k] == ps[i] {
					partIdx[gi] = k
				}
			}
		}

		// Rest world positions, sides (1 source, -1 target, 0 centre line) and the influences interpolation samples: the source as it is and the centre line once symmetric.
		wpos := make([][][3]float64, len(parts))
		side := make([][]int8, len(parts))
		resolved := make([][][]scenecore3.JointWeight, len(parts))
		rewrite := make([][]bool, len(parts))
		grid := map[[3]int64][]scenelod.MirrorVertRef{}
		for gi, p := range parts {
			n := len(p.Mesh.Positions)
			wpos[gi] = make([][3]float64, n)
			side[gi] = make([]int8, n)
			resolved[gi] = make([][]scenecore3.JointWeight, n)
			rewrite[gi] = make([]bool, n)
			for v, pos := range p.Mesh.Positions {
				wp := pos
				if !sk.WorldSpace {
					wp = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
				}
				wpos[gi][v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				infl := scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
				c := wpos[gi][v][axisIdx] * srcSign
				switch {
				case c > tol:
					side[gi][v] = 1
					k := cell(wpos[gi][v])
					grid[k] = append(grid[k], scenelod.MirrorVertRef{Part: gi, Vert: v})
				case c < -tol:
					side[gi][v] = -1
				default:
					if !scenelod.MirrorSymmetric(infl, remap) {
						sym := make([]scenecore3.JointWeight, 0, len(infl)*2)
						for _, e := range infl {
							sym = append(sym, scenecore3.JointWeight{Joint: e.Joint, Weight: 0.5 * e.Weight}, scenecore3.JointWeight{Joint: remap(e.Joint), Weight: 0.5 * e.Weight})
						}
						infl = scenecore6.MergeJointWeights(sym)
						rewrite[gi][v] = true
						rep.MirrorCentre++
					}
				}
				resolved[gi][v] = infl
			}
		}

		// Triangles whose corners all lie on the source side or the centre line carry the source surface; one reaching onto the target side would blend its weights in.
		var triRefs [][3]scenelod.MirrorVertRef
		var triCoords [][3][3]float64
		for gi, p := range parts {
			nVerts := len(p.Mesh.Positions)
			addTri := func(i0, i1, i2 int) {
				if i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				s := side[gi]
				if s[i0] < 0 || s[i1] < 0 || s[i2] < 0 || (s[i0] == 0 && s[i1] == 0 && s[i2] == 0) {
					return
				}
				triRefs = append(triRefs, [3]scenelod.MirrorVertRef{{Part: gi, Vert: i0}, {Part: gi, Vert: i1}, {Part: gi, Vert: i2}})
				triCoords = append(triCoords, [3][3]float64{wpos[gi][i0], wpos[gi][i1], wpos[gi][i2]})
			}
			if idx := p.Mesh.Indices; len(idx) >= 3 {
				for t := 0; t+2 < len(idx); t += 3 {
					addTri(int(idx[t]), int(idx[t+1]), int(idx[t+2]))
				}
			} else {
				for t := 0; t+2 < nVerts; t += 3 {
					addTri(t, t+1, t+2)
				}
			}
		}
		bvh := scenecore8.NewSurfaceBVH(triCoords)

		out := make([][][]scenecore3.JointWeight, len(parts))
		for gi := range parts {
			out[gi] = make([][]scenecore3.JointWeight, len(wpos[gi]))
		}
		for gi := range parts {
			for v := range wpos[gi] {
				if side[gi][v] != -1 {
					continue
				}
				q := wpos[gi][v]
				q[axisIdx] = -q[axisIdx]
				var src []scenecore3.JointWeight
				if ref, ok := scenelod.MirrorExactVertex(grid, wpos, q, tol, cell); ok {
					rep.MirrorExact++
					src = resolved[ref.Part][ref.Vert]
				} else {
					dist := -1.0
					if ti, dd := bvh.Closest(q, nil); ti >= 0 {
						tr, tc := triRefs[ti], triCoords[ti]
						_, u, vv := scenecore4.ClosestPointOnTri(q, tc[0], tc[1], tc[2])
						bw := [3]float64{1 - u - vv, u, vv}
						for ci := range 3 {
							if bw[ci] <= 1e-9 {
								continue
							}
							for _, e := range resolved[tr[ci].Part][tr[ci].Vert] {
								src = append(src, scenecore3.JointWeight{Joint: e.Joint, Weight: e.Weight * bw[ci]})
							}
						}
						dist = dd
					} else if ref, dd, ok := scenelod.MirrorNearestVertex(side, wpos, q); ok {
						// A mesh with no triangles on the source side, such as a point cloud.
						src = resolved[ref.Part][ref.Vert]
						dist = dd
					}
					if dist >= 0 {
						rep.MirrorNearest++
					} else {
						rep.MirrorMissing++
					}
					if len(rep.NoMirror) < scenelod.MirrorNoMirrorCap {
						rep.NoMirror = append(rep.NoMirror, scenelod.MirrorVertex{Node: d.Node.Name, Part: partIdx[gi], Vertex: v, Position: wpos[gi][v], Distance: dist})
					}
					if dist < 0 {
						continue
					}
				}
				entries := make([]scenecore3.JointWeight, len(src))
				for k, e := range src {
					entries[k] = scenecore3.JointWeight{Joint: remap(e.Joint), Weight: e.Weight}
				}
				out[gi][v] = entries
				rewrite[gi][v] = true
			}
		}

		for gi, p := range parts {
			for v := range wpos[gi] {
				rep.Vertices++
				if !rewrite[gi][v] {
					rep.MaxInfluences = max(rep.MaxInfluences, len(resolved[gi][v]))
					continue
				}
				entries := resolved[gi][v]
				fb := scenelod.FallbackJointFor(p.Skin.Joints[v], jointCount)
				if side[gi][v] == -1 {
					entries = out[gi][v]
					fb = remap(fb)
				}
				j4, w4, n := scenecore7.PackInfluences(entries, 4, fb)
				p.Skin.Joints[v] = j4
				p.Skin.Weights[v] = w4
				rep.Mirrored++
				rep.MaxInfluences = max(rep.MaxInfluences, n)
			}
		}
	}
	return rep, nil
}
