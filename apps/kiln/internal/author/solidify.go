package author

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
	// FlipNormals inverts the emitted triangle winding and recomputed outward normals.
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

func (o *SolidifyOptions) normalize() error {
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
	if err := opts.normalize(); err != nil {
		return render3d.Mesh{}, SolidifyReport{}, err
	}
	sm := newSeamMesh(m, nil, nil)
	rep := solidApplySeamMesh(&sm, opts)
	rep.Parts = 1
	rep.Bounds = solidMeasureBounds(sm.positions, math3d.Mat4Identity())
	out, _, _ := sm.toMesh()
	return out, rep, nil
}

// SolidifyBuilt thickens every visible drawable part of b in place, preserving materials, UVs, vertex colors and skinning.
func SolidifyBuilt(b *scenemodel.Built, opts SolidifyOptions) (SolidifyReport, error) {
	if b == nil {
		return SolidifyReport{}, errors.New("solidify: nil built scene")
	}
	if err := opts.normalize(); err != nil {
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
		if d == nil || d.Node == nil || !uvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := newSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep := solidApplySeamMesh(&sm, opts)
			p.Mesh, p.VertexColors, p.Skin = sm.toMesh()

			total.Parts++
			total.VerticesBefore += rep.VerticesBefore
			total.VerticesAfter += rep.VerticesAfter
			total.TrianglesBefore += rep.TrianglesBefore
			total.TrianglesAfter += rep.TrianglesAfter
			total.BoundaryEdges += rep.BoundaryEdges
			total.RimQuads += rep.RimQuads
			total.NonManifold += rep.NonManifold
			total.RimCaps += rep.RimCaps

			if len(sm.positions) > 0 {
				pb := solidMeasureBounds(sm.positions, wm)
				if !hasBounds {
					bMin, bMax = pb.Min, pb.Max
					hasBounds = true
				} else {
					bMin, bMax = solidUnionBounds(bMin, bMax, pb.Min, pb.Max)
				}
			}
		}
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

type solidBoundaryEdge struct {
	a, b uint32
}

func solidApplySeamMesh(sm *seamMesh, opts SolidifyOptions) SolidifyReport {
	origN := len(sm.positions)
	origTris := slices.Clone(sm.tris)
	rep := SolidifyReport{
		VerticesBefore:  origN,
		TrianglesBefore: len(origTris),
		Thickness:       opts.Thickness,
		Offset:          opts.Offset,
	}
	if origN == 0 || len(origTris) == 0 {
		rep.VerticesAfter = len(sm.positions)
		rep.TrianglesAfter = len(sm.tris)
		return rep
	}
	if opts.Complex {
		return solidApplyComplex(sm, opts, origTris, rep)
	}

	// Group coincident 3D positions across UV seams and hard-edge splits so shell corners stay watertight.
	posID := buildPositionIDs(sm.positions)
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
		fn, area := solidTriNormal(sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]])
		if area <= solidMinArea {
			continue
		}
		triN[ti] = fn
		angles := solidTriCornerAngles(sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]])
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
	bEdges := solidFindBoundaryEdges(origTris, posID)
	rep.BoundaryEdges = len(bEdges)

	// Displace outer shell vertices [0 .. origN-1] and clone inner shell vertices [origN .. 2*origN-1].
	origPos := slices.Clone(sm.positions)
	for i := range origN {
		nv := sm.cloneVertex(uint32(i))
		dv := dispVec[posID[i]]
		p := origPos[i]
		sm.positions[i] = math3d.Vec3{
			X: float32(float64(p.X) + dv[0]*outerDisp),
			Y: float32(float64(p.Y) + dv[1]*outerDisp),
			Z: float32(float64(p.Z) + dv[2]*outerDisp),
		}
		sm.positions[nv] = math3d.Vec3{
			X: float32(float64(p.X) + dv[0]*innerDisp),
			Y: float32(float64(p.Y) + dv[1]*innerDisp),
			Z: float32(float64(p.Z) + dv[2]*innerDisp),
		}
	}

	outerEnd := origN
	innerEnd := 2 * origN
	off := uint32(origN)

	// Build output triangles.
	sm.tris = make([][3]uint32, 0, len(origTris)*2+len(bEdges)*2)
	if !opts.OnlyRim {
		for _, t := range origTris {
			sm.tris = append(sm.tris, t)
		}
		for _, t := range origTris {
			sm.tris = append(sm.tris, [3]uint32{off + t[0], off + t[2], off + t[1]})
		}
	}

	emitRim := opts.Rim || opts.OnlyRim
	if emitRim {
		for _, be := range bEdges {
			a, b := be.a, be.b
			ia, ib := off+a, off+b

			// Outward rim quad winding: (b, a, ia, ib) split into (b, a, ia) and (b, ia, ib).
			rb := sm.cloneVertex(b)
			ra := sm.cloneVertex(a)
			ria := sm.cloneVertex(ia)
			rib := sm.cloneVertex(ib)

			solidRimUVs(sm, a, b, rb, ra, ria, rib, opts.Thickness)

			sm.tris = append(sm.tris, [3]uint32{rb, ra, ria})
			sm.tris = append(sm.tris, [3]uint32{rb, ria, rib})
			rep.RimQuads++
		}
	}

	if opts.FlipNormals {
		for i := range sm.tris {
			sm.tris[i][1], sm.tris[i][2] = sm.tris[i][2], sm.tris[i][1]
		}
	}

	// Recompute outward unit normals per shell and rim before compacting unused vertices.
	solidRecomputeNormals(sm, outerEnd, innerEnd, posID, numPos)

	// When emitting only the rim, compact away the unused outer and inner shell vertices.
	if opts.OnlyRim {
		solidCompactUsedVertices(sm)
	}

	// Recompute glTF tangents when UVs and normals are present.
	solidRecomputeTangents(sm)

	rep.VerticesAfter = len(sm.positions)
	rep.TrianglesAfter = len(sm.tris)
	return rep
}

// solidRimUVs maps a rim quad's UVs cleanly: its outer edge (ra, rb) follows the original UV edge (a, b), its inner edge (ria, rib) offsets perpendicularly by the thickness, capped at 0.25.
func solidRimUVs(sm *seamMesh, a, b, rb, ra, ria, rib uint32, thickness float64) {
	if len(sm.uvs) <= int(rib) {
		return
	}
	uvA := sm.uvs[a]
	uvB := sm.uvs[b]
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
	sm.uvs[rb] = uvB
	sm.uvs[ra] = uvA
	sm.uvs[ria] = math3d.Vec2{X: float32(float64(uvA.X) + px), Y: float32(float64(uvA.Y) + py)}
	sm.uvs[rib] = math3d.Vec2{X: float32(float64(uvB.X) + px), Y: float32(float64(uvB.Y) + py)}
}

func solidFindBoundaryEdges(tris [][3]uint32, posID []uint32) []solidBoundaryEdge {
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
				bEdges = append(bEdges, solidBoundaryEdge{a: a, b: b})
			}
		}
	}
	return bEdges
}

func solidRecomputeNormals(sm *seamMesh, outerEnd, innerEnd int, outerPosID []uint32, numPos int) {
	n := len(sm.positions)
	sm.normals = make([]math3d.Vec3, n)
	if n == 0 || len(sm.tris) == 0 {
		return
	}

	outerAcc := make([][3]float64, numPos)
	innerAcc := make([][3]float64, numPos)
	rimAcc := make([][3]float64, n)

	for _, t := range sm.tris {
		fn, area := solidTriNormal(sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]])
		if area <= solidMinArea {
			continue
		}
		angles := solidTriCornerAngles(sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]])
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
			sm.normals[v] = math3d.Vec3{
				X: float32(a[0] / l),
				Y: float32(a[1] / l),
				Z: float32(a[2] / l),
			}
		} else {
			sm.normals[v] = math3d.Vec3{Y: 1}
		}
	}
}

func solidCompactUsedVertices(sm *seamMesh) {
	n := len(sm.positions)
	used := make([]bool, n)
	for _, t := range sm.tris {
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
		pos[i] = sm.positions[old]
	}
	sm.positions = pos

	if len(sm.normals) == n {
		dst := make([]math3d.Vec3, newN)
		for i, old := range kept {
			dst[i] = sm.normals[old]
		}
		sm.normals = dst
	}
	if len(sm.uvs) == n {
		dst := make([]math3d.Vec2, newN)
		for i, old := range kept {
			dst[i] = sm.uvs[old]
		}
		sm.uvs = dst
	}
	if len(sm.uv2s) == n {
		dst := make([]math3d.Vec2, newN)
		for i, old := range kept {
			dst[i] = sm.uv2s[old]
		}
		sm.uv2s = dst
	}
	if len(sm.colors) == n {
		dst := make([]core.Color, newN)
		for i, old := range kept {
			dst[i] = sm.colors[old]
		}
		sm.colors = dst
	}
	if len(sm.linearColors) == n {
		dst := make([]math3d.Vec4, newN)
		for i, old := range kept {
			dst[i] = sm.linearColors[old]
		}
		sm.linearColors = dst
	}
	if len(sm.tangents) == n {
		dst := make([]math3d.Vec4, newN)
		for i, old := range kept {
			dst[i] = sm.tangents[old]
		}
		sm.tangents = dst
	}
	if len(sm.vertexColors) == n {
		dst := make([]math3d.Vec4, newN)
		for i, old := range kept {
			dst[i] = sm.vertexColors[old]
		}
		sm.vertexColors = dst
	}
	if sm.skin != nil && len(sm.skin.Joints) == n && len(sm.skin.Weights) == n {
		joints := make([][4]uint16, newN)
		weights := make([]math3d.Vec4, newN)
		for i, old := range kept {
			joints[i] = sm.skin.Joints[old]
			weights[i] = sm.skin.Weights[old]
		}
		sm.skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
	}

	for i, t := range sm.tris {
		sm.tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
	}
}

func solidRecomputeTangents(sm *seamMesh) {
	if len(sm.positions) == 0 || len(sm.tris) == 0 {
		sm.tangents = nil
		return
	}
	if len(sm.uvs) == len(sm.positions) && len(sm.normals) == len(sm.positions) {
		tmp, _, _ := sm.toMesh()
		if err := generateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.positions) {
			sm.tangents = tmp.Tangents
			return
		}
	}
	sm.tangents = nil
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

func solidMeasureBounds(positions []math3d.Vec3, wm math3d.Mat4) SolidifyBounds {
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

func solidUnionBounds(aMin, aMax, bMin, bMax [3]float64) ([3]float64, [3]float64) {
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
