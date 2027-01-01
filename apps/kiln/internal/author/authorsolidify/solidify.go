package authorsolidify

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorpartjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultSolidifyThickness is the default shell thickness in metres for SolidifyMesh and SolidifyBuilt.
	DefaultSolidifyThickness = 0.02

	solidMinArea    = 1e-12
	solidEvenMinCos = 0.25
)

// SolidifyOptions configures SolidifyMesh and SolidifyBuilt (Blender Solidify modifier semantics).
type SolidifyOptions struct {
	// Thickness is the shell wall thickness in metres (must be > 0).
	Thickness float64
	// Offset is the shell placement bias in [-1, 1] (-1 extrudes inward, 0 centers on both sides, +1 extrudes outward).
	Offset float64
	// Even enables Blender's Even Thickness mode, scaling corner displacement by 1 / max(cos(theta), 0.25).
	Even bool
	// Rim stitches open boundary half-edges between the outer and inner shells with UV-mapped rim quads.
	Rim bool
	// OnlyRim emits only the boundary rim strip, omitting the outer and inner shells.
	OnlyRim bool
	// FlipNormals inverts the emitted triangle winding and the normals.
	FlipNormals bool
	// Complex selects Blender's Complex mode, which splits each vertex into the regions the faces around it bound so edges shared by three or more faces keep the wall thickness and stay closed; Even is implied.
	Complex bool
}

// DefaultSolidifyOptions returns SolidifyOptions matching Blender's Solidify modifier defaults.
func DefaultSolidifyOptions() SolidifyOptions {
	return SolidifyOptions{
		Thickness:   DefaultSolidifyThickness,
		Offset:      DefaultSolidifyOffset,
		Even:        true,
		Rim:         true,
		OnlyRim:     false,
		FlipNormals: false,
	}
}

func (o *SolidifyOptions) Normalize() error {
	if math.IsNaN(o.Thickness) || math.IsInf(o.Thickness, 0) || o.Thickness <= 0 {
		return fmt.Errorf("solidify: thickness must be > 0, got %v", o.Thickness)
	}
	if math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) || o.Offset < -1 || o.Offset > 1 {
		return fmt.Errorf("solidify: offset must be in [-1, 1], got %v", o.Offset)
	}
	return nil
}

// SolidifyBounds records an axis-aligned bounding box in metres.
type SolidifyBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// SolidifyReport summarizes before/after geometry and solidify modifier counts.
type SolidifyReport struct {
	Parts           int            `json:"parts,omitempty"`
	VerticesBefore  int            `json:"verticesBefore"`
	VerticesAfter   int            `json:"verticesAfter"`
	TrianglesBefore int            `json:"trianglesBefore"`
	TrianglesAfter  int            `json:"trianglesAfter"`
	BoundaryEdges   int            `json:"boundaryEdges"`
	RimQuads        int            `json:"rimQuads"`
	RimCaps         int            `json:"rimCaps,omitempty"`
	NonManifold     int            `json:"nonManifoldEdges,omitempty"`
	Mode            string         `json:"mode,omitempty"`
	Thickness       float64        `json:"thickness"`
	Offset          float64        `json:"offset"`
	Bounds          SolidifyBounds `json:"bounds"`
}

// SolidifyMesh thickens a single render3d.Mesh into a watertight 3D shell.
func SolidifyMesh(m render3d.Mesh, opts SolidifyOptions) (render3d.Mesh, SolidifyReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, SolidifyReport{}, err
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	rep := SolidApplySeamMesh(&sm, opts)
	rep.Parts = 1
	rep.Bounds = SolidMeasureBounds(sm.Positions, math3d.Mat4Identity())
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// SolidifyBuilt thickens every visible drawable part of b in place, preserving materials, UVs, vertex colors and skinning.
func SolidifyBuilt(b *scenemodel.Built, opts SolidifyOptions) (SolidifyReport, error) {
	if b == nil {
		return SolidifyReport{}, errors.New("solidify: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return SolidifyReport{}, err
	}

	total := SolidifyReport{
		Thickness: opts.Thickness,
		Offset:    opts.Offset,
	}
	if opts.Complex {
		total.Mode = solidModeComplex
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
			// The parts of an object are its materials, and where they meet the surface goes on, so there is no rim there.
			j := authorpartjoin.Join(d, group)
			sm := &j.Mesh
			rep := SolidApplySeamMesh(sm, opts)
			j.Write(d)

			total.Parts += len(group)
			total.VerticesBefore += rep.VerticesBefore
			total.VerticesAfter += rep.VerticesAfter
			total.TrianglesBefore += rep.TrianglesBefore
			total.TrianglesAfter += rep.TrianglesAfter
			total.BoundaryEdges += rep.BoundaryEdges
			total.RimQuads += rep.RimQuads
			total.NonManifold += rep.NonManifold
			total.RimCaps += rep.RimCaps

			if len(sm.Positions) > 0 {
				pb := SolidMeasureBounds(sm.Positions, wm)
				if !hasBounds {
					bMin, bMax = pb.Min, pb.Max
					hasBounds = true
				} else {
					bMin, bMax = SolidUnionBounds(bMin, bMax, pb.Min, pb.Max)
				}
			}
		}
	}

	if opts.OnlyRim {
		if total.RimQuads == 0 {
			return SolidifyReport{}, errors.New("solidify: the surface is closed, so there is no rim to keep alone")
		}
		// A material that reaches no open border has no rim.
		dropEmptyParts(b)
	}

	if hasBounds {
		total.Bounds = SolidifyBounds{
			Min: bMin,
			Max: bMax,
			Size: [3]float64{
				bMax[0] - bMin[0],
				bMax[1] - bMin[1],
				bMax[2] - bMin[2],
			},
		}
	}
	return total, nil
}

// dropEmptyParts removes the parts of b an edit left without triangles, which cannot be written, and the drawables without parts.
func dropEmptyParts(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d != nil {
			d.Parts = slices.DeleteFunc(d.Parts, func(p scenemodel.Part) bool { return len(p.Mesh.Positions) == 0 })
		}
	}
	b.Drawables = slices.DeleteFunc(b.Drawables, func(d *scenemodel.Drawable) bool { return d != nil && len(d.Parts) == 0 })
}

type solidBoundaryEdge struct {
	A, B uint32 `json:"-" yaml:"-" xml:"-"`
}

func SolidApplySeamMesh(sm *authormeshchair.SeamMesh, opts SolidifyOptions) SolidifyReport {
	origN := len(sm.Positions)
	origTris := slices.Clone(sm.Tris)
	rep := SolidifyReport{
		VerticesBefore:  origN,
		TrianglesBefore: len(origTris),
		Thickness:       opts.Thickness,
		Offset:          opts.Offset,
	}
	if origN == 0 || len(origTris) == 0 {
		rep.VerticesAfter = len(sm.Positions)
		rep.TrianglesAfter = len(sm.Tris)
		return rep
	}
	if opts.Complex {
		return solidApplyComplex(sm, opts, origTris, rep)
	}

	// Group coincident 3D positions across UV seams and hard-edge splits so shell corners stay watertight.
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	maxPID := uint32(0)
	for _, pid := range posID {
		if pid > maxPID {
			maxPID = pid
		}
	}
	numPos := int(maxPID) + 1

	// Accumulate corner-angle-weighted outward normals per canonical position.
	accN := make([][3]float64, numPos)
	triN := make([][3]float64, len(origTris))
	for ti, t := range origTris {
		fn, area := solidTriNormal(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= solidMinArea {
			continue
		}
		triN[ti] = fn
		angles := solidTriCornerAngles(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		for k := range 3 {
			pid := posID[t[k]]
			w := angles[k]
			if w <= 0 {
				w = 1e-6
			}
			accN[pid][0] += fn[0] * w
			accN[pid][1] += fn[1] * w
			accN[pid][2] += fn[2] * w
		}
	}

	// Fallback to existing vertex normals if a canonical position only belongs to degenerate triangles.
	avgN := make([][3]float64, numPos)
	for pid, a := range accN {
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > 1e-12 {
			avgN[pid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
		} else {
			avgN[pid] = [3]float64{0, 1, 0}
		}
	}

	// Compute displacement direction per canonical position, with optional Blender Even Thickness miter scaling.
	dispVec := make([][3]float64, numPos)
	if opts.Even {
		minDot := make([]float64, numPos)
		for i := range minDot {
			minDot[i] = 1.0
		}
		for ti, t := range origTris {
			fn := triN[ti]
			if fn == ([3]float64{}) {
				continue
			}
			for k := range 3 {
				pid := posID[t[k]]
				d := solidDot(avgN[pid], fn)
				if d > 0 && d < minDot[pid] {
					minDot[pid] = d
				}
			}
		}
		for pid := range numPos {
			scale := 1.0 / max(minDot[pid], solidEvenMinCos)
			dispVec[pid] = [3]float64{
				avgN[pid][0] * scale,
				avgN[pid][1] * scale,
				avgN[pid][2] * scale,
			}
		}
	} else {
		copy(dispVec, avgN)
	}

	outerDisp := 0.5 * (opts.Offset + 1.0) * opts.Thickness
	innerDisp := 0.5 * (opts.Offset - 1.0) * opts.Thickness

	// Detect all open boundary half-edges on the original surface using canonical position IDs.
	bEdges := SolidFindBoundaryEdges(origTris, posID)
	rep.BoundaryEdges = len(bEdges)

	keep := make([]math3d.Vec3, 2*origN)
	if len(sm.Normals) == origN {
		for i, n := range sm.Normals {
			keep[i], keep[origN+i] = n, n.Neg()
		}
	}

	// Displace outer shell vertices [0 .. origN-1] and clone inner shell vertices [origN .. 2*origN-1].
	origPos := slices.Clone(sm.Positions)
	for i := range origN {
		nv := sm.CloneVertex(uint32(i))
		dv := dispVec[posID[i]]
		p := origPos[i]
		sm.Positions[i] = math3d.Vec3{
			X: float32(float64(p.X) + dv[0]*outerDisp),
			Y: float32(float64(p.Y) + dv[1]*outerDisp),
			Z: float32(float64(p.Z) + dv[2]*outerDisp),
		}
		sm.Positions[nv] = math3d.Vec3{
			X: float32(float64(p.X) + dv[0]*innerDisp),
			Y: float32(float64(p.Y) + dv[1]*innerDisp),
			Z: float32(float64(p.Z) + dv[2]*innerDisp),
		}
	}

	outerEnd := origN
	innerEnd := 2 * origN
	off := uint32(origN)

	// Build output triangles.
	sm.Tris = make([][3]uint32, 0, len(origTris)*2+len(bEdges)*2)
	if !opts.OnlyRim {
		for _, t := range origTris {
			sm.Tris = append(sm.Tris, t)
		}
		for _, t := range origTris {
			sm.Tris = append(sm.Tris, [3]uint32{off + t[0], off + t[2], off + t[1]})
		}
		sm.Faces = meshfaces.Repeat(sm.Faces, 2)
	} else {
		sm.Faces = nil
	}

	emitRim := opts.Rim || opts.OnlyRim
	if emitRim {
		for _, be := range bEdges {
			a, b := be.A, be.B
			ia, ib := off+a, off+b

			// Outward rim quad winding: (b, a, ia, ib) split into (b, a, ia) and (b, ia, ib).
			rb := sm.CloneVertex(b)
			ra := sm.CloneVertex(a)
			ria := sm.CloneVertex(ia)
			rib := sm.CloneVertex(ib)

			solidRimUVs(sm, a, b, rb, ra, ria, rib, opts.Thickness)

			sm.Tris = append(sm.Tris, [3]uint32{rb, ra, ria})
			sm.Tris = append(sm.Tris, [3]uint32{rb, ria, rib})
			if len(sm.Faces) > 0 || opts.OnlyRim {
				sm.Faces = append(sm.Faces, 4)
			}
			rep.RimQuads++
		}
	}

	if opts.FlipNormals {
		for i := range sm.Tris {
			sm.Tris[i][1], sm.Tris[i][2] = sm.Tris[i][2], sm.Tris[i][1]
		}
	}

	// Shade the rim, and what the source has no normals for, before compacting unused vertices.
	solidRecomputeNormals(sm, outerEnd, innerEnd, posID, numPos)
	solidKeepNormals(sm, keep, opts.FlipNormals)

	// When emitting only the rim, compact away the unused outer and inner shell vertices.
	if opts.OnlyRim {
		solidCompactUsedVertices(sm)
	}

	// Recompute glTF tangents when UVs and normals are present.
	solidRecomputeTangents(sm)

	rep.VerticesAfter = len(sm.Positions)
	rep.TrianglesAfter = len(sm.Tris)
	return rep
}

// solidRimUVs maps a rim quad's UVs cleanly: its outer edge (ra, rb) follows the original UV edge (a, b), its inner edge (ria, rib) offsets perpendicularly by the thickness, capped at 0.25.
func solidRimUVs(sm *authormeshchair.SeamMesh, a, b, rb, ra, ria, rib uint32, thickness float64) {
	if len(sm.Uvs) <= int(rib) {
		return
	}
	uvA := sm.Uvs[a]
	uvB := sm.Uvs[b]
	du := float64(uvB.X) - float64(uvA.X)
	dv := float64(uvB.Y) - float64(uvA.Y)
	l := math.Hypot(du, dv)
	vStep := min(thickness, 0.25)
	var px, py float64
	if l > 1e-6 {
		px, py = -dv/l*vStep, du/l*vStep
	} else {
		px, py = 0, vStep
	}
	sm.Uvs[rb] = uvB
	sm.Uvs[ra] = uvA
	sm.Uvs[ria] = math3d.Vec2{X: float32(float64(uvA.X) + px), Y: float32(float64(uvA.Y) + py)}
	sm.Uvs[rib] = math3d.Vec2{X: float32(float64(uvB.X) + px), Y: float32(float64(uvB.Y) + py)}
}

func SolidFindBoundaryEdges(tris [][3]uint32, posID []uint32) []solidBoundaryEdge {
	edgeCount := make(map[[2]uint32]int, len(tris)*3/2)
	for _, t := range tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa != pb {
				edgeCount[solidEdgeKey(pa, pb)]++
			}
		}
	}

	var bEdges []solidBoundaryEdge
	for _, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			pa, pb := posID[a], posID[b]
			if pa != pb && edgeCount[solidEdgeKey(pa, pb)] == 1 {
				bEdges = append(bEdges, solidBoundaryEdge{A: a, B: b})
			}
		}
	}
	return bEdges
}

func solidRecomputeNormals(sm *authormeshchair.SeamMesh, outerEnd, innerEnd int, outerPosID []uint32, numPos int) {
	n := len(sm.Positions)
	sm.Normals = make([]math3d.Vec3, n)
	if n == 0 || len(sm.Tris) == 0 {
		return
	}

	outerAcc := make([][3]float64, numPos)
	innerAcc := make([][3]float64, numPos)
	rimAcc := make([][3]float64, n)

	for _, t := range sm.Tris {
		fn, area := solidTriNormal(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= solidMinArea {
			continue
		}
		angles := solidTriCornerAngles(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		for k := range 3 {
			v := int(t[k])
			w := angles[k]
			if w <= 0 {
				w = 1e-6
			}
			switch {
			case v < outerEnd:
				pid := outerPosID[v]
				outerAcc[pid][0] += fn[0] * w
				outerAcc[pid][1] += fn[1] * w
				outerAcc[pid][2] += fn[2] * w
			case v < innerEnd:
				pid := outerPosID[v-outerEnd]
				innerAcc[pid][0] += fn[0] * w
				innerAcc[pid][1] += fn[1] * w
				innerAcc[pid][2] += fn[2] * w
			default:
				rimAcc[v][0] += fn[0] * w
				rimAcc[v][1] += fn[1] * w
				rimAcc[v][2] += fn[2] * w
			}
		}
	}

	for v := range n {
		var a [3]float64
		switch {
		case v < outerEnd:
			a = outerAcc[outerPosID[v]]
		case v < innerEnd:
			a = innerAcc[outerPosID[v-outerEnd]]
		default:
			a = rimAcc[v]
		}
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > 1e-12 {
			sm.Normals[v] = math3d.Vec3{
				X: float32(a[0] / l),
				Y: float32(a[1] / l),
				Z: float32(a[2] / l),
			}
		} else {
			sm.Normals[v] = math3d.Vec3{Y: 1}
		}
	}
}

// solidKeepNormals gives vertex i the source's normal keep[i], so hard edges stay hard and smooth ones smooth on both shells, turned round with flip. A zero normal, or one turned away from the vertex's own faces, leaves the normal computed for it.
func solidKeepNormals(sm *authormeshchair.SeamMesh, keep []math3d.Vec3, flip bool) {
	facing := make([][3]float64, len(keep))
	for _, t := range sm.Tris {
		fn, area := solidTriNormal(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		for _, v := range t {
			if int(v) < len(keep) {
				for c := range 3 {
					facing[v][c] += fn[c] * area
				}
			}
		}
	}
	for v, n := range keep {
		if flip {
			n = n.Neg()
		}
		d := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		if l := math.Sqrt(solidDot(d, d)); l > 1e-6 && solidDot(d, facing[v]) >= 0 {
			sm.Normals[v] = math3d.Vec3{X: float32(d[0] / l), Y: float32(d[1] / l), Z: float32(d[2] / l)}
		}
	}
}

func solidCompactUsedVertices(sm *authormeshchair.SeamMesh) {
	n := len(sm.Positions)
	used := make([]bool, n)
	for _, t := range sm.Tris {
		used[t[0]] = true
		used[t[1]] = true
		used[t[2]] = true
	}

	remap := make([]uint32, n)
	kept := make([]int, 0, n)
	for i := range n {
		if used[i] {
			remap[i] = uint32(len(kept))
			kept = append(kept, i)
		}
	}
	if len(kept) == n {
		return
	}

	newN := len(kept)
	pos := make([]math3d.Vec3, newN)
	for i, old := range kept {
		pos[i] = sm.Positions[old]
	}
	sm.Positions = pos

	if len(sm.Normals) == n {
		dst := make([]math3d.Vec3, newN)
		for i, old := range kept {
			dst[i] = sm.Normals[old]
		}
		sm.Normals = dst
	}
	if len(sm.Uvs) == n {
		dst := make([]math3d.Vec2, newN)
		for i, old := range kept {
			dst[i] = sm.Uvs[old]
		}
		sm.Uvs = dst
	}
	if len(sm.Uv2s) == n {
		dst := make([]math3d.Vec2, newN)
		for i, old := range kept {
			dst[i] = sm.Uv2s[old]
		}
		sm.Uv2s = dst
	}
	if len(sm.Colors) == n {
		dst := make([]core.Color, newN)
		for i, old := range kept {
			dst[i] = sm.Colors[old]
		}
		sm.Colors = dst
	}
	if len(sm.LinearColors) == n {
		dst := make([]math3d.Vec4, newN)
		for i, old := range kept {
			dst[i] = sm.LinearColors[old]
		}
		sm.LinearColors = dst
	}
	if len(sm.Tangents) == n {
		dst := make([]math3d.Vec4, newN)
		for i, old := range kept {
			dst[i] = sm.Tangents[old]
		}
		sm.Tangents = dst
	}
	if len(sm.VertexColors) == n {
		dst := make([]math3d.Vec4, newN)
		for i, old := range kept {
			dst[i] = sm.VertexColors[old]
		}
		sm.VertexColors = dst
	}
	if len(sm.Parts) == n {
		dst := make([]int32, newN)
		for i, old := range kept {
			dst[i] = sm.Parts[old]
		}
		sm.Parts = dst
	}
	if sm.Skin != nil && len(sm.Skin.Joints) == n && len(sm.Skin.Weights) == n {
		joints := make([][4]uint16, newN)
		weights := make([]math3d.Vec4, newN)
		for i, old := range kept {
			joints[i] = sm.Skin.Joints[old]
			weights[i] = sm.Skin.Weights[old]
		}
		sm.Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	}

	for i, t := range sm.Tris {
		sm.Tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
	}
}

func solidRecomputeTangents(sm *authormeshchair.SeamMesh) {
	if len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		sm.Tangents = nil
		return
	}
	if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
			return
		}
	}
	sm.Tangents = nil
}

func solidEdgeKey(a, b uint32) [2]uint32 {
	if a < b {
		return [2]uint32{a, b}
	}
	return [2]uint32{b, a}
}

func solidDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func solidTriNormal(a, b, c math3d.Vec3) ([3]float64, float64) {
	abx := float64(b.X) - float64(a.X)
	aby := float64(b.Y) - float64(a.Y)
	abz := float64(b.Z) - float64(a.Z)
	acx := float64(c.X) - float64(a.X)
	acy := float64(c.Y) - float64(a.Y)
	acz := float64(c.Z) - float64(a.Z)

	nx := aby*acz - abz*acy
	ny := abz*acx - abx*acz
	nz := abx*acy - aby*acx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l <= 1e-18 {
		return [3]float64{}, 0
	}
	return [3]float64{nx / l, ny / l, nz / l}, 0.5 * l
}

func solidTriCornerAngles(a, b, c math3d.Vec3) [3]float64 {
	p := [3][3]float64{
		{float64(a.X), float64(a.Y), float64(a.Z)},
		{float64(b.X), float64(b.Y), float64(b.Z)},
		{float64(c.X), float64(c.Y), float64(c.Z)},
	}
	var out [3]float64
	for k := range 3 {
		u := p[(k+1)%3]
		v := p[(k+2)%3]
		e1 := [3]float64{u[0] - p[k][0], u[1] - p[k][1], u[2] - p[k][2]}
		e2 := [3]float64{v[0] - p[k][0], v[1] - p[k][1], v[2] - p[k][2]}
		l1 := math.Sqrt(solidDot(e1, e1))
		l2 := math.Sqrt(solidDot(e2, e2))
		if l1 <= 1e-15 || l2 <= 1e-15 {
			continue
		}
		cs := solidDot(e1, e2) / (l1 * l2)
		if cs > 1 {
			cs = 1
		} else if cs < -1 {
			cs = -1
		}
		out[k] = math.Acos(cs)
	}
	return out
}

func SolidMeasureBounds(positions []math3d.Vec3, wm math3d.Mat4) SolidifyBounds {
	if len(positions) == 0 {
		return SolidifyBounds{}
	}
	p0 := wm.TransformPoint(positions[0])
	mn := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
	mx := mn
	for _, p := range positions[1:] {
		q := wm.TransformPoint(p)
		x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
		mn[0], mn[1], mn[2] = min(mn[0], x), min(mn[1], y), min(mn[2], z)
		mx[0], mx[1], mx[2] = max(mx[0], x), max(mx[1], y), max(mx[2], z)
	}
	return SolidifyBounds{
		Min: mn,
		Max: mx,
		Size: [3]float64{
			mx[0] - mn[0],
			mx[1] - mn[1],
			mx[2] - mn[2],
		},
	}
}

func SolidUnionBounds(aMin, aMax, bMin, bMax [3]float64) ([3]float64, [3]float64) {
	return [3]float64{
		min(aMin[0], bMin[0]),
		min(aMin[1], bMin[1]),
		min(aMin[2], bMin[2]),
	}, [3]float64{
		max(aMax[0], bMax[0]),
		max(aMax[1], bMax[1]),
		max(aMax[2], bMax[2]),
	}
}
