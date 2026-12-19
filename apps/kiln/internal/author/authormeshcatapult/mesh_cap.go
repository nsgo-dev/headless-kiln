package authormeshcatapult

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mcapMethodFan     = "fan"
	mcapMethodEarclip = "earclip"
	mcapWeldScale     = 1e5
	mcapEps           = 1e-12
)

// MeshCapOptions configures CapMeshBuilt and CapMeshGLB
// (Blender Mesh -> Clean Up -> Fill Holes semantics).
type MeshCapOptions struct {
	// MaxSides limits which boundary loops are filled (default 0, must be >= 0):
	// 0 fills all closed boundary loops regardless of edge count;
	// > 0 fills only loops with at most MaxSides boundary edges.
	MaxSides int
	// Method selects the cap triangulation strategy: "fan" (default, inserts a
	// centroid vertex and emits N triangles) or "earclip" (triangulates on the
	// loop's Newell plane using only existing boundary vertices).
	Method string
	// Flip reverses the generated cap triangle winding and normals (default false).
	Flip bool
}

// DefaultMeshCapOptions returns the default Fill Holes options.
func DefaultMeshCapOptions() MeshCapOptions {
	return MeshCapOptions{
		MaxSides: 0,
		Method:   mcapMethodFan,
		Flip:     false,
	}
}

// MeshCapReport summarizes a CapMeshBuilt or CapMeshGLB run.
type MeshCapReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	LoopsFound          int        `json:"loopsFound"`
	LoopsCapped         int        `json:"loopsCapped"`
	LoopsSkipped        int        `json:"loopsSkipped"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	CapTrianglesAdded   int        `json:"capTrianglesAdded"`
	OpenEdgesBefore     int        `json:"openEdgesBefore"`
	OpenEdgesAfter      int        `json:"openEdgesAfter"`
	Method              string     `json:"method"`
	MaxSides            int        `json:"maxSides"`
	Flip                bool       `json:"flip"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func mcapNormalizeOptions(o *MeshCapOptions) error {
	if o.MaxSides < 0 {
		return fmt.Errorf("meshcap: max-sides must be >= 0, got %d", o.MaxSides)
	}
	method := strings.ToLower(strings.TrimSpace(o.Method))
	if method == "" {
		method = mcapMethodFan
	}
	switch method {
	case mcapMethodFan, mcapMethodEarclip:
		o.Method = method
	default:
		return fmt.Errorf("meshcap: method must be fan or earclip, got %q", o.Method)
	}
	return nil
}

type mcapPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mcapEdgeKey struct {
	u, v int
}

type mcapPartStats struct {
	loopsFound      int
	loopsCapped     int
	loopsSkipped    int
	trisBefore      int
	trisAfter       int
	capTrisAdded    int
	openEdgesBefore int
	openEdgesAfter  int
}

// CapMeshBuilt detects closed open boundary edge loops on all visible drawable
// parts in b and caps them in place with outward-oriented planar triangles and
// planar UVs while preserving existing primitives and materials.
func CapMeshBuilt(b *scenemodel.Built, opts MeshCapOptions) (MeshCapReport, error) {
	if b == nil {
		return MeshCapReport{}, errors.New("meshcap: nil built scene")
	}
	if err := mcapNormalizeOptions(&opts); err != nil {
		return MeshCapReport{}, err
	}

	rep := MeshCapReport{
		Method:   opts.Method,
		MaxSides: opts.MaxSides,
		Flip:     opts.Flip,
	}

	ident := math3d.Mat4Identity()
	var finalMin, finalMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mcapNodeVisible(d.Node) {
			continue
		}

		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}

			stats := mcapCapMeshInPlace(&p.Mesh, &p.VertexColors, p.Skin, opts)
			rep.PrimitivesProcessed++
			rep.LoopsFound += stats.loopsFound
			rep.LoopsCapped += stats.loopsCapped
			rep.LoopsSkipped += stats.loopsSkipped
			rep.TrianglesBefore += stats.trisBefore
			rep.TrianglesAfter += stats.trisAfter
			rep.CapTrianglesAdded += stats.capTrisAdded
			rep.OpenEdgesBefore += stats.openEdgesBefore
			rep.OpenEdgesAfter += stats.openEdgesAfter

			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if mcapIsFiniteVec3(wp) {
					mcapIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &finalMin, &finalMax, &hasBounds)
				}
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				mcapCapMeshInPlace(&lod.Mesh, nil, lod.Skin, opts)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = mcapCleanVec3_64(finalMin)
		rep.BoundsMax = mcapCleanVec3_64(finalMax)
	}
	return rep, nil
}

// CapMeshGLB loads inPath, caps closed open boundary edge loops to seal holes
// on all visible meshes, and writes the resulting GLB atomically to outPath.
func CapMeshGLB(inPath, outPath string, opts MeshCapOptions) (MeshCapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshCapReport{}, errors.New("meshcap: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshCapReport{}, errors.New("meshcap: output path is required")
	}
	if err := mcapNormalizeOptions(&opts); err != nil {
		return MeshCapReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshCapReport{}, fmt.Errorf("meshcap: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshCapReport{}, fmt.Errorf("meshcap: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshCapReport{}, fmt.Errorf("meshcap: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshCapReport{}, fmt.Errorf("meshcap: load %s: %s", inPath, d.Message)
			}
		}
		return MeshCapReport{}, fmt.Errorf("meshcap: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := CapMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshCapReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshCapReport{}, fmt.Errorf("meshcap: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCapReport{}, fmt.Errorf("meshcap: mkdir: %w", err)
	}
	if err := mcapWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCapReport{}, fmt.Errorf("meshcap: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Core boundary loop detection & capping ---

func mcapCapMeshInPlace(
	m *render3d.Mesh,
	partVColors *[]math3d.Vec4,
	skin *scenemodel.PartSkin,
	opts MeshCapOptions,
) mcapPartStats {
	origN := len(m.Positions)
	tris := mcapExtractTriangles(m)
	stats := mcapPartStats{
		trisBefore: len(tris),
		trisAfter:  len(tris),
	}
	if origN == 0 || len(tris) == 0 {
		return stats
	}

	// Step 1: Weld coincident vertex positions (1e-5) into spatial IDs.
	spatialIDs, spatialRepVert := mcapWeldPositions(m.Positions)

	// Step 2: Detect directed open boundary half-edges and chain closed loops.
	boundaryEdges := mcapCollectBoundaryEdges(tris, spatialIDs)
	stats.openEdgesBefore = len(boundaryEdges)
	stats.openEdgesAfter = len(boundaryEdges)
	if len(boundaryEdges) == 0 {
		return stats
	}

	loops := mcapExtractClosedLoops(boundaryEdges)
	stats.loopsFound = len(loops)
	if len(loops) == 0 {
		return stats
	}

	// Filter loops against opts.MaxSides.
	cappedLoops := make([][]int, 0, len(loops))
	for _, loop := range loops {
		if opts.MaxSides > 0 && len(loop) > opts.MaxSides {
			stats.loopsSkipped++
			continue
		}
		cappedLoops = append(cappedLoops, loop)
	}
	if len(cappedLoops) == 0 {
		return stats
	}

	// Step 3: Prepare output buffers preserving all original vertices and attributes.
	hasNormals := len(m.Normals) == origN
	hasUVs := len(m.UVs) == origN
	hasUV2s := len(m.UV2s) == origN
	hasColors := len(m.Colors) == origN
	hasLinearColors := len(m.LinearColors) == origN
	hasTangents := len(m.Tangents) == origN
	hasPartVColors := partVColors != nil && len(*partVColors) == origN
	hasSkin := skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN

	outPos := make([]math3d.Vec3, origN)
	copy(outPos, m.Positions)

	var outNorm []math3d.Vec3
	if hasNormals {
		outNorm = make([]math3d.Vec3, origN)
		copy(outNorm, m.Normals)
	} else {
		outNorm = mcapComputeFallbackNormals(m.Positions, tris)
	}

	outUVs := make([]math3d.Vec2, origN)
	if hasUVs {
		copy(outUVs, m.UVs)
	}

	var outUV2s []math3d.Vec2
	if hasUV2s {
		outUV2s = make([]math3d.Vec2, origN)
		copy(outUV2s, m.UV2s)
	}
	var outColors []core.Color
	if hasColors {
		outColors = make([]core.Color, origN)
		copy(outColors, m.Colors)
	}
	var outLinearColors []math3d.Vec4
	if hasLinearColors {
		outLinearColors = make([]math3d.Vec4, origN)
		copy(outLinearColors, m.LinearColors)
	}
	var outTangents []math3d.Vec4
	if hasTangents {
		outTangents = make([]math3d.Vec4, origN)
		copy(outTangents, m.Tangents)
	}
	var outPartVColors []math3d.Vec4
	if hasPartVColors {
		outPartVColors = make([]math3d.Vec4, origN)
		copy(outPartVColors, *partVColors)
	}
	var outJoints [][4]uint16
	var outWeights []math3d.Vec4
	if hasSkin {
		outJoints = make([][4]uint16, origN)
		outWeights = make([]math3d.Vec4, origN)
		copy(outJoints, skin.Joints)
		copy(outWeights, skin.Weights)
	}

	outIndices := make([]uint32, 0, len(tris)*3)
	for _, tri := range tris {
		outIndices = append(outIndices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}

	// Step 4: Emit cap geometry for each selected boundary loop.
	for _, boundaryLoop := range cappedLoops {
		n := len(boundaryLoop)
		if n < 3 {
			continue
		}

		// Reverse the boundary half-edge loop so each cap boundary edge runs v -> u,
		// pairing opposite to the existing mesh half-edge u -> v for manifold outward winding.
		capLoop := make([]int, n)
		for i := range n {
			capLoop[i] = boundaryLoop[n-1-i]
		}

		loopPos := make([][3]float64, n)
		loopPos32 := make([]math3d.Vec3, n)
		loopRep := make([]int, n)
		var cx, cy, cz float64
		for i, sid := range capLoop {
			rv := spatialRepVert[sid]
			loopRep[i] = rv
			p := m.Positions[rv]
			loopPos32[i] = p
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			loopPos[i] = [3]float64{px, py, pz}
			cx += px
			cy += py
			cz += pz
		}
		invN := 1.0 / float64(n)
		centroid := [3]float64{cx * invN, cy * invN, cz * invN}

		// Compute Newell plane normal and orthonormal 2D basis (uAxis, vAxis, normal).
		normal := mcapNewellNormal(loopPos, centroid)
		uAxis, vAxis := mcapPlaneBasis(normal)

		// Project loop vertices onto the Newell plane for 2D triangulation and planar UVs.
		pts2D := make([][2]float64, n)
		minU, maxU := math.Inf(1), math.Inf(-1)
		minV, maxV := math.Inf(1), math.Inf(-1)
		for i, p := range loopPos {
			dx, dy, dz := p[0]-centroid[0], p[1]-centroid[1], p[2]-centroid[2]
			u := dx*uAxis[0] + dy*uAxis[1] + dz*uAxis[2]
			v := dx*vAxis[0] + dy*vAxis[1] + dz*vAxis[2]
			pts2D[i] = [2]float64{u, v}
			minU = min(minU, u)
			maxU = max(maxU, u)
			minV = min(minV, v)
			maxV = max(maxV, v)
		}
		uvSpan := max(maxU-minU, maxV-minV)
		if uvSpan <= mcapEps || !mcapIsFiniteFloat(uvSpan) {
			uvSpan = 1.0
		}

		capNorm32 := math3d.Vec3{
			X: mcapCleanZero32(float32(normal[0])),
			Y: mcapCleanZero32(float32(normal[1])),
			Z: mcapCleanZero32(float32(normal[2])),
		}
		if opts.Flip {
			capNorm32 = mcapNegVec3(capNorm32)
		}

		// Append fresh boundary vertices for the cap face so the cap keeps crisp flat normals & planar UVs.
		ringBase := uint32(len(outPos))
		for i := range n {
			rv := loopRep[i]
			outPos = append(outPos, loopPos32[i])
			outNorm = append(outNorm, capNorm32)
			outUVs = append(outUVs, math3d.Vec2{
				X: mcapCleanZero32(float32((pts2D[i][0] - minU) / uvSpan)),
				Y: mcapCleanZero32(float32((pts2D[i][1] - minV) / uvSpan)),
			})
			if hasUV2s {
				outUV2s = append(outUV2s, m.UV2s[rv])
			}
			if hasColors {
				outColors = append(outColors, m.Colors[rv])
			}
			if hasLinearColors {
				outLinearColors = append(outLinearColors, m.LinearColors[rv])
			}
			if hasTangents {
				outTangents = append(outTangents, math3d.Vec4{
					X: mcapCleanZero32(float32(uAxis[0])),
					Y: mcapCleanZero32(float32(uAxis[1])),
					Z: mcapCleanZero32(float32(uAxis[2])),
					W: 1,
				})
			}
			if hasPartVColors {
				outPartVColors = append(outPartVColors, (*partVColors)[rv])
			}
			if hasSkin {
				outJoints = append(outJoints, skin.Joints[rv])
				outWeights = append(outWeights, skin.Weights[rv])
			}
		}

		switch opts.Method {
		case mcapMethodFan:
			// Insert centroid vertex and emit N symmetric fan triangles.
			centroidIdx := uint32(len(outPos))
			outPos = append(outPos, math3d.Vec3{
				X: mcapCleanZero32(float32(centroid[0])),
				Y: mcapCleanZero32(float32(centroid[1])),
				Z: mcapCleanZero32(float32(centroid[2])),
			})
			outNorm = append(outNorm, capNorm32)
			outUVs = append(outUVs, math3d.Vec2{
				X: mcapCleanZero32(float32((0 - minU) / uvSpan)),
				Y: mcapCleanZero32(float32((0 - minV) / uvSpan)),
			})
			if hasUV2s {
				outUV2s = append(outUV2s, mcapAvgVec2(m.UV2s, loopRep))
			}
			if hasColors {
				outColors = append(outColors, mcapAvgColor(m.Colors, loopRep))
			}
			if hasLinearColors {
				outLinearColors = append(outLinearColors, mcapAvgVec4(m.LinearColors, loopRep))
			}
			if hasTangents {
				outTangents = append(outTangents, math3d.Vec4{
					X: mcapCleanZero32(float32(uAxis[0])),
					Y: mcapCleanZero32(float32(uAxis[1])),
					Z: mcapCleanZero32(float32(uAxis[2])),
					W: 1,
				})
			}
			if hasPartVColors {
				outPartVColors = append(outPartVColors, mcapAvgVec4(*partVColors, loopRep))
			}
			if hasSkin {
				outJoints = append(outJoints, skin.Joints[loopRep[0]])
				outWeights = append(outWeights, skin.Weights[loopRep[0]])
			}

			for i := range n {
				v0 := ringBase + uint32(i)
				v1 := ringBase + uint32((i+1)%n)
				if opts.Flip {
					outIndices = append(outIndices, centroidIdx, v1, v0)
				} else {
					outIndices = append(outIndices, centroidIdx, v0, v1)
				}
				stats.capTrisAdded++
			}
			stats.loopsCapped++

		case mcapMethodEarclip:
			capTris := mcapEarClip2D(pts2D)
			for _, ct := range capTris {
				v0 := ringBase + uint32(ct[0])
				v1 := ringBase + uint32(ct[1])
				v2 := ringBase + uint32(ct[2])
				if opts.Flip {
					outIndices = append(outIndices, v0, v2, v1)
				} else {
					outIndices = append(outIndices, v0, v1, v2)
				}
				stats.capTrisAdded++
			}
			stats.loopsCapped++
		}
	}

	m.Positions = outPos
	m.Normals = outNorm
	m.Indices = outIndices
	m.UVs = outUVs
	if hasUV2s {
		m.UV2s = outUV2s
	}
	if hasColors {
		m.Colors = outColors
	}
	if hasLinearColors {
		m.LinearColors = outLinearColors
	}
	if hasTangents {
		m.Tangents = outTangents
		_ = authorcore.GenerateGLTFAwareTangents(m)
	}
	if hasPartVColors {
		*partVColors = outPartVColors
	}
	if hasSkin {
		skin.Joints = outJoints
		skin.Weights = outWeights
	}

	// Step 5: Re-verify remaining open boundary edges after capping.
	afterTris := mcapExtractTriangles(m)
	afterSpatial, _ := mcapWeldPositions(m.Positions)
	afterBoundary := mcapCollectBoundaryEdges(afterTris, afterSpatial)

	stats.trisAfter = len(afterTris)
	stats.openEdgesAfter = len(afterBoundary)
	return stats
}

// --- Boundary welding, edge extraction, and loop chaining ---

func mcapWeldPositions(positions []math3d.Vec3) ([]int, []int) {
	n := len(positions)
	spatialIDs := make([]int, n)
	keyToSpatial := make(map[mcapPosKey]int, n)
	repVerts := make([]int, 0, n)

	for i, p := range positions {
		k := mcapQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		sid, ok := keyToSpatial[k]
		if !ok {
			sid = len(repVerts)
			keyToSpatial[k] = sid
			repVerts = append(repVerts, i)
		}
		spatialIDs[i] = sid
	}
	return spatialIDs, repVerts
}

func mcapCollectBoundaryEdges(tris [][3]int, spatialIDs []int) []mcapEdgeKey {
	directedCounts := make(map[mcapEdgeKey]int, len(tris)*3)
	for _, tri := range tris {
		s0, s1, s2 := spatialIDs[tri[0]], spatialIDs[tri[1]], spatialIDs[tri[2]]
		if s0 == s1 || s1 == s2 || s2 == s0 {
			continue
		}
		directedCounts[mcapEdgeKey{s0, s1}]++
		directedCounts[mcapEdgeKey{s1, s2}]++
		directedCounts[mcapEdgeKey{s2, s0}]++
	}

	var boundary []mcapEdgeKey
	for e, cnt := range directedCounts {
		twinCnt := directedCounts[mcapEdgeKey{e.v, e.u}]
		if cnt > twinCnt {
			for range cnt - twinCnt {
				boundary = append(boundary, e)
			}
		}
	}

	// Sort deterministically by (u, v).
	slices.SortFunc(boundary, func(a, b mcapEdgeKey) int {
		if a.u != b.u {
			if a.u < b.u {
				return -1
			}
			return 1
		}
		if a.v < b.v {
			return -1
		}
		if a.v > b.v {
			return 1
		}
		return 0
	})
	return boundary
}

func mcapExtractClosedLoops(edges []mcapEdgeKey) [][]int {
	if len(edges) == 0 {
		return nil
	}

	outAdj := make(map[int][]int, len(edges))
	for i, e := range edges {
		outAdj[e.u] = append(outAdj[e.u], i)
	}

	used := make([]bool, len(edges))
	var loops [][]int

	for startIdx := range edges {
		if used[startIdx] {
			continue
		}

		pathVerts := []int{edges[startIdx].u}
		pathEdges := []int{startIdx}
		posInPath := map[int]int{edges[startIdx].u: 0}
		used[startIdx] = true
		cur := edges[startIdx].v

		for {
			if idx, found := posInPath[cur]; found {
				cycle := make([]int, len(pathVerts)-idx)
				copy(cycle, pathVerts[idx:])
				// Unmark any prefix edges before the cycle so they remain available if needed.
				for _, pe := range pathEdges[:idx] {
					used[pe] = false
				}
				if len(cycle) >= 3 {
					loops = append(loops, mcapCanonicalizeLoop(cycle))
				}
				break
			}

			posInPath[cur] = len(pathVerts)
			pathVerts = append(pathVerts, cur)

			nextEdge := -1
			for _, ei := range outAdj[cur] {
				if !used[ei] {
					nextEdge = ei
					break
				}
			}
			if nextEdge < 0 {
				// Dead end: not a closed loop.
				break
			}
			used[nextEdge] = true
			pathEdges = append(pathEdges, nextEdge)
			cur = edges[nextEdge].v
		}
	}

	slices.SortFunc(loops, func(a, b []int) int {
		if len(a) != len(b) {
			if len(a) < len(b) {
				return -1
			}
			return 1
		}
		for i := range a {
			if a[i] != b[i] {
				if a[i] < b[i] {
					return -1
				}
				return 1
			}
		}
		return 0
	})
	return loops
}

func mcapCanonicalizeLoop(loop []int) []int {
	if len(loop) == 0 {
		return loop
	}
	minIdx := 0
	for i := 1; i < len(loop); i++ {
		if loop[i] < loop[minIdx] {
			minIdx = i
		}
	}
	if minIdx == 0 {
		return loop
	}
	rot := make([]int, len(loop))
	copy(rot, loop[minIdx:])
	copy(rot[len(loop)-minIdx:], loop[:minIdx])
	return rot
}

// --- Newell plane, 2D basis, and ear-clipping triangulation ---

func mcapNewellNormal(pts [][3]float64, centroid [3]float64) [3]float64 {
	n := len(pts)
	var nx, ny, nz float64
	for i := range n {
		a := pts[i]
		b := pts[(i+1)%n]
		nx += (a[1] - b[1]) * (a[2] + b[2])
		ny += (a[2] - b[2]) * (a[0] + b[0])
		nz += (a[0] - b[0]) * (a[1] + b[1])
	}
	if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mcapEps && mcapIsFiniteFloat(l) {
		return [3]float64{nx / l, ny / l, nz / l}
	}

	// Fallback: fan cross products around centroid.
	nx, ny, nz = 0, 0, 0
	for i := range n {
		a := pts[i]
		b := pts[(i+1)%n]
		ax, ay, az := a[0]-centroid[0], a[1]-centroid[1], a[2]-centroid[2]
		bx, by, bz := b[0]-centroid[0], b[1]-centroid[1], b[2]-centroid[2]
		nx += ay*bz - az*by
		ny += az*bx - ax*bz
		nz += ax*by - ay*bx
	}
	if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mcapEps && mcapIsFiniteFloat(l) {
		return [3]float64{nx / l, ny / l, nz / l}
	}
	return [3]float64{0, 1, 0}
}

func mcapPlaneBasis(n [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(n[1]) >= 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	// U = normalize(ref x N), V = N x U -> U x V = N (right-handed).
	ux := ref[1]*n[2] - ref[2]*n[1]
	uy := ref[2]*n[0] - ref[0]*n[2]
	uz := ref[0]*n[1] - ref[1]*n[0]
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	if ul <= mcapEps {
		return [3]float64{1, 0, 0}, [3]float64{0, 0, 1}
	}
	u := [3]float64{ux / ul, uy / ul, uz / ul}
	v := [3]float64{
		n[1]*u[2] - n[2]*u[1],
		n[2]*u[0] - n[0]*u[2],
		n[0]*u[1] - n[1]*u[0],
	}
	return u, v
}

func mcapEarClip2D(pts [][2]float64) [][3]int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	if n == 3 {
		return [][3]int{{0, 1, 2}}
	}

	// Determine 2D winding orientation from signed area.
	var area2 float64
	for i := range n {
		a := pts[i]
		b := pts[(i+1)%n]
		area2 += a[0]*b[1] - b[0]*a[1]
	}
	orient := 1.0
	if area2 < 0 {
		orient = -1.0
	}

	ring := make([]int, n)
	for i := range n {
		ring[i] = i
	}

	tris := make([][3]int, 0, n-2)
	for len(ring) > 3 {
		m := len(ring)
		bestIdx := -1
		bestQuality := -1.0

		for i := range m {
			prev := ring[(i-1+m)%m]
			curr := ring[i]
			next := ring[(i+1)%m]
			a, b, c := pts[prev], pts[curr], pts[next]

			cross := mcapCross2D(a, b, c) * orient
			if cross <= mcapEps {
				continue
			}

			hasInside := false
			for j := range m {
				v := ring[j]
				if v == prev || v == curr || v == next {
					continue
				}
				p := pts[v]
				if mcapPointsClose2D(p, a) || mcapPointsClose2D(p, b) || mcapPointsClose2D(p, c) {
					continue
				}
				if mcapPointInTri2D(p, a, b, c, orient) {
					hasInside = true
					break
				}
			}
			if hasInside {
				continue
			}

			// Quality heuristic: area / perimeter^2 favors well-shaped triangles over slivers.
			q := mcapTriQuality2D(a, b, c, cross)
			if q > bestQuality {
				bestQuality = q
				bestIdx = i
			}
		}

		// Relaxed fallback for collinear or mildly non-planar projections.
		if bestIdx < 0 {
			bestCross := math.Inf(-1)
			for i := range m {
				prev := ring[(i-1+m)%m]
				curr := ring[i]
				next := ring[(i+1)%m]
				cross := mcapCross2D(pts[prev], pts[curr], pts[next]) * orient
				if cross > bestCross {
					bestCross = cross
					bestIdx = i
				}
			}
			if bestIdx < 0 {
				bestIdx = 0
			}
		}

		prev := ring[(bestIdx-1+m)%m]
		curr := ring[bestIdx]
		next := ring[(bestIdx+1)%m]
		tris = append(tris, [3]int{prev, curr, next})
		ring = append(ring[:bestIdx], ring[bestIdx+1:]...)
	}

	if len(ring) == 3 {
		tris = append(tris, [3]int{ring[0], ring[1], ring[2]})
	}
	return tris
}

func mcapCross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func mcapPointsClose2D(a, b [2]float64) bool {
	dx, dy := a[0]-b[0], a[1]-b[1]
	return dx*dx+dy*dy <= 1e-18
}

func mcapPointInTri2D(p, a, b, c [2]float64, orient float64) bool {
	c1 := mcapCross2D(a, b, p) * orient
	c2 := mcapCross2D(b, c, p) * orient
	c3 := mcapCross2D(c, a, p) * orient
	return c1 >= -1e-12 && c2 >= -1e-12 && c3 >= -1e-12
}

func mcapTriQuality2D(a, b, c [2]float64, absArea2 float64) float64 {
	d0 := math.Hypot(b[0]-a[0], b[1]-a[1])
	d1 := math.Hypot(c[0]-b[0], c[1]-b[1])
	d2 := math.Hypot(a[0]-c[0], a[1]-c[1])
	p := d0 + d1 + d2
	if p <= mcapEps {
		return 0
	}
	return absArea2 / (p * p)
}

// --- Attribute & geometry helpers ---

func mcapComputeFallbackNormals(positions []math3d.Vec3, tris [][3]int) []math3d.Vec3 {
	n := len(positions)
	acc := make([][3]float64, n)
	for _, tri := range tris {
		p0, p1, p2 := positions[tri[0]], positions[tri[1]], positions[tri[2]]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		cx := e1y*e2z - e1z*e2y
		cy := e1z*e2x - e1x*e2z
		cz := e1x*e2y - e1y*e2x
		for _, vi := range tri {
			acc[vi][0] += cx
			acc[vi][1] += cy
			acc[vi][2] += cz
		}
	}
	out := make([]math3d.Vec3, n)
	for i, a := range acc {
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > mcapEps && mcapIsFiniteFloat(l) {
			out[i] = math3d.Vec3{
				X: mcapCleanZero32(float32(a[0] / l)),
				Y: mcapCleanZero32(float32(a[1] / l)),
				Z: mcapCleanZero32(float32(a[2] / l)),
			}
		} else {
			out[i] = math3d.Vec3{Y: 1}
		}
	}
	return out
}

func mcapAvgVec2(src []math3d.Vec2, indices []int) math3d.Vec2 {
	var sx, sy float64
	for _, idx := range indices {
		sx += float64(src[idx].X)
		sy += float64(src[idx].Y)
	}
	inv := 1.0 / float64(len(indices))
	return math3d.Vec2{
		X: mcapCleanZero32(float32(sx * inv)),
		Y: mcapCleanZero32(float32(sy * inv)),
	}
}

func mcapAvgVec4(src []math3d.Vec4, indices []int) math3d.Vec4 {
	var sx, sy, sz, sw float64
	for _, idx := range indices {
		sx += float64(src[idx].X)
		sy += float64(src[idx].Y)
		sz += float64(src[idx].Z)
		sw += float64(src[idx].W)
	}
	inv := 1.0 / float64(len(indices))
	return math3d.Vec4{
		X: mcapCleanZero32(float32(sx * inv)),
		Y: mcapCleanZero32(float32(sy * inv)),
		Z: mcapCleanZero32(float32(sz * inv)),
		W: mcapCleanZero32(float32(sw * inv)),
	}
}

func mcapAvgColor(src []core.Color, indices []int) core.Color {
	var s0, s1, s2, s3 float64
	for _, idx := range indices {
		v := uint32(src[idx])
		s0 += float64(v & 0xff)
		s1 += float64((v >> 8) & 0xff)
		s2 += float64((v >> 16) & 0xff)
		s3 += float64((v >> 24) & 0xff)
	}
	inv := 1.0 / float64(len(indices))
	b0 := uint32(math.Round(s0*inv)) & 0xff
	b1 := uint32(math.Round(s1*inv)) & 0xff
	b2 := uint32(math.Round(s2*inv)) & 0xff
	b3 := uint32(math.Round(s3*inv)) & 0xff
	return core.Color(b0 | (b1 << 8) | (b2 << 16) | (b3 << 24))
}

func mcapNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mcapQuantizePos(x, y, z float64) mcapPosKey {
	return mcapPosKey{
		X: int64(math.Round(x * mcapWeldScale)),
		Y: int64(math.Round(y * mcapWeldScale)),
		Z: int64(math.Round(z * mcapWeldScale)),
	}
}

func mcapExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				tris = append(tris, [3]int{i0, i1, i2})
			}
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mcapNegVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: mcapCleanZero32(-v.X),
		Y: mcapCleanZero32(-v.Y),
		Z: mcapCleanZero32(-v.Z),
	}
}

func mcapIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcapIsFiniteVec3(v math3d.Vec3) bool {
	return mcapIsFiniteFloat(float64(v.X)) &&
		mcapIsFiniteFloat(float64(v.Y)) &&
		mcapIsFiniteFloat(float64(v.Z))
}

func mcapCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mcapCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mcapCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mcapCleanZero64(v[0]),
		mcapCleanZero64(v[1]),
		mcapCleanZero64(v[2]),
	}
}

func mcapIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}

func mcapWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshcap-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
