package authornormal

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorpartjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultMaskExtractThreshold is Blender's Mask Extract threshold: a face is kept when every one of its vertices is masked at least this much.
	DefaultMaskExtractThreshold = 0.5
	// DefaultMaskExtractSmooth is Blender's Mask Extract smooth iteration count for the extracted border.
	DefaultMaskExtractSmooth = 4
	// DefaultMaskExtractThickness is Blender's Mask Extract shell thickness in metres.
	DefaultMaskExtractThickness = 0.03
	// DefaultMaskExtractOffset places the shell on top of the source surface, so an extracted piece of armour or clothing sits over the body it was masked on.
	DefaultMaskExtractOffset = 1.0

	mextSmoothFactor = 0.5
)

// MaskExtractOptions configures MaskExtractBuilt (Blender Sculpt Mode Mask Extract).
type MaskExtractOptions struct {
	// Weights holds each part's per-vertex mask in [0, 1]; a visible part missing from it counts as unmasked.
	Weights map[*scenemodel.Part][]float64
	// Threshold is the mask value in [0, 1] every vertex of a face must reach for the face to be extracted.
	Threshold float64
	// Invert extracts the unmasked region instead (1 - w).
	Invert bool
	// Smooth is the number of relaxation passes along the extracted border, which removes the staircase the mesh edges leave; 0 keeps the border as cut.
	Smooth int
	// Thickness is the shell thickness in metres; 0 keeps the extracted region as an open surface.
	Thickness float64
	// Offset places the shell as Solidify's offset does: +1 over the source surface, -1 under it, 0 centred.
	Offset float64
}

// MaskExtractReport summarizes a MaskExtractBuilt run.
type MaskExtractReport struct {
	Parts              int                           `json:"parts"`
	TrianglesBefore    int                           `json:"trianglesBefore"`
	TrianglesExtracted int                           `json:"trianglesExtracted"`
	TrianglesAfter     int                           `json:"trianglesAfter"`
	VerticesAfter      int                           `json:"verticesAfter"`
	BorderEdges        int                           `json:"borderEdges"`
	RimQuads           int                           `json:"rimQuads"`
	Threshold          float64                       `json:"threshold"`
	Smooth             int                           `json:"smooth"`
	Thickness          float64                       `json:"thickness"`
	Offset             float64                       `json:"offset"`
	Bounds             authorsolidify.SolidifyBounds `json:"bounds"`
}

func (o *MaskExtractOptions) Validate() error {
	switch {
	case math.IsNaN(o.Threshold) || o.Threshold < 0 || o.Threshold > 1:
		return fmt.Errorf("maskextract: threshold must be in [0, 1], got %v", o.Threshold)
	case o.Smooth < 0 || o.Smooth > 100:
		return fmt.Errorf("maskextract: smooth must be in [0, 100], got %d", o.Smooth)
	case math.IsNaN(o.Thickness) || math.IsInf(o.Thickness, 0) || o.Thickness < 0:
		return fmt.Errorf("maskextract: thickness must be >= 0, got %v", o.Thickness)
	case math.IsNaN(o.Offset) || o.Offset < -1 || o.Offset > 1:
		return fmt.Errorf("maskextract: offset must be in [-1, 1], got %v", o.Offset)
	}
	return nil
}

// MaskExtractBuilt replaces every visible part of b with the faces whose vertices are all masked at least opts.Threshold, relaxes the cut border and, when opts.Thickness > 0, solidifies the piece into a closed shell, as Blender's Mask Extract makes a new object from a sculpt mask. Materials, UVs, vertex colours and skin weights carry over, so an extracted piece stays rigged to the source's skeleton. Parts left without faces are removed; it fails when nothing is masked.
func MaskExtractBuilt(b *scenemodel.Built, opts MaskExtractOptions) (MaskExtractReport, error) {
	rep := MaskExtractReport{Threshold: opts.Threshold, Smooth: opts.Smooth, Thickness: opts.Thickness, Offset: opts.Offset}
	if b == nil {
		return rep, errors.New("maskextract: nil built scene")
	}
	if err := opts.Validate(); err != nil {
		return rep, err
	}
	hasBounds := false
	var bMin, bMax [3]float64
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		var pis []int
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) > 0 {
				pis = append(pis, pi)
			}
		}
		for _, group := range authorpartjoin.Groups(d, pis) {
			// The parts of an object are its materials, and where they meet the surface goes on, so the extract has no border there.
			j := authorpartjoin.Join(d, group)
			sm := &j.Mesh
			rep.TrianglesBefore += len(sm.Tris)
			w := make([]float64, 0, len(sm.Positions))
			for _, pi := range group {
				p := &d.Parts[pi]
				of := make([]float64, len(p.Mesh.Positions))
				copy(of, opts.Weights[p])
				w = append(w, of...)
			}
			mextSelect(sm, w, opts.Threshold, opts.Invert)
			rep.TrianglesExtracted += len(sm.Tris)
			for _, pi := range group {
				if len(d.MorphTargets(pi)) > 0 {
					// The extracted piece has its own vertex set, so the source's shape keys no longer apply to it.
					_ = d.SetMorphTargets(pi, nil)
				}
			}
			if len(sm.Tris) == 0 {
				j.Write(d)
				continue
			}
			mextSmoothBorder(sm, opts.Smooth)
			if opts.Thickness > 0 {
				sr := authorsolidify.SolidApplySeamMesh(sm, authorsolidify.SolidifyOptions{Thickness: opts.Thickness, Offset: opts.Offset, Even: true, Rim: true})
				rep.BorderEdges += sr.BoundaryEdges
				rep.RimQuads += sr.RimQuads
			} else {
				rep.BorderEdges += len(authorsolidify.SolidFindBoundaryEdges(sm.Tris, authormeshchair.BuildPositionIDs(sm.Positions)))
			}
			j.Write(d)
			for _, pi := range group {
				if len(d.Parts[pi].Mesh.Positions) > 0 {
					rep.Parts++
				}
			}
			rep.TrianglesAfter += len(sm.Tris)
			rep.VerticesAfter += len(sm.Positions)
			pb := authorsolidify.SolidMeasureBounds(sm.Positions, wm)
			if !hasBounds {
				bMin, bMax, hasBounds = pb.Min, pb.Max, true
			} else {
				bMin, bMax = authorsolidify.SolidUnionBounds(bMin, bMax, pb.Min, pb.Max)
			}
		}
	}
	if rep.TrianglesExtracted == 0 {
		return rep, fmt.Errorf("maskextract: no face has every vertex masked at least %v", opts.Threshold)
	}
	mcleanDropEmptyPrimitives(b)
	rep.Bounds = authorsolidify.SolidifyBounds{Min: bMin, Max: bMax, Size: [3]float64{bMax[0] - bMin[0], bMax[1] - bMin[1], bMax[2] - bMin[2]}}
	return rep, nil
}

// mextSelect keeps the faces whose corners all reach threshold, as Blender's Mask Extract deletes every face touching a vertex below it, drops the fans that make a vertex a bow-tie and compacts the vertices the kept faces use.
func mextSelect(sm *authormeshchair.SeamMesh, w []float64, threshold float64, invert bool) {
	masked := func(v uint32) bool {
		x := 0.0
		if int(v) < len(w) {
			x = min(max(w[v], 0), 1)
		}
		if invert {
			x = 1 - x
		}
		return x >= threshold
	}
	of := meshfaces.Of(sm.Faces, len(sm.Tris))
	below := map[int32]bool{}
	for ti, t := range sm.Tris {
		if of != nil && (!masked(t[0]) || !masked(t[1]) || !masked(t[2])) {
			below[of[ti]] = true
		}
	}
	var kept [][3]uint32
	var picked []int
	for ti, t := range sm.Tris {
		if masked(t[0]) && masked(t[1]) && masked(t[2]) && (of == nil || !below[of[ti]]) {
			kept = append(kept, t)
			picked = append(picked, ti)
		}
	}
	kept, picked = mextDropBowties(kept, picked, authormeshchair.BuildPositionIDs(sm.Positions))
	sm.Tris, sm.Faces = kept, meshfaces.Pick(sm.Faces, len(sm.Tris), picked)
	newIdx := make([]int32, len(sm.Positions))
	for i := range newIdx {
		newIdx[i] = -1
	}
	var order []uint32
	for ti, t := range sm.Tris {
		for k, v := range t {
			if newIdx[v] < 0 {
				newIdx[v] = int32(len(order))
				order = append(order, v)
			}
			sm.Tris[ti][k] = uint32(newIdx[v])
		}
	}
	sm.RemapVertices(order)
}

// mextSmoothBorder relaxes each border position toward the midpoint of its two border neighbours, moving every vertex split at that position together so UV seams and hard edges stay closed.
func mextSmoothBorder(sm *authormeshchair.SeamMesh, passes int) {
	if passes <= 0 {
		return
	}
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	edges := authorsolidify.SolidFindBoundaryEdges(sm.Tris, posID)
	if len(edges) == 0 {
		return
	}
	numPos := 0
	for _, id := range posID {
		numPos = max(numPos, int(id)+1)
	}
	pos := make([][3]float64, numPos)
	for v, id := range posID {
		p := sm.Positions[v]
		pos[id] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	nbrs := make([][]uint32, numPos)
	for _, e := range edges {
		a, c := posID[e.A], posID[e.B]
		nbrs[a] = append(nbrs[a], c)
		nbrs[c] = append(nbrs[c], a)
	}
	next := make([][3]float64, numPos)
	for range passes {
		copy(next, pos)
		for id, ns := range nbrs {
			if len(ns) == 0 {
				continue
			}
			// A position where more than one border loop meets (a bow-tie corner) has no single tangent, so it stays put.
			if len(ns) != 2 {
				continue
			}
			for k := range 3 {
				mid := 0.5 * (pos[ns[0]][k] + pos[ns[1]][k])
				next[id][k] = pos[id][k] + mextSmoothFactor*(mid-pos[id][k])
			}
		}
		pos, next = next, pos
	}
	for v, id := range posID {
		if len(nbrs[id]) == 2 {
			sm.Positions[v] = math3d.Vec3{X: float32(pos[id][0]), Y: float32(pos[id][1]), Z: float32(pos[id][2])}
		}
	}
}

// mextDropBowties keeps, at every position where separate fans of faces touch only at a corner, the largest fan, until no such position is left, and the entries of picked beside them. A mask that meets itself diagonally leaves these corners, and solidifying one stitches two rims to the same edge, which no longer bounds a closed shell.
func mextDropBowties(tris [][3]uint32, picked []int, posID []uint32) ([][3]uint32, []int) {
	for {
		incident := map[uint32][]int{}
		for ti, t := range tris {
			for _, v := range t {
				incident[posID[v]] = append(incident[posID[v]], ti)
			}
		}
		drop := map[int]bool{}
		for id, faces := range incident {
			if len(faces) < 2 {
				continue
			}
			// Union the faces around id that share an edge through it.
			parent := make([]int, len(faces))
			for i := range parent {
				parent[i] = i
			}
			var find func(int) int
			find = func(i int) int {
				for parent[i] != i {
					parent[i] = parent[parent[i]]
					i = parent[i]
				}
				return i
			}
			byOther := map[uint32]int{}
			for i, ti := range faces {
				for _, v := range tris[ti] {
					o := posID[v]
					if o == id {
						continue
					}
					if j, ok := byOther[o]; ok {
						parent[find(i)] = find(j)
					} else {
						byOther[o] = i
					}
				}
			}
			size := map[int]int{}
			first := map[int]int{}
			for i := range faces {
				r := find(i)
				if _, ok := first[r]; !ok {
					first[r] = faces[i]
				}
				size[r]++
			}
			if len(size) < 2 {
				continue
			}
			best := -1
			for r := range size {
				if best < 0 || size[r] > size[best] || (size[r] == size[best] && first[r] < first[best]) {
					best = r
				}
			}
			for i, ti := range faces {
				if find(i) != best {
					drop[ti] = true
				}
			}
		}
		if len(drop) == 0 {
			return tris, picked
		}
		kept, places := tris[:0], picked[:0]
		for ti, t := range tris {
			if !drop[ti] {
				kept = append(kept, t)
				places = append(places, picked[ti])
			}
		}
		tris, picked = kept, places
	}
}
