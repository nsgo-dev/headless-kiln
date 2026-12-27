package authormeshobservatory

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MergeKeepingParts places inputs as MergeBuiltMeshes does and joins them without baking anything: each input keeps its nodes, part and material names and skins under a node named after it, which carries the layout's move. opts.DedupMaterials shares identical materials between the inputs and opts.MergeByMaterial also joins the compatible rigid parts that share one; DedupVerts and RecomputeNormals do not apply. The inputs are left as they are.
func MergeKeepingParts(inputs []scenescatter.MergePartInput, opts MeshMergeOptions) (*scenemodel.Built, MeshMergeReport, error) {
	if err := mmergeNormalizeOptions(&opts); err != nil {
		return nil, MeshMergeReport{}, err
	}
	groups := make([]mmergeInputGroup, len(inputs))
	for i, in := range inputs {
		if box, ok := scenemesh.RestWorldBounds(in.Built); ok {
			groups[i].bMin, groups[i].bMax, groups[i].hasVert = box.Min, box.Max, true
		}
	}
	offsets := mmergeOffsets(groups, opts)
	all := math3d.AABBEmpty()
	for i := range groups {
		if g := &groups[i]; g.hasVert {
			off := mmergeVec3(offsets[i])
			all = all.Union(math3d.AABB{Min: g.bMin.Add(off), Max: g.bMax.Add(off)})
		}
	}
	if !all.Empty() {
		mmergeShiftOffsets(offsets, all.Min, all.Max, opts)
	}
	moves := make([]math3d.Vec3, len(offsets))
	for i := range offsets {
		moves[i] = mmergeVec3(offsets[i])
	}
	merged, parts, err := scenemesh.MergeParts(inputs, scenescatter.PartsMergeOptions{
		DedupMaterials:   opts.DedupMaterials,
		JoinSameMaterial: opts.MergeByMaterial,
		Offsets:          moves,
	})
	if err != nil {
		return nil, MeshMergeReport{}, err
	}
	rep := MeshMergeReport{
		Inputs:           parts.Inputs,
		Layout:           opts.Layout,
		PrimitivesBefore: parts.PartsBefore,
		PrimitivesAfter:  parts.PartsAfter,
		MaterialsBefore:  parts.MaterialsBefore,
		MaterialsAfter:   parts.MaterialsAfter,
		VerticesTotal:    parts.TotalVertices,
		TrianglesTotal:   parts.TotalTriangles,
		Placements:       mmergePlacements(groups, offsets),
	}
	if box, ok := scenemesh.RestWorldBounds(merged); ok {
		rep.Bounds = mmergeMakeBounds(box.Min, box.Max)
	}
	return merged, rep, nil
}

// mmergeShiftOffsets adds opts.Ground's and opts.Center's move of the whole, whose bounds are lo and hi, to every input's offset and returns it.
func mmergeShiftOffsets(offsets [][3]float64, lo, hi math3d.Vec3, opts MeshMergeOptions) [3]float64 {
	var by [3]float64
	if opts.Ground {
		by[1] = -float64(lo.Y)
	}
	if opts.Center {
		by[0] = -(float64(lo.X) + float64(hi.X)) * 0.5
		by[2] = -(float64(lo.Z) + float64(hi.Z)) * 0.5
	}
	for i := range offsets {
		for k := range by {
			offsets[i][k] += by[k]
		}
	}
	return by
}

// mmergePlacements reports where each input with vertices went and how large it is.
func mmergePlacements(groups []mmergeInputGroup, offsets [][3]float64) []MeshMergePlacement {
	out := make([]MeshMergePlacement, len(groups))
	for i := range groups {
		if !groups[i].hasVert {
			continue
		}
		size := groups[i].size()
		for k := range 3 {
			out[i].Offset[k], out[i].Size[k] = mmergeRound6(offsets[i][k]), mmergeRound6(size[k])
		}
	}
	return out
}
