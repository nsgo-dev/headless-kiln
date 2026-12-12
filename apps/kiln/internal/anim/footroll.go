package anim

import (
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// footPivots sets l's sole from the rest skin of its foot: the vertices weighted mostly to the foot joint or the joints below it, skinned at the rig's rest pose. The sole is the lower convex hull of their side view, the points a foot pitched toe up or down can stand on. A rig whose skin gives the foot no vertices takes a foot reaching 0.06 leg lengths behind the ankle and 0.22 ahead of it, on the ground below the ankle.
func footPivots(doc *gltf.Document, rp *rigPose, l *gaitLeg, S float64) {
	var pts []math3d.Vec3
	for si := range doc.Skins {
		skin := &doc.Skins[si]
		mats := make([]math3d.Mat4, len(skin.Joints))
		inFoot := make([]bool, len(skin.Joints))
		ok := len(skin.InverseBindMatrices) == len(skin.Joints)
		for k, n := range skin.Joints {
			if !ok || n < 0 || n >= len(doc.Nodes) {
				ok = false
				break
			}
			j, has := rp.rig.BoneIndex(doc.Nodes[n].Name)
			if !has {
				ok = false
				break
			}
			mats[k] = rp.restG[j].ToMat4().Mul(skin.InverseBindMatrices[k])
			inFoot[k] = j == l.foot || rp.rig.IsDescendant(l.foot, j)
		}
		if !ok {
			continue
		}
		seen := map[int]bool{}
		for ni := range doc.Nodes {
			node := &doc.Nodes[ni]
			if node.Skin != si || node.Mesh < 0 || node.Mesh >= len(doc.Meshes) || seen[node.Mesh] {
				continue
			}
			seen[node.Mesh] = true
			for pi := range doc.Meshes[node.Mesh].Primitives {
				prim := &doc.Meshes[node.Mesh].Primitives[pi]
				if len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
					continue
				}
				for v, pos := range prim.Positions {
					js, ws := prim.Joints0[v], prim.Weights0[v]
					w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
					var footW float32
					for c := range 4 {
						if int(js[c]) < len(inFoot) && inFoot[js[c]] {
							footW += w[c]
						}
					}
					if footW <= 0.5 {
						continue
					}
					var at math3d.Vec3
					for c := range 4 {
						if w[c] > 0 && int(js[c]) < len(mats) {
							at = at.Add(mats[js[c]].TransformPoint(pos).Scale(w[c]))
						}
					}
					l.leftWidth = max(l.leftWidth, at.X-l.ankle.X)
					l.rightWidth = max(l.rightWidth, l.ankle.X-at.X)
					pts = append(pts, math3d.Vec3{X: l.ankle.X, Y: at.Y, Z: at.Z})
				}
			}
		}
	}
	if l.leftWidth+l.rightWidth < 1e-6 {
		l.leftWidth, l.rightWidth = float32(.055*S), float32(.055*S)
	}
	l.sole = lowerHull(pts)
	if len(l.sole) < 2 || l.sole[0].Z > l.ankle.Z || l.sole[len(l.sole)-1].Z < l.ankle.Z {
		y := min(float32(0), l.ankle.Y)
		l.sole = []math3d.Vec3{{X: l.ankle.X, Y: y, Z: l.ankle.Z - float32(0.06*S)}, {X: l.ankle.X, Y: y, Z: l.ankle.Z + float32(0.22*S)}}
	}
	l.soleY = float32(math.Inf(1))
	inv := rp.restG[l.foot].Inverse()
	l.soleLocal = nil
	for _, p := range l.sole {
		l.soleY = min(l.soleY, p.Y)
		l.soleLocal = append(l.soleLocal, inv.TransformPoint(p))
	}
}

// lowerHull returns the lower convex hull of pts in their side view, from back (least Z) to front, the points of pts lowest along some direction below them.
func lowerHull(pts []math3d.Vec3) []math3d.Vec3 {
	pts = slices.Clone(pts)
	slices.SortFunc(pts, func(a, b math3d.Vec3) int {
		if a.Z != b.Z {
			return cmpF32(a.Z, b.Z)
		}
		return cmpF32(a.Y, b.Y)
	})
	var h []math3d.Vec3
	for _, p := range pts {
		for len(h) >= 2 {
			a, b := h[len(h)-2], h[len(h)-1]
			// Drop b unless it lies strictly below the line from a to p.
			if float64(b.Z-a.Z)*float64(p.Y-a.Y)-float64(b.Y-a.Y)*float64(p.Z-a.Z) > 0 {
				break
			}
			h = h[:len(h)-1]
		}
		if len(h) == 1 && h[0].Z == p.Z {
			continue
		}
		h = append(h, p)
	}
	return h
}

func cmpF32(a, b float32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
