package authormeshchair

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultSeamWeldEpsilon is the default spatial weld distance in metres when welding is enabled without an explicit distance.
	DefaultSeamWeldEpsilon = 1e-5
	// DefaultSeamCleanAreaEpsilon is the default minimum triangle area in square metres kept by degenerate cleanup.
	DefaultSeamCleanAreaEpsilon = 1e-10
	// DefaultSeamMaxHoleEdges is the default maximum boundary edge loop length capped by hole filling.
	DefaultSeamMaxHoleEdges = 32
	// DefaultSeamHardAngleDeg is the default dihedral angle threshold in degrees above which weighted normals split sharp edges.
	DefaultSeamHardAngleDeg = 45.0
	// DefaultSeamWeightPower is the default exponent applied to face weights during weighted normal calculation.
	DefaultSeamWeightPower = 1.0

	SeamUVMatchEpsilon    = 1e-4
	seamPosGroupTolerance = 1e-6
)

// SeamWeightMode selects how face normals are weighted at each vertex in ComputeWeightedNormals.
type SeamWeightMode string

const (
	SeamWeightArea     SeamWeightMode = "area"
	SeamWeightAngle    SeamWeightMode = "angle"
	SeamWeightCombined SeamWeightMode = "combined"
)

// ParseSeamWeightMode validates a weighted-normal mode string.
func ParseSeamWeightMode(s string) (SeamWeightMode, error) {
	switch SeamWeightMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", SeamWeightArea:
		return SeamWeightArea, nil
	case SeamWeightAngle:
		return SeamWeightAngle, nil
	case SeamWeightCombined:
		return SeamWeightCombined, nil
	default:
		return "", fmt.Errorf("unknown weight mode %q (want area, angle or combined)", s)
	}
}

// SeamRepairOptions configures RepairMeshSeams and RepairBuiltSeams.
type SeamRepairOptions struct {
	Weld            bool
	WeldEpsilon     float64
	KeepUVSeams     bool
	Clean           bool
	CleanAreaEps    float64
	FillHoles       bool
	MaxHoleEdges    int
	RecalcNormals   bool
	WeightedNormals bool
	HardAngleDeg    float64
	WeightMode      SeamWeightMode
	WeightPower     float64
}

// SeamMetrics holds mesh topology counts measured before and after seam repair.
type SeamMetrics struct {
	Vertices         int `json:"vertices"`
	Triangles        int `json:"triangles"`
	BoundaryEdges    int `json:"boundaryEdges"`
	NonManifoldEdges int `json:"nonManifoldEdges"`
}

// SeamRepairReport summarizes before/after mesh hygiene and weighted-normal metrics.
type SeamRepairReport struct {
	Parts                 int         `json:"parts"`
	Before                SeamMetrics `json:"before"`
	After                 SeamMetrics `json:"after"`
	WeldedVertices        int         `json:"weldedVertices"`
	DegenerateRemoved     int         `json:"degenerateRemoved"`
	DuplicateFacesRemoved int         `json:"duplicateFacesRemoved"`
	LooseVerticesRemoved  int         `json:"looseVerticesRemoved"`
	HolesFilled           int         `json:"holesFilled"`
	HolesSkipped          int         `json:"holesSkipped,omitempty"`
	// LargestSkipped is the number of edges of the largest hole left for being over MaxHoleEdges, and Sheets how many open sheets kept their outline, a loose triangle included.
	LargestSkipped int `json:"largestSkipped,omitempty"`
	Sheets         int `json:"sheets,omitempty"`
	FillTriangles  int `json:"fillTriangles"`
	FlippedFaces   int `json:"flippedFaces"`
	HardEdgesSplit int `json:"hardEdgesSplit"`
}

func (o *SeamRepairOptions) Normalize() error {
	if o.Weld {
		if math.IsNaN(o.WeldEpsilon) || math.IsInf(o.WeldEpsilon, 0) {
			return fmt.Errorf("seam: invalid weld epsilon %v", o.WeldEpsilon)
		}
		if o.WeldEpsilon < 0 {
			o.WeldEpsilon = DefaultSeamWeldEpsilon
		}
	}
	if o.CleanAreaEps <= 0 {
		o.CleanAreaEps = DefaultSeamCleanAreaEpsilon
	}
	if o.MaxHoleEdges <= 0 {
		o.MaxHoleEdges = DefaultSeamMaxHoleEdges
	}
	if o.WeightedNormals {
		if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
			return fmt.Errorf("seam: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
		}
		mode, err := ParseSeamWeightMode(string(o.WeightMode))
		if err != nil {
			return fmt.Errorf("seam: %w", err)
		}
		o.WeightMode = mode
		if o.WeightPower == 0 {
			o.WeightPower = DefaultSeamWeightPower
		}
		if math.IsNaN(o.WeightPower) || math.IsInf(o.WeightPower, 0) || o.WeightPower <= 0 {
			return fmt.Errorf("seam: weight-power must be > 0, got %v", o.WeightPower)
		}
	}
	return nil
}

// seamMesh holds a render3d.Mesh together with optional scenemodel.Part per-vertex attachments
// so welding, compaction, hole-fill fan vertices and sharp-edge vertex splits keep all attributes in lockstep.
type SeamMesh struct {
	Positions    []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Normals      []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uvs          []math3d.Vec2
	Uv2s         []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Colors       []core.Color  `json:"-" yaml:"-" xml:"-"`
	LinearColors []math3d.Vec4
	Tangents     []math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	VertexColors []math3d.Vec4
	Skin         *scenemodel.PartSkin `json:"-" yaml:"-" xml:"-"`
	Tris         [][3]uint32          `json:"-" yaml:"-" xml:"-"`
	// Faces holds the polygons Tris was split from, as render3d.Mesh.Faces does. Code that adds, drops or reorders Tris must do the same to it or clear it.
	Faces []uint32 `json:"-" yaml:"-" xml:"-"`
	// Parts holds the part each vertex belongs to where the mesh is several parts joined (authorpartjoin), nil for a mesh of one part.
	Parts []int32 `json:"-" yaml:"-" xml:"-"`
}

func (sm *SeamMesh) ToMesh() (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	indices := make([]uint32, len(sm.Tris)*3)
	for i, t := range sm.Tris {
		indices[3*i] = t[0]
		indices[3*i+1] = t[1]
		indices[3*i+2] = t[2]
	}
	m := render3d.Mesh{
		Positions:    sm.Positions,
		Normals:      sm.Normals,
		UVs:          sm.Uvs,
		UV2s:         sm.Uv2s,
		Colors:       sm.Colors,
		LinearColors: sm.LinearColors,
		Tangents:     sm.Tangents,
		Indices:      indices,
		Faces:        sm.Faces,
	}
	return m, sm.VertexColors, sm.Skin
}

func (sm *SeamMesh) CloneVertex(idx uint32) uint32 {
	out := uint32(len(sm.Positions))
	sm.Positions = append(sm.Positions, sm.Positions[idx])
	if len(sm.Normals) > 0 {
		sm.Normals = append(sm.Normals, sm.Normals[idx])
	}
	if len(sm.Uvs) > 0 {
		sm.Uvs = append(sm.Uvs, sm.Uvs[idx])
	}
	if len(sm.Uv2s) > 0 {
		sm.Uv2s = append(sm.Uv2s, sm.Uv2s[idx])
	}
	if len(sm.Colors) > 0 {
		sm.Colors = append(sm.Colors, sm.Colors[idx])
	}
	if len(sm.LinearColors) > 0 {
		sm.LinearColors = append(sm.LinearColors, sm.LinearColors[idx])
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = append(sm.Tangents, sm.Tangents[idx])
	}
	if len(sm.VertexColors) > 0 {
		sm.VertexColors = append(sm.VertexColors, sm.VertexColors[idx])
	}
	if len(sm.Parts) > 0 {
		sm.Parts = append(sm.Parts, sm.Parts[idx])
	}
	if sm.Skin != nil {
		sm.Skin.Joints = append(sm.Skin.Joints, sm.Skin.Joints[idx])
		sm.Skin.Weights = append(sm.Skin.Weights, sm.Skin.Weights[idx])
	}
	return out
}

func (sm *SeamMesh) InternalAppendAveragedVertex(loop []uint32, fallbackNormal math3d.Vec3) uint32 {
	k := float64(len(loop))
	var px, py, pz float64
	for _, v := range loop {
		p := sm.Positions[v]
		px += float64(p.X)
		py += float64(p.Y)
		pz += float64(p.Z)
	}
	out := uint32(len(sm.Positions))
	sm.Positions = append(sm.Positions, math3d.Vec3{
		X: float32(px / k),
		Y: float32(py / k),
		Z: float32(pz / k),
	})

	if len(sm.Normals) > 0 {
		var nx, ny, nz float64
		for _, v := range loop {
			n := sm.Normals[v]
			nx += float64(n.X)
			ny += float64(n.Y)
			nz += float64(n.Z)
		}
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
			sm.Normals = append(sm.Normals, math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)})
		} else {
			sm.Normals = append(sm.Normals, fallbackNormal)
		}
	}
	if len(sm.Uvs) > 0 {
		var u, v float64
		for _, idx := range loop {
			u += float64(sm.Uvs[idx].X)
			v += float64(sm.Uvs[idx].Y)
		}
		sm.Uvs = append(sm.Uvs, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}
	if len(sm.Uv2s) > 0 {
		var u, v float64
		for _, idx := range loop {
			u += float64(sm.Uv2s[idx].X)
			v += float64(sm.Uv2s[idx].Y)
		}
		sm.Uv2s = append(sm.Uv2s, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}
	if len(sm.Colors) > 0 {
		var r, g, b, a float64
		for _, idx := range loop {
			c := uint32(sm.Colors[idx])
			r += float64((c >> 24) & 0xff)
			g += float64((c >> 16) & 0xff)
			b += float64((c >> 8) & 0xff)
			a += float64(c & 0xff)
		}
		packed := (uint32(math.Round(r/k)) << 24) |
			(uint32(math.Round(g/k)) << 16) |
			(uint32(math.Round(b/k)) << 8) |
			uint32(math.Round(a/k))
		sm.Colors = append(sm.Colors, core.Color(packed))
	}
	if len(sm.LinearColors) > 0 {
		var x, y, z, w float64
		for _, idx := range loop {
			c := sm.LinearColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.LinearColors = append(sm.LinearColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if len(sm.Tangents) > 0 {
		var x, y, z, w float64
		for _, idx := range loop {
			t := sm.Tangents[idx]
			x += float64(t.X)
			y += float64(t.Y)
			z += float64(t.Z)
			w += float64(t.W)
		}
		sign := float32(1)
		if w < 0 {
			sign = -1
		}
		if l := math.Sqrt(x*x + y*y + z*z); l > 1e-12 {
			sm.Tangents = append(sm.Tangents, math3d.Vec4{X: float32(x / l), Y: float32(y / l), Z: float32(z / l), W: sign})
		} else {
			sm.Tangents = append(sm.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: sign})
		}
	}
	if len(sm.VertexColors) > 0 {
		var x, y, z, w float64
		for _, idx := range loop {
			c := sm.VertexColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.VertexColors = append(sm.VertexColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if len(sm.Parts) > 0 {
		sm.Parts = append(sm.Parts, sm.Parts[loop[0]])
	}
	if sm.Skin != nil {
		sm.Skin.Joints = append(sm.Skin.Joints, sm.Skin.Joints[loop[0]])
		sm.Skin.Weights = append(sm.Skin.Weights, sm.Skin.Weights[loop[0]])
	}
	return out
}

func (sm *SeamMesh) RemapVertices(keepOrder []uint32) {
	newN := len(keepOrder)
	pos := make([]math3d.Vec3, newN)
	for i, old := range keepOrder {
		pos[i] = sm.Positions[old]
	}
	sm.Positions = pos

	if len(sm.Normals) > 0 {
		dst := make([]math3d.Vec3, newN)
		for i, old := range keepOrder {
			dst[i] = sm.Normals[old]
		}
		sm.Normals = dst
	}
	if len(sm.Uvs) > 0 {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = sm.Uvs[old]
		}
		sm.Uvs = dst
	}
	if len(sm.Uv2s) > 0 {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = sm.Uv2s[old]
		}
		sm.Uv2s = dst
	}
	if len(sm.Colors) > 0 {
		dst := make([]core.Color, newN)
		for i, old := range keepOrder {
			dst[i] = sm.Colors[old]
		}
		sm.Colors = dst
	}
	if len(sm.LinearColors) > 0 {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = sm.LinearColors[old]
		}
		sm.LinearColors = dst
	}
	if len(sm.Tangents) > 0 {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = sm.Tangents[old]
		}
		sm.Tangents = dst
	}
	if len(sm.VertexColors) > 0 {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = sm.VertexColors[old]
		}
		sm.VertexColors = dst
	}
	if len(sm.Parts) > 0 {
		dst := make([]int32, newN)
		for i, old := range keepOrder {
			dst[i] = sm.Parts[old]
		}
		sm.Parts = dst
	}
	if sm.Skin != nil {
		joints := make([][4]uint16, newN)
		weights := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			joints[i] = sm.Skin.Joints[old]
			weights[i] = sm.Skin.Weights[old]
		}
		sm.Skin.Joints = joints
		sm.Skin.Weights = weights
	}
}

func U32EdgeKey(a, b uint32) [2]uint32 {
	if a < b {
		return [2]uint32{a, b}
	}
	return [2]uint32{b, a}
}

// CountEdges counts the edges of tris that one triangle has and those more than two have, with the vertices of one number in at taken as one. An edge that as many triangles run along one way as the other does not count as non-manifold, as scenemesh.AuditGameTopologyParts does not: closed shells touch there, such as two planks of a crate, and each is manifold by itself.
func CountEdges(tris [][3]uint32, at []uint32) (boundary, nonManifold int) {
	uses := make(map[[2]uint32][2]int, len(tris)*3/2)
	for _, t := range tris {
		for k := range 3 {
			a, b := at[t[k]], at[t[(k+1)%3]]
			if a == b {
				continue
			}
			e := U32EdgeKey(a, b)
			u := uses[e]
			if a == e[0] {
				u[0]++
			} else {
				u[1]++
			}
			uses[e] = u
		}
	}
	for _, u := range uses {
		switch n := u[0] + u[1]; {
		case n == 1:
			boundary++
		case n > 2 && u[0] != u[1]:
			nonManifold++
		}
	}
	return boundary, nonManifold
}

func CanonFloat32Bits(v float32) int64 {
	if v == 0 {
		return 0
	}
	return int64(math.Float32bits(v))
}

func Vec3DistSq64(a, b math3d.Vec3) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	return dx*dx + dy*dy + dz*dz
}

func Vec2DistSq64(a, b math3d.Vec2) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	return dx*dx + dy*dy
}

func TriArea64(a, b, c math3d.Vec3) float64 {
	ux, uy, uz := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
	vx, vy, vz := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func TriNormal64(a, b, c math3d.Vec3) ([3]float64, float64) {
	ux, uy, uz := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
	vx, vy, vz := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func SortedTriKey(t [3]uint32) [3]uint32 {
	a, b, c := t[0], t[1], t[2]
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	return [3]uint32{a, b, c}
}

// buildPositionIDs groups vertices that share the same 3D position within seamPosGroupTolerance.
func BuildPositionIDs(positions []math3d.Vec3) []uint32 {
	n := len(positions)
	ids := make([]uint32, n)
	tol := seamPosGroupTolerance
	tolSq := tol * tol
	grid := make(map[[3]int64][]uint32, n)
	reps := make([]math3d.Vec3, 0, n)

	for i, p := range positions {
		c := [3]int64{
			int64(math.Floor(float64(p.X) / tol)),
			int64(math.Floor(float64(p.Y) / tol)),
			int64(math.Floor(float64(p.Z) / tol)),
		}
		best := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, pid := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if best >= 0 && int(pid) >= best {
							continue
						}
						if Vec3DistSq64(reps[pid], p) <= tolSq {
							best = int(pid)
						}
					}
				}
			}
		}
		if best >= 0 {
			ids[i] = uint32(best)
			continue
		}
		pid := uint32(len(reps))
		ids[i] = pid
		reps = append(reps, p)
		grid[c] = append(grid[c], pid)
	}
	return ids
}

func TriHasDirectedPosEdge(t [3]uint32, posID []uint32, pa, pb uint32) bool {
	for k := range 3 {
		if posID[t[k]] == pa && posID[t[(k+1)%3]] == pb {
			return true
		}
	}
	return false
}

func SameTriWinding(a, b [3]uint32) bool {
	for k := range 3 {
		if b[k] == a[0] {
			return b[(k+1)%3] == a[1]
		}
	}
	return false
}

func LoopNewellNormal(positions []math3d.Vec3, loop []uint32) [3]float64 {
	var nx, ny, nz float64
	k := len(loop)
	for i := range k {
		a := positions[loop[i]]
		b := positions[loop[(i+1)%k]]
		nx += (float64(a.Y) - float64(b.Y)) * (float64(a.Z) + float64(b.Z))
		ny += (float64(a.Z) - float64(b.Z)) * (float64(a.X) + float64(b.X))
		nz += (float64(a.X) - float64(b.X)) * (float64(a.Y) + float64(b.Y))
	}
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l <= 1e-18 {
		return [3]float64{}
	}
	return [3]float64{nx / l, ny / l, nz / l}
}

func EarClipLoop(positions []math3d.Vec3, loop []uint32, existingTris map[[3]uint32]struct{}) ([][3]uint32, bool) {
	k := len(loop)
	if k < 3 {
		return nil, false
	}
	if k == 3 {
		tri := [3]uint32{loop[0], loop[1], loop[2]}
		if _, dup := existingTris[SortedTriKey(tri)]; dup {
			return nil, false
		}
		return [][3]uint32{tri}, true
	}

	normal := LoopNewellNormal(positions, loop)
	if normal == ([3]float64{}) {
		return nil, false
	}

	// Build orthonormal basis (uAxis, vAxis) on the Newell plane.
	ref := [3]float64{1, 0, 0}
	if math.Abs(normal[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	uAxis := Cross64(normal, ref)
	uLen := math.Sqrt(Dot64(uAxis, uAxis))
	if uLen <= 1e-12 {
		return nil, false
	}
	uAxis = [3]float64{uAxis[0] / uLen, uAxis[1] / uLen, uAxis[2] / uLen}
	vAxis := Cross64(normal, uAxis)

	pts2D := make([][2]float64, k)
	for i, vi := range loop {
		p := positions[vi]
		v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		pts2D[i] = [2]float64{Dot64(v, uAxis), Dot64(v, vAxis)}
	}

	// Ensure 2D signed area is positive (CCW in projected plane).
	var area2 float64
	for i := range k {
		j := (i + 1) % k
		area2 += pts2D[i][0]*pts2D[j][1] - pts2D[j][0]*pts2D[i][1]
	}
	if area2 <= 1e-12 {
		return nil, false
	}

	rem := make([]int, k)
	for i := range k {
		rem[i] = i
	}
	out := make([][3]uint32, 0, k-2)
	for len(rem) > 3 {
		bestIdx := -1
		bestScore := -1.0
		m := len(rem)
		for i := range m {
			ip := rem[(i+m-1)%m]
			ic := rem[i]
			in := rem[(i+1)%m]
			a, b, c := pts2D[ip], pts2D[ic], pts2D[in]
			cross := (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
			if cross <= 1e-12 {
				continue
			}
			// Reject ears that contain any other remaining vertex.
			inside := false
			for j := range m {
				idx := rem[j]
				if idx == ip || idx == ic || idx == in {
					continue
				}
				if pointInTri2D(pts2D[idx], a, b, c) {
					inside = true
					break
				}
			}
			if inside {
				continue
			}
			tri := [3]uint32{loop[ip], loop[ic], loop[in]}
			if _, dup := existingTris[SortedTriKey(tri)]; dup {
				continue
			}
			// Prefer higher triangle quality (area / perimeter^2).
			d0 := math.Hypot(b[0]-a[0], b[1]-a[1])
			d1 := math.Hypot(c[0]-b[0], c[1]-b[1])
			d2 := math.Hypot(a[0]-c[0], a[1]-c[1])
			perim := d0 + d1 + d2
			score := cross / (perim*perim + 1e-18)
			if score > bestScore {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			return nil, false
		}
		ip := rem[(bestIdx+m-1)%m]
		ic := rem[bestIdx]
		in := rem[(bestIdx+1)%m]
		out = append(out, [3]uint32{loop[ip], loop[ic], loop[in]})
		rem = append(rem[:bestIdx], rem[bestIdx+1:]...)
	}
	lastTri := [3]uint32{loop[rem[0]], loop[rem[1]], loop[rem[2]]}
	if _, dup := existingTris[SortedTriKey(lastTri)]; dup {
		return nil, false
	}
	out = append(out, lastTri)
	return out, true
}

func pointInTri2D(p, a, b, c [2]float64) bool {
	c1 := (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0])
	c2 := (c[0]-b[0])*(p[1]-b[1]) - (c[1]-b[1])*(p[0]-b[0])
	c3 := (a[0]-c[0])*(p[1]-c[1]) - (a[1]-c[1])*(p[0]-c[0])
	return c1 >= -1e-12 && c2 >= -1e-12 && c3 >= -1e-12
}

func Cross64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func Dot64(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func TriCornerAngles64(a, b, c math3d.Vec3) [3]float64 {
	angleAt := func(o, p, q math3d.Vec3) float64 {
		ux, uy, uz := float64(p.X)-float64(o.X), float64(p.Y)-float64(o.Y), float64(p.Z)-float64(o.Z)
		vx, vy, vz := float64(q.X)-float64(o.X), float64(q.Y)-float64(o.Y), float64(q.Z)-float64(o.Z)
		ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
		vl := math.Sqrt(vx*vx + vy*vy + vz*vz)
		if ul <= 1e-18 || vl <= 1e-18 {
			return 0
		}
		cosA := (ux*vx + uy*vy + uz*vz) / (ul * vl)
		cosA = max(-1.0, min(1.0, cosA))
		return math.Acos(cosA)
	}
	return [3]float64{
		angleAt(a, b, c),
		angleAt(b, c, a),
		angleAt(c, a, b),
	}
}
