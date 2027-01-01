package scenemeshmodifiers

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// solidifyMesh adds shell thickness along smoothed vertex normals with a reversed inner shell and stitched rim quads (2 triangles per boundary edge).
func SolidifyMesh(m render3d.Mesh, thickness, offset float64, ex scenemesh.VertexExtras, skin *scenemodel.PartSkin) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	nV := len(m.Positions)
	if nV < 3 || thickness <= 0 {
		return scenecore2.CloneMesh(m), ex.Colors, skin
	}
	offset = min(max(offset, -1), 1)
	outerShift := float32(thickness * (offset + 1) * 0.5)
	innerShift := float32(thickness * (offset - 1) * 0.5)

	srcIdx := scenemesh.ModifierTriIndices(m)
	triCount := len(srcIdx) / 3
	if triCount == 0 {
		return scenecore2.CloneMesh(m), ex.Colors, skin
	}

	weldNorms, vertToWeld := scenemesh.SmoothedPositionNormals(m)
	hasN := len(m.Normals) == nV
	hasUV := len(m.UVs) == nV
	hasUV2 := len(m.UV2s) == nV
	hasC := len(m.Colors) == nV
	hasVC := len(ex.Colors) == nV

	// Count undirected geometric edges to identify boundary half-edges.
	edgeCnt := make(map[scenecore3.TopoEdge]int, triCount*3)
	type boundaryHalfEdge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	var allEdges []boundaryHalfEdge
	for ti := range triCount {
		i0, i1, i2 := int(srcIdx[ti*3]), int(srcIdx[ti*3+1]), int(srcIdx[ti*3+2])
		if i0 >= nV || i1 >= nV || i2 >= nV {
			continue
		}
		w0, w1, w2 := vertToWeld[i0], vertToWeld[i1], vertToWeld[i2]
		if w0 == w1 || w1 == w2 || w2 == w0 {
			continue
		}
		edgeCnt[scenecore5.MakeTopoEdge(w0, w1)]++
		edgeCnt[scenecore5.MakeTopoEdge(w1, w2)]++
		edgeCnt[scenecore5.MakeTopoEdge(w2, w0)]++
		allEdges = append(allEdges, boundaryHalfEdge{i0, i1}, boundaryHalfEdge{i1, i2}, boundaryHalfEdge{i2, i0})
	}
	var boundaryEdges []boundaryHalfEdge
	for _, he := range allEdges {
		if edgeCnt[scenecore5.MakeTopoEdge(vertToWeld[he.A], vertToWeld[he.B])] == 1 {
			boundaryEdges = append(boundaryEdges, he)
		}
	}

	rimVerts := len(boundaryEdges) * 4
	totalVerts := nV*2 + rimVerts
	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, totalVerts),
		Normals:   make([]math3d.Vec3, 0, totalVerts),
		Indices:   make([]uint32, 0, triCount*6+len(boundaryEdges)*6),
	}
	if hasUV {
		out.UVs = make([]math3d.Vec2, 0, totalVerts)
	}
	if hasUV2 {
		out.UV2s = make([]math3d.Vec2, 0, totalVerts)
	}
	if hasC {
		out.Colors = make([]core.Color, 0, totalVerts)
	}
	var outVC []math3d.Vec4
	if hasVC {
		outVC = make([]math3d.Vec4, 0, totalVerts)
	}
	srcVerts := make([]int, 0, totalVerts)

	appendVert := func(src int, pos, norm math3d.Vec3) uint32 {
		out.Positions = append(out.Positions, pos)
		out.Normals = append(out.Normals, norm)
		if hasUV {
			out.UVs = append(out.UVs, m.UVs[src])
		}
		if hasUV2 {
			out.UV2s = append(out.UV2s, m.UV2s[src])
		}
		if hasC {
			out.Colors = append(out.Colors, m.Colors[src])
		}
		if hasVC {
			outVC = append(outVC, ex.Colors[src])
		}
		srcVerts = append(srcVerts, src)
		return uint32(len(out.Positions) - 1)
	}

	// Outer shell vertices [0 .. nV-1].
	for i := range nV {
		wn := weldNorms[vertToWeld[i]]
		n := wn
		if hasN {
			n = m.Normals[i]
		}
		appendVert(i, m.Positions[i].Add(wn.Scale(outerShift)), n)
	}
	// Inner shell vertices [nV .. 2*nV-1] with inverted normals.
	for i := range nV {
		wn := weldNorms[vertToWeld[i]]
		n := wn.Scale(-1)
		if hasN {
			n = m.Normals[i].Scale(-1)
		}
		appendVert(i, m.Positions[i].Add(wn.Scale(innerShift)), n)
	}

	// Outer shell triangles (original winding) and inner shell triangles (reversed winding).
	var faces []uint32
	shell := func(from, to int) {
		var picked []int
		for ti := from; ti < to; ti++ {
			i0, i1, i2 := srcIdx[ti*3], srcIdx[ti*3+1], srcIdx[ti*3+2]
			if int(i0) >= nV || int(i1) >= nV || int(i2) >= nV {
				continue
			}
			picked = append(picked, ti)
			out.Indices = append(out.Indices, i0, i1, i2)
		}
		for _, ti := range picked {
			i0, i1, i2 := srcIdx[ti*3], srcIdx[ti*3+1], srcIdx[ti*3+2]
			out.Indices = append(out.Indices, i0+uint32(nV), i2+uint32(nV), i1+uint32(nV))
		}
		if len(m.Faces) > 0 && len(picked) > 0 {
			faces = append(faces, uint32(len(picked)+2), uint32(len(picked)+2))
		}
	}
	if len(m.Faces) > 0 {
		f := meshfaces.Read(&m)
		for i := range f.Len() {
			shell(f.Tris(i))
		}
	} else {
		for ti := range triCount {
			shell(ti, ti+1)
		}
	}

	// Stitch rim quads along boundary half-edges (a -> b) with flat outward rim normals.
	for _, he := range boundaryEdges {
		pa := out.Positions[he.A]
		pb := out.Positions[he.B]
		paIn := out.Positions[he.A+nV]
		pbIn := out.Positions[he.B+nV]
		rn := paIn.Sub(pa).Cross(pbIn.Sub(pa))
		if rn.LenSq() > 1e-12 {
			rn = rn.Norm()
		} else {
			rn = weldNorms[vertToWeld[he.A]]
		}
		va := appendVert(he.A, pa, rn)
		vb := appendVert(he.B, pb, rn)
		vaIn := appendVert(he.A, paIn, rn)
		vbIn := appendVert(he.B, pbIn, rn)
		out.Indices = append(out.Indices, va, vaIn, vbIn, va, vbIn, vb)
		if len(m.Faces) > 0 {
			faces = append(faces, 4)
		}
	}
	out.Faces = faces

	var outSkin *scenemodel.PartSkin
	if skin != nil && len(skin.Joints) == nV && len(skin.Weights) == nV {
		outSkin = scenemesh.ExpandSkin(skin, srcVerts)
	}
	return out, outVC, outSkin
}
