package author

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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

	seamUVMatchEpsilon    = 1e-4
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
	FillTriangles         int         `json:"fillTriangles"`
	FlippedFaces          int         `json:"flippedFaces"`
	HardEdgesSplit        int         `json:"hardEdgesSplit"`
}

func (o *SeamRepairOptions) normalize() error {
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
type seamMesh struct {
	positions    []math3d.Vec3
	normals      []math3d.Vec3
	uvs          []math3d.Vec2
	uv2s         []math3d.Vec2
	colors       []core.Color
	linearColors []math3d.Vec4
	tangents     []math3d.Vec4
	vertexColors []math3d.Vec4
	skin         *scenemodel.PartSkin
	tris         [][3]uint32
}

func newSeamMesh(m render3d.Mesh, vertexColors []math3d.Vec4, skin *scenemodel.PartSkin) seamMesh {
	n := len(m.Positions)
	sm := seamMesh{
		positions: slices.Clone(m.Positions),
	}
	if len(m.Normals) == n {
		sm.normals = slices.Clone(m.Normals)
	}
	if len(m.UVs) == n {
		sm.uvs = slices.Clone(m.UVs)
	}
	if len(m.UV2s) == n {
		sm.uv2s = slices.Clone(m.UV2s)
	}
	if len(m.Colors) == n {
		sm.colors = slices.Clone(m.Colors)
	}
	if len(m.LinearColors) == n {
		sm.linearColors = slices.Clone(m.LinearColors)
	}
	if len(m.Tangents) == n {
		sm.tangents = slices.Clone(m.Tangents)
	}
	if len(vertexColors) == n {
		sm.vertexColors = slices.Clone(vertexColors)
	}
	if skin != nil && len(skin.Joints) == n && len(skin.Weights) == n {
		sm.skin = &scenemodel.PartSkin{
			Joints:  slices.Clone(skin.Joints),
			Weights: slices.Clone(skin.Weights),
		}
	}

	if len(m.Indices) >= 3 {
		nt := len(m.Indices) / 3
		sm.tris = make([][3]uint32, nt)
		for i := range nt {
			sm.tris[i] = [3]uint32{m.Indices[3*i], m.Indices[3*i+1], m.Indices[3*i+2]}
		}
	} else if n >= 3 {
		nt := n / 3
		sm.tris = make([][3]uint32, nt)
		for i := range nt {
			sm.tris[i] = [3]uint32{uint32(3 * i), uint32(3*i + 1), uint32(3*i + 2)}
		}
	}
	return sm
}

func (sm *seamMesh) toMesh() (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	indices := make([]uint32, len(sm.tris)*3)
	for i, t := range sm.tris {
		indices[3*i] = t[0]
		indices[3*i+1] = t[1]
		indices[3*i+2] = t[2]
	}
	m := render3d.Mesh{
		Positions:    sm.positions,
		Normals:      sm.normals,
		UVs:          sm.uvs,
		UV2s:         sm.uv2s,
		Colors:       sm.colors,
		LinearColors: sm.linearColors,
		Tangents:     sm.tangents,
		Indices:      indices,
	}
	return m, sm.vertexColors, sm.skin
}

func (sm *seamMesh) cloneVertex(idx uint32) uint32 {
	out := uint32(len(sm.positions))
	sm.positions = append(sm.positions, sm.positions[idx])
	if len(sm.normals) > 0 {
		sm.normals = append(sm.normals, sm.normals[idx])
	}
	if len(sm.uvs) > 0 {
		sm.uvs = append(sm.uvs, sm.uvs[idx])
	}
	if len(sm.uv2s) > 0 {
		sm.uv2s = append(sm.uv2s, sm.uv2s[idx])
	}
	if len(sm.colors) > 0 {
		sm.colors = append(sm.colors, sm.colors[idx])
	}
	if len(sm.linearColors) > 0 {
		sm.linearColors = append(sm.linearColors, sm.linearColors[idx])
	}
	if len(sm.tangents) > 0 {
		sm.tangents = append(sm.tangents, sm.tangents[idx])
	}
	if len(sm.vertexColors) > 0 {
		sm.vertexColors = append(sm.vertexColors, sm.vertexColors[idx])
	}
	if sm.skin != nil {
		sm.skin.Joints = append(sm.skin.Joints, sm.skin.Joints[idx])
		sm.skin.Weights = append(sm.skin.Weights, sm.skin.Weights[idx])
	}
	return out
}

func (sm *seamMesh) appendAveragedVertex(loop []uint32, fallbackNormal math3d.Vec3) uint32 {
	k := float64(len(loop))
	var px, py, pz float64
	for _, v := range loop {
		p := sm.positions[v]
		px += float64(p.X)
		py += float64(p.Y)
		pz += float64(p.Z)
	}
	out := uint32(len(sm.positions))
	sm.positions = append(sm.positions, math3d.Vec3{
		X: float32(px / k),
		Y: float32(py / k),
		Z: float32(pz / k),
	})

	if len(sm.normals) > 0 {
		var nx, ny, nz float64
		for _, v := range loop {
			n := sm.normals[v]
			nx += float64(n.X)
			ny += float64(n.Y)
			nz += float64(n.Z)
		}
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)})
		} else {
			sm.normals = append(sm.normals, fallbackNormal)
		}
	}
	if len(sm.uvs) > 0 {
		var u, v float64
		for _, idx := range loop {
			u += float64(sm.uvs[idx].X)
			v += float64(sm.uvs[idx].Y)
		}
		sm.uvs = append(sm.uvs, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}
	if len(sm.uv2s) > 0 {
		var u, v float64
		for _, idx := range loop {
			u += float64(sm.uv2s[idx].X)
			v += float64(sm.uv2s[idx].Y)
		}
		sm.uv2s = append(sm.uv2s, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}
	if len(sm.colors) > 0 {
		var r, g, b, a float64
		for _, idx := range loop {
			c := uint32(sm.colors[idx])
			r += float64((c >> 24) & 0xff)
			g += float64((c >> 16) & 0xff)
			b += float64((c >> 8) & 0xff)
			a += float64(c & 0xff)
		}
		packed := (uint32(math.Round(r/k)) << 24) |
			(uint32(math.Round(g/k)) << 16) |
			(uint32(math.Round(b/k)) << 8) |
			uint32(math.Round(a/k))
		sm.colors = append(sm.colors, core.Color(packed))
	}
	if len(sm.linearColors) > 0 {
		var x, y, z, w float64
		for _, idx := range loop {
			c := sm.linearColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.linearColors = append(sm.linearColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if len(sm.tangents) > 0 {
		var x, y, z, w float64
		for _, idx := range loop {
			t := sm.tangents[idx]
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
			sm.tangents = append(sm.tangents, math3d.Vec4{X: float32(x / l), Y: float32(y / l), Z: float32(z / l), W: sign})
		} else {
			sm.tangents = append(sm.tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: sign})
		}
	}
	if len(sm.vertexColors) > 0 {
		var x, y, z, w float64
		for _, idx := range loop {
			c := sm.vertexColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.vertexColors = append(sm.vertexColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if sm.skin != nil {
		sm.skin.Joints = append(sm.skin.Joints, sm.skin.Joints[loop[0]])
		sm.skin.Weights = append(sm.skin.Weights, sm.skin.Weights[loop[0]])
	}
	return out
}

func (sm *seamMesh) remapVertices(keepOrder []uint32) {
	newN := len(keepOrder)
	pos := make([]math3d.Vec3, newN)
	for i, old := range keepOrder {
		pos[i] = sm.positions[old]
	}
	sm.positions = pos

	if len(sm.normals) > 0 {
		dst := make([]math3d.Vec3, newN)
		for i, old := range keepOrder {
			dst[i] = sm.normals[old]
		}
		sm.normals = dst
	}
	if len(sm.uvs) > 0 {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = sm.uvs[old]
		}
		sm.uvs = dst
	}
	if len(sm.uv2s) > 0 {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = sm.uv2s[old]
		}
		sm.uv2s = dst
	}
	if len(sm.colors) > 0 {
		dst := make([]core.Color, newN)
		for i, old := range keepOrder {
			dst[i] = sm.colors[old]
		}
		sm.colors = dst
	}
	if len(sm.linearColors) > 0 {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = sm.linearColors[old]
		}
		sm.linearColors = dst
	}
	if len(sm.tangents) > 0 {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = sm.tangents[old]
		}
		sm.tangents = dst
	}
	if len(sm.vertexColors) > 0 {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = sm.vertexColors[old]
		}
		sm.vertexColors = dst
	}
	if sm.skin != nil {
		joints := make([][4]uint16, newN)
		weights := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			joints[i] = sm.skin.Joints[old]
			weights[i] = sm.skin.Weights[old]
		}
		sm.skin.Joints = joints
		sm.skin.Weights = weights
	}
}

// RepairMeshSeams runs the configured seam-repair, hole-fill, winding and weighted-normal passes on a single mesh.
func RepairMeshSeams(m render3d.Mesh, opts SeamRepairOptions) (render3d.Mesh, SeamRepairReport, error) {
	if err := opts.normalize(); err != nil {
		return render3d.Mesh{}, SeamRepairReport{}, err
	}
	sm := newSeamMesh(m, nil, nil)
	rep := repairSeamMesh(&sm, opts)
	rep.Parts = 1
	out, _, _ := sm.toMesh()
	return out, rep, nil
}

// RepairBuiltSeams runs the configured seam-repair passes on every visible drawable part of b in place.
func RepairBuiltSeams(b *scenemodel.Built, opts SeamRepairOptions) (SeamRepairReport, error) {
	if b == nil {
		return SeamRepairReport{}, errors.New("seam: nil built scene")
	}
	if err := opts.normalize(); err != nil {
		return SeamRepairReport{}, err
	}
	var total SeamRepairReport
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !uvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := newSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep := repairSeamMesh(&sm, opts)
			p.Mesh, p.VertexColors, p.Skin = sm.toMesh()

			total.Parts++
			total.Before.Vertices += rep.Before.Vertices
			total.Before.Triangles += rep.Before.Triangles
			total.Before.BoundaryEdges += rep.Before.BoundaryEdges
			total.Before.NonManifoldEdges += rep.Before.NonManifoldEdges
			total.After.Vertices += rep.After.Vertices
			total.After.Triangles += rep.After.Triangles
			total.After.BoundaryEdges += rep.After.BoundaryEdges
			total.After.NonManifoldEdges += rep.After.NonManifoldEdges
			total.WeldedVertices += rep.WeldedVertices
			total.DegenerateRemoved += rep.DegenerateRemoved
			total.DuplicateFacesRemoved += rep.DuplicateFacesRemoved
			total.LooseVerticesRemoved += rep.LooseVerticesRemoved
			total.HolesFilled += rep.HolesFilled
			total.FillTriangles += rep.FillTriangles
			total.FlippedFaces += rep.FlippedFaces
			total.HardEdgesSplit += rep.HardEdgesSplit
		}
	}
	return total, nil
}

func repairSeamMesh(sm *seamMesh, opts SeamRepairOptions) SeamRepairReport {
	var rep SeamRepairReport
	rep.Before = measureSeamMetrics(sm)

	if opts.Weld {
		welded, collapsed := weldSeamVertices(sm, opts.WeldEpsilon, opts.KeepUVSeams)
		rep.WeldedVertices += welded
		rep.DegenerateRemoved += collapsed
	}

	if opts.Clean {
		degen, dup, loose := cleanSeamMesh(sm, opts.CleanAreaEps)
		rep.DegenerateRemoved += degen
		rep.DuplicateFacesRemoved += dup
		rep.LooseVerticesRemoved += loose
	}

	// Track original orientations across winding passes so FlippedFaces reflects net flips of pre-existing faces.
	preWindingTris := slices.Clone(sm.tris)
	preWindingCount := len(preWindingTris)

	if opts.RecalcNormals && opts.FillHoles {
		// Propagate consistent winding before hole fill so boundary loops have coherent orientation.
		propagateWinding(sm)
	}

	if opts.FillHoles {
		holes, fills := fillSeamHoles(sm, opts.MaxHoleEdges)
		rep.HolesFilled += holes
		rep.FillTriangles += fills
	}

	if opts.RecalcNormals {
		if !opts.FillHoles {
			propagateWinding(sm)
		} else {
			// Re-verify winding consistency including newly added fill triangles.
			propagateWinding(sm)
		}
		ensureOutwardClosedShells(sm)
		for i := range preWindingCount {
			if i < len(sm.tris) && !sameTriWinding(preWindingTris[i], sm.tris[i]) {
				rep.FlippedFaces++
			}
		}
		if !opts.WeightedNormals {
			recomputeSmoothNormals(sm)
		}
	}

	if opts.WeightedNormals {
		rep.HardEdgesSplit += computeWeightedNormals(sm, opts.HardAngleDeg, opts.WeightMode, opts.WeightPower)
	}

	// Refresh or drop tangents if normals were rebuilt so tangent buffers stay consistent.
	if (opts.RecalcNormals || opts.WeightedNormals) && len(sm.tangents) > 0 {
		if len(sm.uvs) == len(sm.positions) && len(sm.normals) == len(sm.positions) {
			tmp, _, _ := sm.toMesh()
			if err := generateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.positions) {
				sm.tangents = tmp.Tangents
			} else {
				sm.tangents = nil
			}
		} else {
			sm.tangents = nil
		}
	}

	rep.After = measureSeamMetrics(sm)
	return rep
}

func measureSeamMetrics(sm *seamMesh) SeamMetrics {
	boundary, nonManifold := countEdges(sm.tris)
	return SeamMetrics{
		Vertices:         len(sm.positions),
		Triangles:        len(sm.tris),
		BoundaryEdges:    boundary,
		NonManifoldEdges: nonManifold,
	}
}

func u32EdgeKey(a, b uint32) [2]uint32 {
	if a < b {
		return [2]uint32{a, b}
	}
	return [2]uint32{b, a}
}

func countEdges(tris [][3]uint32) (boundary, nonManifold int) {
	counts := make(map[[2]uint32]int, len(tris)*3/2)
	for _, t := range tris {
		counts[u32EdgeKey(t[0], t[1])]++
		counts[u32EdgeKey(t[1], t[2])]++
		counts[u32EdgeKey(t[2], t[0])]++
	}
	for _, c := range counts {
		switch {
		case c == 1:
			boundary++
		case c > 2:
			nonManifold++
		}
	}
	return boundary, nonManifold
}

func canonFloat32Bits(v float32) int64 {
	if v == 0 {
		return 0
	}
	return int64(math.Float32bits(v))
}

func vec3DistSq64(a, b math3d.Vec3) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	return dx*dx + dy*dy + dz*dz
}

func vec2DistSq64(a, b math3d.Vec2) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	return dx*dx + dy*dy
}

// weldSeamVertices merges vertices within eps using spatial hashing while optionally preserving UV seams.
func weldSeamVertices(sm *seamMesh, eps float64, keepUVSeams bool) (welded, collapsedTris int) {
	n := len(sm.positions)
	if n == 0 {
		return 0, 0
	}
	epsSq := eps * eps
	uvEpsSq := seamUVMatchEpsilon * seamUVMatchEpsilon
	hasUV := keepUVSeams && len(sm.uvs) == n
	hasUV2 := keepUVSeams && len(sm.uv2s) == n

	cellOf := func(p math3d.Vec3) [3]int64 {
		if eps <= 0 {
			return [3]int64{canonFloat32Bits(p.X), canonFloat32Bits(p.Y), canonFloat32Bits(p.Z)}
		}
		return [3]int64{
			int64(math.Floor(float64(p.X) / eps)),
			int64(math.Floor(float64(p.Y) / eps)),
			int64(math.Floor(float64(p.Z) / eps)),
		}
	}

	grid := make(map[[3]int64][]uint32, n)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)

	for i := range n {
		p := sm.positions[i]
		c := cellOf(p)
		best := -1
		if eps <= 0 {
			for _, outIdx := range grid[c] {
				srcIdx := keepOrder[outIdx]
				if hasUV && vec2DistSq64(sm.uvs[srcIdx], sm.uvs[i]) > uvEpsSq {
					continue
				}
				if hasUV2 && vec2DistSq64(sm.uv2s[srcIdx], sm.uv2s[i]) > uvEpsSq {
					continue
				}
				if best < 0 || int(outIdx) < best {
					best = int(outIdx)
				}
			}
		} else {
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						for _, outIdx := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
							if best >= 0 && int(outIdx) >= best {
								continue
							}
							srcIdx := keepOrder[outIdx]
							if vec3DistSq64(sm.positions[srcIdx], p) > epsSq {
								continue
							}
							if hasUV && vec2DistSq64(sm.uvs[srcIdx], sm.uvs[i]) > uvEpsSq {
								continue
							}
							if hasUV2 && vec2DistSq64(sm.uv2s[srcIdx], sm.uv2s[i]) > uvEpsSq {
								continue
							}
							best = int(outIdx)
						}
					}
				}
			}
		}
		if best >= 0 {
			remap[i] = uint32(best)
			welded++
			continue
		}
		outIdx := uint32(len(keepOrder))
		remap[i] = outIdx
		keepOrder = append(keepOrder, uint32(i))
		grid[c] = append(grid[c], outIdx)
	}

	if welded == 0 {
		return 0, 0
	}

	sm.remapVertices(keepOrder)
	keptTris := make([][3]uint32, 0, len(sm.tris))
	for _, t := range sm.tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			collapsedTris++
			continue
		}
		a, b, c := remap[t[0]], remap[t[1]], remap[t[2]]
		if a == b || b == c || c == a {
			collapsedTris++
			continue
		}
		keptTris = append(keptTris, [3]uint32{a, b, c})
	}
	sm.tris = keptTris
	return welded, collapsedTris
}

func triArea64(a, b, c math3d.Vec3) float64 {
	ux, uy, uz := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
	vx, vy, vz := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func triNormal64(a, b, c math3d.Vec3) ([3]float64, float64) {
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

func sortedTriKey(t [3]uint32) [3]uint32 {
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

// cleanSeamMesh removes degenerate/sliver triangles, duplicate faces and unreferenced loose vertices.
func cleanSeamMesh(sm *seamMesh, areaEps float64) (degen, dup, loose int) {
	n := uint32(len(sm.positions))
	seen := make(map[[3]uint32]struct{}, len(sm.tris))
	kept := make([][3]uint32, 0, len(sm.tris))
	for _, t := range sm.tris {
		if t[0] >= n || t[1] >= n || t[2] >= n || t[0] == t[1] || t[1] == t[2] || t[2] == t[0] {
			degen++
			continue
		}
		area := triArea64(sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]])
		if math.IsNaN(area) || math.IsInf(area, 0) || area < areaEps {
			degen++
			continue
		}
		key := sortedTriKey(t)
		if _, exists := seen[key]; exists {
			dup++
			continue
		}
		seen[key] = struct{}{}
		kept = append(kept, t)
	}
	sm.tris = kept

	// Compact unreferenced loose vertices.
	used := make([]bool, len(sm.positions))
	for _, t := range sm.tris {
		used[t[0]] = true
		used[t[1]] = true
		used[t[2]] = true
	}
	remap := make([]uint32, len(sm.positions))
	keepOrder := make([]uint32, 0, len(sm.positions))
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keepOrder))
			keepOrder = append(keepOrder, uint32(i))
		} else {
			loose++
		}
	}
	if loose > 0 {
		sm.remapVertices(keepOrder)
		for i, t := range sm.tris {
			sm.tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
		}
	}
	return degen, dup, loose
}

// buildPositionIDs groups vertices that share the same 3D position within seamPosGroupTolerance.
func buildPositionIDs(positions []math3d.Vec3) []uint32 {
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
						if vec3DistSq64(reps[pid], p) <= tolSq {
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

func triHasDirectedPosEdge(t [3]uint32, posID []uint32, pa, pb uint32) bool {
	for k := range 3 {
		if posID[t[k]] == pa && posID[t[(k+1)%3]] == pb {
			return true
		}
	}
	return false
}

func sameTriWinding(a, b [3]uint32) bool {
	for k := range 3 {
		if b[k] == a[0] {
			return b[(k+1)%3] == a[1]
		}
	}
	return false
}

// propagateWinding makes every connected shell consistently oriented across manifold position-edges via BFS.
func propagateWinding(sm *seamMesh) {
	if len(sm.tris) == 0 {
		return
	}
	posID := buildPositionIDs(sm.positions)
	edgeToTris := make(map[[2]uint32][]int, len(sm.tris)*3/2)
	for ti, t := range sm.tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa == pb {
				continue
			}
			e := u32EdgeKey(pa, pb)
			edgeToTris[e] = append(edgeToTris[e], ti)
		}
	}

	visited := make([]bool, len(sm.tris))
	queue := make([]int, 0, len(sm.tris))
	for seed := range sm.tris {
		if visited[seed] {
			continue
		}
		visited[seed] = true
		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			ti := queue[0]
			queue = queue[1:]
			t := sm.tris[ti]
			for k := range 3 {
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa == pb {
					continue
				}
				ns := edgeToTris[u32EdgeKey(pa, pb)]
				if len(ns) != 2 {
					continue
				}
				for _, oi := range ns {
					if oi == ti || visited[oi] {
						continue
					}
					if triHasDirectedPosEdge(sm.tris[oi], posID, pa, pb) {
						sm.tris[oi][1], sm.tris[oi][2] = sm.tris[oi][2], sm.tris[oi][1]
					}
					visited[oi] = true
					queue = append(queue, oi)
				}
			}
		}
	}
}

// ensureOutwardClosedShells checks each connected shell; if closed and signed volume < 0, flips all its triangles.
func ensureOutwardClosedShells(sm *seamMesh) {
	if len(sm.tris) == 0 {
		return
	}
	posID := buildPositionIDs(sm.positions)
	edgeToTris := make(map[[2]uint32][]int, len(sm.tris)*3/2)
	for ti, t := range sm.tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa == pb {
				continue
			}
			e := u32EdgeKey(pa, pb)
			edgeToTris[e] = append(edgeToTris[e], ti)
		}
	}

	comp := make([]int, len(sm.tris))
	for i := range comp {
		comp[i] = -1
	}
	var shells [][]int
	queue := make([]int, 0, len(sm.tris))
	for seed := range sm.tris {
		if comp[seed] >= 0 {
			continue
		}
		id := len(shells)
		comp[seed] = id
		shell := []int{seed}
		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			ti := queue[0]
			queue = queue[1:]
			t := sm.tris[ti]
			for k := range 3 {
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa == pb {
					continue
				}
				for _, oi := range edgeToTris[u32EdgeKey(pa, pb)] {
					if comp[oi] >= 0 {
						continue
					}
					comp[oi] = id
					shell = append(shell, oi)
					queue = append(queue, oi)
				}
			}
		}
		shells = append(shells, shell)
	}

	for _, shell := range shells {
		edgeCounts := make(map[[2]uint32]int, len(shell)*3/2)
		var cx, cy, cz float64
		for _, ti := range shell {
			t := sm.tris[ti]
			for k := range 3 {
				p := sm.positions[t[k]]
				cx += float64(p.X)
				cy += float64(p.Y)
				cz += float64(p.Z)
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa != pb {
					edgeCounts[u32EdgeKey(pa, pb)]++
				}
			}
		}
		closed := len(edgeCounts) > 0
		for _, c := range edgeCounts {
			if c != 2 {
				closed = false
				break
			}
		}
		if !closed {
			continue
		}
		inv := 1.0 / float64(len(shell)*3)
		cx *= inv
		cy *= inv
		cz *= inv

		var vol6 float64
		for _, ti := range shell {
			t := sm.tris[ti]
			p0, p1, p2 := sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]]
			ax, ay, az := float64(p0.X)-cx, float64(p0.Y)-cy, float64(p0.Z)-cz
			bx, by, bz := float64(p1.X)-cx, float64(p1.Y)-cy, float64(p1.Z)-cz
			dx, dy, dz := float64(p2.X)-cx, float64(p2.Y)-cy, float64(p2.Z)-cz
			vol6 += ax*(by*dz-bz*dy) + ay*(bz*dx-bx*dz) + az*(bx*dy-by*dx)
		}
		if vol6 < -1e-12 {
			for _, ti := range shell {
				sm.tris[ti][1], sm.tris[ti][2] = sm.tris[ti][2], sm.tris[ti][1]
			}
		}
	}
}

// fillSeamHoles detects open boundary edge loops up to maxHoleEdges and caps them via ear-clipping or centroid fan.
func fillSeamHoles(sm *seamMesh, maxHoleEdges int) (holesFilled, fillTris int) {
	if len(sm.tris) == 0 || maxHoleEdges < 3 {
		return 0, 0
	}

	edgeCount := make(map[[2]uint32]int, len(sm.tris)*3/2)
	existingTris := make(map[[3]uint32]struct{}, len(sm.tris))
	for _, t := range sm.tris {
		existingTris[sortedTriKey(t)] = struct{}{}
		edgeCount[u32EdgeKey(t[0], t[1])]++
		edgeCount[u32EdgeKey(t[1], t[2])]++
		edgeCount[u32EdgeKey(t[2], t[0])]++
	}

	// Collect directed hole boundary edges (opposite direction to bordering triangle edge).
	outgoing := make(map[uint32][]uint32)
	for _, t := range sm.tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if edgeCount[u32EdgeKey(a, b)] == 1 {
				outgoing[b] = append(outgoing[b], a)
			}
		}
	}
	if len(outgoing) == 0 {
		return 0, 0
	}

	starts := make([]uint32, 0, len(outgoing))
	for u := range outgoing {
		slices.Sort(outgoing[u])
		starts = append(starts, u)
	}
	slices.Sort(starts)

	usedEdge := make(map[[2]uint32]bool)
	var loops [][]uint32

	for _, start := range starts {
		for _, firstNext := range outgoing[start] {
			if usedEdge[[2]uint32{start, firstNext}] {
				continue
			}
			loop := []uint32{start}
			inLoop := map[uint32]int{start: 0}
			usedEdge[[2]uint32{start, firstNext}] = true
			curr := firstNext
			closed := false
			for len(loop) <= maxHoleEdges+1 {
				if curr == start {
					closed = true
					break
				}
				if _, seen := inLoop[curr]; seen {
					// Pinch / figure-8 loop; stop walking.
					break
				}
				inLoop[curr] = len(loop)
				loop = append(loop, curr)

				nxt := uint32(0)
				found := false
				for _, cand := range outgoing[curr] {
					if !usedEdge[[2]uint32{curr, cand}] {
						nxt = cand
						found = true
						break
					}
				}
				if !found {
					break
				}
				usedEdge[[2]uint32{curr, nxt}] = true
				curr = nxt
			}
			if closed && len(loop) >= 3 && len(loop) <= maxHoleEdges {
				loops = append(loops, loop)
			}
		}
	}

	for _, loop := range loops {
		newTris, ok := earClipLoop(sm.positions, loop, existingTris)
		if !ok {
			// Skip if capping a 3-edge loop would duplicate an existing face (single-triangle open sheet).
			if len(loop) == 3 {
				if _, dup := existingTris[sortedTriKey([3]uint32{loop[0], loop[1], loop[2]})]; dup {
					continue
				}
			}
			// Fallback: centroid fan.
			nvec := loopNewellNormal(sm.positions, loop)
			fallbackNorm := math3d.Vec3{X: float32(nvec[0]), Y: float32(nvec[1]), Z: float32(nvec[2])}
			if fallbackNorm.X*fallbackNorm.X+fallbackNorm.Y*fallbackNorm.Y+fallbackNorm.Z*fallbackNorm.Z < 1e-12 {
				fallbackNorm = math3d.Vec3{Y: 1}
			}
			centerIdx := sm.appendAveragedVertex(loop, fallbackNorm)
			newTris = make([][3]uint32, 0, len(loop))
			for i := range loop {
				a := loop[i]
				b := loop[(i+1)%len(loop)]
				newTris = append(newTris, [3]uint32{a, b, centerIdx})
			}
		}
		if len(newTris) == 0 {
			continue
		}
		for _, t := range newTris {
			sm.tris = append(sm.tris, t)
			existingTris[sortedTriKey(t)] = struct{}{}
		}
		holesFilled++
		fillTris += len(newTris)
	}
	return holesFilled, fillTris
}

func loopNewellNormal(positions []math3d.Vec3, loop []uint32) [3]float64 {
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

func earClipLoop(positions []math3d.Vec3, loop []uint32, existingTris map[[3]uint32]struct{}) ([][3]uint32, bool) {
	k := len(loop)
	if k < 3 {
		return nil, false
	}
	if k == 3 {
		tri := [3]uint32{loop[0], loop[1], loop[2]}
		if _, dup := existingTris[sortedTriKey(tri)]; dup {
			return nil, false
		}
		return [][3]uint32{tri}, true
	}

	normal := loopNewellNormal(positions, loop)
	if normal == ([3]float64{}) {
		return nil, false
	}

	// Build orthonormal basis (uAxis, vAxis) on the Newell plane.
	ref := [3]float64{1, 0, 0}
	if math.Abs(normal[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	uAxis := cross64(normal, ref)
	uLen := math.Sqrt(dot64(uAxis, uAxis))
	if uLen <= 1e-12 {
		return nil, false
	}
	uAxis = [3]float64{uAxis[0] / uLen, uAxis[1] / uLen, uAxis[2] / uLen}
	vAxis := cross64(normal, uAxis)

	pts2D := make([][2]float64, k)
	for i, vi := range loop {
		p := positions[vi]
		v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		pts2D[i] = [2]float64{dot64(v, uAxis), dot64(v, vAxis)}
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
			if _, dup := existingTris[sortedTriKey(tri)]; dup {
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
	if _, dup := existingTris[sortedTriKey(lastTri)]; dup {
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

func cross64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dot64(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

// recomputeSmoothNormals computes area-weighted smooth vertex normals without splitting edges.
func recomputeSmoothNormals(sm *seamMesh) {
	n := len(sm.positions)
	acc := make([][3]float64, n)
	for _, t := range sm.tris {
		fn, area := triNormal64(sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]])
		if area <= 0 {
			continue
		}
		for _, vi := range t {
			acc[vi][0] += fn[0] * area
			acc[vi][1] += fn[1] * area
			acc[vi][2] += fn[2] * area
		}
	}
	sm.normals = make([]math3d.Vec3, n)
	for i, a := range acc {
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > 1e-12 {
			sm.normals[i] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		} else {
			sm.normals[i] = math3d.Vec3{Y: 1}
		}
	}
}

func triCornerAngles64(a, b, c math3d.Vec3) [3]float64 {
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

// computeWeightedNormals computes Blender-style face-weighted vertex normals with sharp-edge splitting above hardAngleDeg.
func computeWeightedNormals(sm *seamMesh, hardAngleDeg float64, mode SeamWeightMode, power float64) (hardEdgesSplit int) {
	nt := len(sm.tris)
	if nt == 0 {
		return 0
	}

	faceNorm := make([][3]float64, nt)
	faceArea := make([]float64, nt)
	faceAngles := make([][3]float64, nt)
	for ti, t := range sm.tris {
		a, b, c := sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]]
		faceNorm[ti], faceArea[ti] = triNormal64(a, b, c)
		faceAngles[ti] = triCornerAngles64(a, b, c)
	}

	posID := buildPositionIDs(sm.positions)
	edgeToTris := make(map[[2]uint32][]int, nt*3/2)
	posToCorners := make(map[uint32][]struct {
		tri    int
		corner int
	}, len(sm.positions))

	for ti, t := range sm.tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			posToCorners[pa] = append(posToCorners[pa], struct {
				tri    int
				corner int
			}{tri: ti, corner: k})
			if pa != pb {
				e := u32EdgeKey(pa, pb)
				edgeToTris[e] = append(edgeToTris[e], ti)
			}
		}
	}

	// Identify sharp edges where dihedral angle exceeds hardAngleDeg (with 1e-6 cosine tolerance so exact threshold stays smooth).
	cosThresh := math.Cos(hardAngleDeg * math.Pi / 180.0)
	sharpEdges := make(map[[2]uint32]bool)
	for e, ts := range edgeToTris {
		if len(ts) != 2 {
			sharpEdges[e] = true
			continue
		}
		d := dot64(faceNorm[ts[0]], faceNorm[ts[1]])
		if d < cosThresh-1e-6 {
			sharpEdges[e] = true
			hardEdgesSplit++
		}
	}

	// Build per-triangle-corner smoothing group IDs and weighted normals.
	cornerGroup := make([][3]int, nt)
	cornerNormal := make([][3]math3d.Vec3, nt)
	nextGroupID := 1

	posKeys := make([]uint32, 0, len(posToCorners))
	for pid := range posToCorners {
		posKeys = append(posKeys, pid)
	}
	slices.Sort(posKeys)

	for _, pid := range posKeys {
		refs := posToCorners[pid]
		// Map triangle -> corner index at this pid for fast lookup.
		triSet := make(map[int]int, len(refs))
		triList := make([]int, 0, len(refs))
		for _, r := range refs {
			if _, exists := triSet[r.tri]; !exists {
				triSet[r.tri] = r.corner
				triList = append(triList, r.tri)
			}
		}
		slices.Sort(triList)

		visited := make(map[int]bool, len(triList))
		queue := make([]int, 0, len(triList))
		for _, seed := range triList {
			if visited[seed] {
				continue
			}
			gid := nextGroupID
			nextGroupID++
			visited[seed] = true
			queue = append(queue[:0], seed)
			groupTris := []int{seed}

			for len(queue) > 0 {
				ti := queue[0]
				queue = queue[1:]
				t := sm.tris[ti]
				for k := range 3 {
					pa, pb := posID[t[k]], posID[t[(k+1)%3]]
					if pa != pid && pb != pid {
						continue
					}
					if pa == pb {
						continue
					}
					e := u32EdgeKey(pa, pb)
					if sharpEdges[e] {
						continue
					}
					for _, oi := range edgeToTris[e] {
						if oi == ti || visited[oi] {
							continue
						}
						if _, ok := triSet[oi]; ok {
							visited[oi] = true
							queue = append(queue, oi)
							groupTris = append(groupTris, oi)
						}
					}
				}
			}

			// Compute weighted normal for this smoothing group.
			var acc [3]float64
			for _, ti := range groupTris {
				corner := triSet[ti]
				var w float64
				switch mode {
				case SeamWeightArea:
					w = faceArea[ti]
				case SeamWeightAngle:
					w = faceAngles[ti][corner]
				case SeamWeightCombined:
					w = faceArea[ti] * faceAngles[ti][corner]
				}
				if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
					w = 1e-12
				}
				if power != 1.0 {
					w = math.Pow(w, power)
				}
				fn := faceNorm[ti]
				acc[0] += w * fn[0]
				acc[1] += w * fn[1]
				acc[2] += w * fn[2]
			}
			var nvec math3d.Vec3
			if l := math.Sqrt(acc[0]*acc[0] + acc[1]*acc[1] + acc[2]*acc[2]); l > 1e-12 {
				nvec = math3d.Vec3{X: float32(acc[0] / l), Y: float32(acc[1] / l), Z: float32(acc[2] / l)}
			} else {
				fn := faceNorm[groupTris[0]]
				nvec = math3d.Vec3{X: float32(fn[0]), Y: float32(fn[1]), Z: float32(fn[2])}
				if nvec.X*nvec.X+nvec.Y*nvec.Y+nvec.Z*nvec.Z < 1e-12 {
					nvec = math3d.Vec3{Y: 1}
				}
			}
			for _, ti := range groupTris {
				corner := triSet[ti]
				cornerGroup[ti][corner] = gid
				cornerNormal[ti][corner] = nvec
			}
		}
	}

	// Ensure normals slice exists before splitting.
	if len(sm.normals) != len(sm.positions) {
		sm.normals = make([]math3d.Vec3, len(sm.positions))
		for i := range sm.normals {
			sm.normals[i] = math3d.Vec3{Y: 1}
		}
	}

	// Split any original vertex referenced by multiple smoothing groups.
	origN := len(sm.positions)
	vertFirstGroup := make([]int, origN)
	vertSplits := make([]map[int]uint32, origN)

	for ti := range sm.tris {
		for k := range 3 {
			v := sm.tris[ti][k]
			gid := cornerGroup[ti][k]
			nvec := cornerNormal[ti][k]
			if gid == 0 {
				continue
			}
			if vertFirstGroup[v] == 0 {
				vertFirstGroup[v] = gid
				sm.normals[v] = nvec
				continue
			}
			if vertFirstGroup[v] == gid {
				continue
			}
			if vertSplits[v] == nil {
				vertSplits[v] = make(map[int]uint32)
			}
			nv, exists := vertSplits[v][gid]
			if !exists {
				nv = sm.cloneVertex(v)
				sm.normals[nv] = nvec
				vertSplits[v][gid] = nv
			}
			sm.tris[ti][k] = nv
		}
	}
	return hardEdgesSplit
}
