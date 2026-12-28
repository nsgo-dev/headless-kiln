package blendgen

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// patchEnd is the profile of edge at a corner patch's vertex.
type patchEnd struct {
	edge [2]int32
	prof []int32
}

// markPatches carries seams (seam) or sharp marks across the corner patches, as Blender's Mark Seam and Mark Sharp do: where two or more of a patched vertex's edges have the mark, bevelled or not, every edge of the other edges' profiles there takes it. Blender leaves out those between a marked edge and the next where that one is not bevelled and in the group that ends at the vertex's bevelled edge of the lowest index, itself marked, when lowest says turned: so for every one of 3600 profiles of random corners in 1 to 3 segments. A seam or sharp mark is in both the field and its attribute.
func (b *beveller) markPatches(res *blend.Mesh, seam bool) {
	src, dst, names := b.m.SharpEdges, &res.SharpEdges, []string{"sharp_edge"}
	if seam {
		src, dst, names = b.m.Seams, &res.Seams, []string{"uv_seam", ".uv_seam"}
	}
	if src == nil {
		return
	}
	edgeIndex := make(map[[2]int32]int, len(b.edges))
	for i, e := range b.edges {
		edgeIndex[edgeKey(e[0], e[1])] = i
	}
	outIndex := make(map[[2]int32]int, len(res.Edges))
	for i, e := range res.Edges {
		outIndex[edgeKey(e[0], e[1])] = i
	}
	marked := func(k [2]int32) bool { i, ok := edgeIndex[k]; return ok && i < len(src) && src[i] }
	count := map[int32]int{}
	for _, e := range b.edges {
		if marked(edgeKey(e[0], e[1])) {
			count[e[0]]++
			count[e[1]]++
		}
	}
	for v, ends := range b.patchEnds {
		if count[v] < 2 {
			continue
		}
		for _, e := range ends {
			if marked(e.edge) || b.leftOut(v, e.edge, marked) {
				continue
			}
			for i := range len(e.prof) - 1 {
				o := outIndex[edgeKey(e.prof[i], e.prof[i+1])]
				if *dst == nil {
					*dst = make([]bool, len(res.Edges))
				}
				(*dst)[o] = true
				for j := range res.Attributes {
					if a := &res.Attributes[j]; a.Domain == "edge" && a.Values != nil && (a.Name == names[0] || len(names) > 1 && a.Name == names[1]) {
						a.Values[o] = 1
					}
				}
			}
		}
	}
}

// leftOut says whether Blender leaves the profile of the bevelled edge at vertex v without the mark that two or more of the vertex's edges have (markPatches).
func (b *beveller) leftOut(v int32, edge [2]int32, marked func([2]int32) bool) bool {
	bv := b.about[v]
	if bv == nil || bv.lone() {
		return false
	}
	first, turned := b.lowest(v, bv)
	if !turned || !marked(edgeKey(v, bv.groups[first].ea)) {
		return false
	}
	// The next marked edge after this one must lie inside the group before the lowest edge.
	i := slices.IndexFunc(bv.groups, func(g *bevelGroup) bool { return edgeKey(v, g.ea) == edge })
	for range bv.groups {
		g := bv.groups[i]
		for _, f := range g.faces {
			if marked(edgeKey(v, f.out)) {
				return f.out != g.eb && g == bv.before(first)
			}
		}
		i = (i + 1) % len(bv.groups)
	}
	return false
}

// hardenNormals gives res the custom normals of Blender's Harden Normals, and marks sharp the edges between the new faces and smooth original ones, as Blender does. The original faces shade as they would on their own, by their flat shading and sharp edges, as if the new faces were not there. A corner of a new face takes the normal b.harden names for it: of the face its bevel runs along, the mean of two faces either side of a point inside a profile, or at the middle of a corner patch the patch's faces' normals weighted by the angles they make there.
func (b *beveller) hardenNormals(res *blend.Mesh) error {
	// Where two bevels end on one profile and a face there is smooth, Blender shades the profile by a rule not reproduced here.
	for _, k := range sortedKeys(b.ends) {
		vs := b.ends[k]
		if len(vs) < 2 {
			continue
		}
		for c, v := range b.m.CornerVerts {
			if v == vs[0] && (b.m.SharpFaces == nil || !b.m.SharpFaces[b.face[c]]) {
				return fmt.Errorf("bevel: Harden Normals where two bevels meet at vertex %d among smooth faces is not evaluated", v)
			}
		}
	}
	fn := faceNormals(res)
	// The edges between a smooth original face and a new one are sharp.
	faces := edgeFaceList(res)
	for e, k := range res.Edges {
		fs := faces[edgeKey(k[0], k[1])]
		if len(fs) != 2 || (b.kinds[fs[0]] == BevelOriginal) == (b.kinds[fs[1]] == BevelOriginal) {
			continue
		}
		f := fs[0]
		if b.kinds[f] != BevelOriginal {
			f = fs[1]
		}
		if res.SharpFaces != nil && res.SharpFaces[f] {
			continue
		}
		if res.SharpEdges == nil {
			res.SharpEdges = make([]bool, len(res.Edges))
		}
		res.SharpEdges[e] = true
		for i := range res.Attributes {
			if a := &res.Attributes[i]; a.Domain == "edge" && a.Name == "sharp_edge" && a.Values != nil {
				a.Values[e] = 1
			}
		}
	}
	sub := &blend.Mesh{Positions: res.Positions, Edges: res.Edges, SharpEdges: res.SharpEdges}
	var subCorners []int32
	for f, k := range b.kinds {
		if k != BevelOriginal {
			continue
		}
		lo, hi := res.Face(f)
		sub.FaceOffsets = append(sub.FaceOffsets, int32(len(sub.CornerVerts)))
		sub.CornerVerts = append(sub.CornerVerts, res.CornerVerts[lo:hi]...)
		for c := lo; c < hi; c++ {
			subCorners = append(subCorners, int32(c))
		}
		if res.SharpFaces != nil {
			sub.SharpFaces = append(sub.SharpFaces, res.SharpFaces[f])
		}
	}
	sub.FaceOffsets = append(sub.FaceOffsets, int32(len(sub.CornerVerts)))
	normals := make([][3]float32, len(res.CornerVerts))
	for i, n := range sub.CornerNormals(502) {
		normals[subCorners[i]] = n
	}
	// The middle of a corner patch weighs each of its faces by the angle it makes there.
	middle := map[int32]vec3{}
	for c, h := range b.harden {
		if h[0] == -1 {
			middle[res.CornerVerts[c]] = vec3{}
		}
	}
	for f, k := range b.kinds {
		if k != BevelVertexFace {
			continue
		}
		lo, hi := res.Face(f)
		for c := lo; c < hi; c++ {
			v := res.CornerVerts[c]
			sum, ok := middle[v]
			if !ok {
				continue
			}
			p, n := lo+(c-lo+hi-lo-1)%(hi-lo), lo+(c-lo+1)%(hi-lo)
			o := f64(res.Positions[v])
			a, d := norm3(sub3(f64(res.Positions[res.CornerVerts[p]]), o)), norm3(sub3(f64(res.Positions[res.CornerVerts[n]]), o))
			middle[v] = add3(sum, scale3(fn[f], math.Acos(max(-1, min(1, dot3(a, d))))))
		}
	}
	for c, h := range b.harden {
		var n vec3
		switch {
		case h[0] == -2:
			continue
		case h[0] == -1:
			n = middle[res.CornerVerts[c]]
		case h[1] < 0:
			n = fn[h[0]]
		default:
			n = add3(fn[h[0]], fn[h[1]])
		}
		normals[c] = f32(norm3(n))
	}
	res.CustomNormals, res.CustomNormalData = normals, nil
	return nil
}
